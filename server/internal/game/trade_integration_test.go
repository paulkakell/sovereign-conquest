package game

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newTradeTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := newGameTestPool(t)
	_, err := pool.Exec(t.Context(), `
		INSERT INTO sectors(id, name) VALUES (1,'Home'), (2,'Away');
		INSERT INTO users(id, username, password_hash) VALUES ('a','alice','unused'), ('b','bob','unused');
		INSERT INTO players(id, user_id, sector_id, season_id, cargo_ore, turns, credits, xp)
		VALUES ('a','a',1,1,10,99,1000,49), ('b','b',1,1,10,99,1000,49);
		INSERT INTO ports(
			sector_id,
			ore_mode, ore_qty, ore_base_qty, ore_base_price, ore_regen,
			organics_mode, organics_qty, organics_base_qty, organics_base_price, organics_regen,
			equipment_mode, equipment_qty, equipment_base_qty, equipment_base_price, equipment_regen
		) VALUES
			(1, 'BUY',100,100,10,10, 'SELL',0,60,20,7, 'BUY',1,40,30,3),
			(2, 'SELL',99,100,10,10, 'BUY',6,60,20,7, 'SELL',15,40,30,3);
	`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestPortTickRestoresDemandAndSupply(t *testing.T) {
	pool := newTradeTestPool(t)
	ctx := t.Context()
	sell := CommandRequest{Type: "TRADE", Action: "SELL", Commodity: "ORE", Quantity: 10}
	rejected, err := ExecuteCommand(ctx, pool, "a", sell, 120)
	var commandErr CommandError
	if !errors.As(err, &commandErr) || rejected.Error != "TRADE_ERROR" ||
		rejected.State.XP != 49 || rejected.State.Turns != 99 || rejected.State.CargoOre != 10 {
		t.Fatalf("unexpected saturated sale result: %+v, error %v", rejected, err)
	}

	tick := func() {
		t.Helper()
		if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return regeneratePorts(ctx, tx) }); err != nil {
			t.Fatal(err)
		}
	}
	checkStock := func(sector, ore, organics, equipment int) {
		t.Helper()
		var got [3]int
		err := pool.QueryRow(ctx, "SELECT ore_qty, organics_qty, equipment_qty FROM ports WHERE sector_id=$1", sector).
			Scan(&got[0], &got[1], &got[2])
		if err != nil {
			t.Fatal(err)
		}
		if want := [3]int{ore, organics, equipment}; got != want {
			t.Fatalf("sector %d inventory %v, want %v", sector, got, want)
		}
	}

	tick()
	checkStock(1, 90, 7, 0)
	checkStock(2, 100, 0, 18)
	sold, err := ExecuteCommand(ctx, pool, "a", sell, 120)
	// All ten units receive the same pre-trade quote of 11 credits.
	if err != nil || !sold.OK || sold.State.Credits != 1110 || sold.State.CargoOre != 0 ||
		sold.State.XP != 64 || sold.State.Level != 2 || sold.State.Turns != 98 {
		t.Fatalf("sale after tick: %+v, error %v", sold, err)
	}
	checkStock(1, 100, 7, 0)
	for range 25 {
		tick()
	}
	checkStock(1, 0, 60, 0)
	checkStock(2, 100, 0, 40)
}

func TestFailedSaleRollsBackPortAndPlayer(t *testing.T) {
	pool := newTradeTestPool(t)
	ctx := t.Context()
	// Force a failure after the sale changes both port and player state.
	if _, err := pool.Exec(ctx, `
		UPDATE ports SET ore_qty=90 WHERE sector_id=1;
		ALTER TABLE logs ADD CHECK (kind <> 'ACTION');
	`); err != nil {
		t.Fatal(err)
	}
	sell := CommandRequest{Type: "TRADE", Action: "SELL", Commodity: "ORE", Quantity: 10}
	response, err := ExecuteCommand(ctx, pool, "a", sell, 120)
	if err == nil || response.OK || response.Error != "db error" {
		t.Fatalf("expected sale failure, got %+v, error %v", response, err)
	}
	var unchanged bool
	err = pool.QueryRow(ctx, `
		SELECT ore_qty=90 AND cargo_ore=10 AND credits=1000 AND turns=99 AND xp=49 AND level=1
			AND NOT EXISTS (SELECT 1 FROM logs)
		FROM players JOIN ports USING (sector_id) WHERE players.id='a'
	`).Scan(&unchanged)
	if err != nil || !unchanged {
		t.Fatalf("sale did not roll back: unchanged %t, error %v", unchanged, err)
	}
}

func TestConcurrentBuysCannotOversell(t *testing.T) {
	pool := newTradeTestPool(t)
	ctx := t.Context()
	if err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error { return regeneratePorts(ctx, tx) }); err != nil {
		t.Fatal(err)
	}
	type result struct {
		response CommandResponse
		err      error
	}
	results := make(chan result, 2)
	start := make(chan struct{})
	for _, player := range []string{"a", "b"} {
		go func() {
			<-start
			r, err := ExecuteCommand(ctx, pool, player, CommandRequest{Type: "TRADE", Action: "BUY", Commodity: "ORGANICS", Quantity: 7}, 120)
			results <- result{r, err}
		}()
	}
	close(start)
	wins := 0
	for range 2 {
		r := <-results
		var commandErr CommandError
		if r.err == nil && r.response.OK {
			wins++
		} else if !errors.As(r.err, &commandErr) || r.response.Error != "TRADE_ERROR" {
			t.Errorf("unexpected concurrent trade: %+v", r)
		}
	}
	var ok bool
	err := pool.QueryRow(ctx, `
		SELECT sum(cargo_organics)=7 AND min(credits)>=0 AND sum(credits)=1734
			AND sum(turns)=197 AND sum(xp)=113
			AND (SELECT organics_qty=0 FROM ports WHERE sector_id=1)
		FROM players`).Scan(&ok)
	if err != nil || wins != 1 || !ok {
		t.Fatalf("concurrent purchases: %d successes, state valid %t, error %v", wins, ok, err)
	}
}

func TestFreeCommandsDoNotAdvanceRanks(t *testing.T) {
	pool := newTradeTestPool(t)
	run := func(player string, cmd CommandRequest) {
		t.Helper()
		r, err := ExecuteCommand(t.Context(), pool, player, cmd, 120)
		if err != nil || !r.OK || r.State.XP != 49 || r.State.Level != 1 || r.State.Turns != 99 {
			t.Fatalf("%s %s: %+v, error %v", cmd.Type, cmd.Action, r, err)
		}
	}
	for range 2 {
		run("a", CommandRequest{Type: "CORP", Action: "CREATE", Name: "Test"})
		for range 3 {
			run("a", CommandRequest{Type: "CORP", Action: "INFO"})
		}
		run("a", CommandRequest{Type: "HELP"})
		run("a", CommandRequest{Type: "MARKET"})
		run("a", CommandRequest{Type: "ROUTE"})
		run("a", CommandRequest{Type: "PLANET", Action: "INFO"})
		run("a", CommandRequest{Type: "CORP", Action: "DEPOSIT", Quantity: 10})
		run("a", CommandRequest{Type: "CORP", Action: "WITHDRAW", Quantity: 10})
		run("b", CommandRequest{Type: "CORP", Action: "JOIN", Name: "Test"})
		run("b", CommandRequest{Type: "CORP", Action: "LEAVE"})
		run("a", CommandRequest{Type: "CORP", Action: "LEAVE"})
	}
}
