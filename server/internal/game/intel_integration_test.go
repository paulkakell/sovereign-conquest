package game

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSharingIsSnapshotScopedAndRevocable(t *testing.T) {
	ctx := t.Context()
	pool := newCorpTestPool(t)
	query := func(sql string) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	query(`
		INSERT INTO sectors(id,name) VALUES (2,'Market'),(3,'Uncharted');
		INSERT INTO warps(from_sector,to_sector) VALUES (1,2),(1,3);
		INSERT INTO player_discoveries(player_id,sector_id) VALUES ('a',2),('b',1),('c',2),('d',2);
		INSERT INTO ports VALUES(2,'SELL',40,40,10,2,'SELL',1,1,1,1,'BUY',0,2,2,2);
		INSERT INTO mines(sector_id,owner_player_id,qty) VALUES (2,'d',1);
	`)
	command := func(actor string, cmd CommandRequest, errorCode string) CommandResponse {
		t.Helper()
		result, err := ExecuteCommand(ctx, pool, actor, cmd, 120)
		if result.Error != errorCode || result.OK != (errorCode == "") || (err == nil) != result.OK {
			t.Fatalf("command %s %+v expected %q, got %+v, %v", actor, cmd, errorCode, result, err)
		}
		return result
	}
	reports := func(actor string, want int) []PortIntel {
		t.Helper()
		reports, err := LoadPortIntel(ctx, pool, actor)
		if err != nil || len(reports) != want {
			t.Fatalf("reports for %s, expected %d: %+v %v", actor, want, reports, err)
		}
		return reports
	}
	share := CommandRequest{Type: "INTEL", Action: "SHARE", To: 2}
	scan := CommandRequest{Type: "SCAN"}
	command("a", scan, "")
	// The scout scans only charted exits. The hidden sector stays hidden.
	own := reports("a", 2)
	if own[0].SectorID != 2 || own[0].Risk != "mines" || own[0].OrePrice != 10 || own[0].Scope != "PRIVATE" {
		t.Fatalf("incorrect personal intel %+v", own)
	}
	reports("b", 0)
	r := command("a", share, "")
	if r.State.XP != 10 || r.State.Turns != 49 {
		t.Fatalf("sharing changed turns or XP %+v", r.State)
	}
	reports("b", 0) // no discovery yet
	reports("c", 0) // different corporation
	reports("d", 0) // unaffiliated
	command("d", share, "NOT_IN_CORP")
	query("INSERT INTO player_discoveries(player_id,sector_id) VALUES ('b',2)")
	shared := reports("b", 1)[0]
	if !shared.ScannedAt.Equal(own[0].ScannedAt) || shared.Source != "Alice" || shared.Scope != "CORP" || shared.SeasonID != 1 || shared.OrePrice != 10 || shared.Risk != "mines" {
		t.Fatalf("missing shared provenance %+v", shared)
	}
	command("b", share, "NO_SCAN")
	revoke := CommandRequest{Type: "INTEL", Action: "REVOKE", To: 2}
	command("b", revoke, "NOT_SHARED")
	query("UPDATE ports SET ore_base_price=15; DELETE FROM mines;")
	command("a", scan, "")
	if latest := reports("b", 1)[0]; latest != shared {
		t.Fatalf("rescan leaked to corporation %+v", latest)
	}
	command("a", share, "")
	if next := reports("b", 1)[0]; next.OrePrice != 15 || next.Risk != "" {
		t.Fatalf("missing new snapshot %+v", next)
	}
	command("a", revoke, "")
	reports("b", 0)
	reports("a", 2)
	command("a", share, "")
	cmd := CommandRequest{Type: "INTEL", Action: "LIST", RequestID: "list-view", SeasonID: 1}
	if out := command("b", cmd, ""); !strings.Contains(out.Message, "CORP by Alice") {
		t.Fatalf("missing source %s", out.Message)
	}
	query("DELETE FROM corp_members WHERE player_id='b'")
	reports("b", 0)
	if out := command("b", cmd, ""); strings.Contains(out.Message, "Alice") {
		t.Fatal("former member replayed restricted observations")
	}
	query(`INSERT INTO corp_members(corp_id,player_id) VALUES ('one','b');
		INSERT INTO seasons(name,active) VALUES ('Old',false);
		UPDATE players SET season_id=2 WHERE id='b';`)
	reports("b", 0)
	query("UPDATE players SET season_id=1 WHERE id='b'; DELETE FROM corp_members WHERE player_id='a';")
	reports("b", 0)
	reports("a", 2)
	var n int
	if err := pool.QueryRow(ctx, "SELECT count(*) FROM intel_shares").Scan(&n); err != nil || n != 0 {
		t.Fatalf("source shares not cleared %d %v", n, err)
	}
}

func TestTurnRebaseAndShipCapabilities(t *testing.T) {
	ctx := t.Context()
	pool := newCorpTestPool(t)
	initial := activeTurnBase.Load()
	t.Cleanup(func() { activeTurnBase.Store(initial) })
	if _, err := pool.Exec(ctx, `UPDATE players SET ship_type='FREIGHTER',ship_turn_upgrades=2,turns_max=130,cargo_max=90 WHERE id='a';
	UPDATE players SET turns_max=9999 WHERE id='c'`); err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"-1", "99", "721", "BAD"} {
		if err := ConfigureTurns(ctx, pool, raw); err == nil {
			t.Errorf("invalid base accepted: %q", raw)
		}
	}
	for range 2 {
		if err := ConfigureTurns(ctx, pool, "720"); err != nil {
			t.Fatal(err)
		}
	}
	var ok bool
	err := pool.QueryRow(ctx, `SELECT (SELECT turns=50 AND turns_max=750 AND credits=1000 AND ship_turn_upgrades=2 FROM players WHERE id='a')
		AND (SELECT turns_max=720 FROM players WHERE id='b') AND (SELECT turns_max=9999 FROM players WHERE id='c')
		AND (SELECT revision=2 FROM turn_rules WHERE singleton)`).Scan(&ok)
	if err != nil || !ok {
		t.Fatalf("rule rebase %v %v", ok, err)
	}
	p := Player{ShipType: "SCOUT", Credits: 100000, Turns: 45}
	if r, err := shipyardBuy(&p, "INTERCEPTOR"); err != nil || !r.OK || p.TurnsMax != 760 || p.Turns != 45 {
		t.Fatalf("purchase %+v %v", p, err)
	}
	if MineRepairCost("INTERCEPTOR", 2) != 50 || MineRepairCost("TRADER", 2) != 100 {
		t.Error("incorrect repair price")
	}
	if r, err := shipyardSell(&p); err != nil || !r.OK || p.TurnsMax != 720 {
		t.Fatalf("sale %+v %v", p, err)
	}
	if _, err := pool.Exec(ctx, "UPDATE players SET turns=700 WHERE id='b'"); err != nil {
		t.Fatal(err)
	}
	if err := ConfigureTurns(ctx, pool, "100"); err == nil || BaseTurns() != 720 {
		t.Fatal("lossy downgrade allowed")
	}
	if _, err := pool.Exec(ctx, "UPDATE players SET turns=50 WHERE id='b'"); err != nil {
		t.Fatal(err)
	}
	if err := ConfigureTurns(ctx, pool, ""); err != nil || BaseTurns() != 100 {
		t.Fatalf("failed returning to default %v", err)
	}
}

func TestRouteBudgetAndHazardDetour(t *testing.T) {
	now := time.Now()
	adj := map[int][]int{1: {2, 3}, 2: {4}, 3: {5}, 5: {4}}
	intel := []PortIntel{
		{SectorID: 1, ScannedAt: now, OreMode: "SELL", OrePrice: 10, OreQty: 100},
		{SectorID: 2, ScannedAt: now, Risk: "mines"},
		{SectorID: 4, ScannedAt: now, OreMode: "BUY", OrePrice: 200, OreBaseQty: 100},
	}
	p := Player{SectorID: 1, CargoMax: 30, CargoOre: 28, Credits: 500, Turns: 10, ShipType: "SCOUT"}
	choices := func(p Player, n int) []RouteSuggestion {
		t.Helper()
		options, err := routeChoices(t.Context(), now, p, adj, intel, "ORE")
		if err != nil || len(options) != n {
			t.Fatalf("wanted %d options, got %+v %v", n, options, err)
		}
		return options
	}
	options := choices(p, 2)
	if !slices.Equal(options[0].Path, []int{1, 3, 5, 4}) || options[0].Reserve != 0 || options[0].TradeQty != 2 || options[0].Unknown != 2 || options[1].Reserve != 250 || options[1].Risk != "2 mines" {
		t.Fatalf("missed detour %+v", options)
	}
	p.Turns = 4
	if s := choices(p, 1)[0]; s.Reserve != 250 || s.TotalTurns != 4 {
		t.Fatalf("turn budget %+v", s)
	}
	p.Turns = 10
	p.Credits = 15
	if choices(p, 1)[0].TradeQty != 1 {
		t.Fatal("unaffordable cargo")
	}
	p.Credits = 9
	choices(p, 0)
	p.Credits = 500
	p.CargoOre = 30
	choices(p, 0)
}

func TestMarketRouteAndLegacyScanVisibility(t *testing.T) {
	ctx := t.Context()
	pool := newCorpTestPool(t)
	if _, err := pool.Exec(ctx, `
		INSERT INTO sectors(id,name) VALUES (2,'Remote');
		INSERT INTO warps(from_sector,to_sector) VALUES (1,2);
		INSERT INTO player_discoveries(player_id,sector_id) VALUES ('a',2),('b',1);
		INSERT INTO player_sector_intel(
			player_id,sector_id,scanned_at,ore_mode,ore_qty,ore_base_qty,ore_price,
			organics_mode,organics_qty,organics_base_qty,organics_price,
			equipment_mode,equipment_qty,equipment_base_qty,equipment_price)
		VALUES ('a',2,now()-interval '2 hours','BUY',10,20,30,'BUY',1,1,5,'BUY',2,2,2),
			('b',1,now(),'SELL',25,25,5,'SELL',1,1,2,'SELL',2,2,3);
	`); err != nil {
		t.Fatal(err)
	}
	if result, err := ExecuteCommand(ctx, pool, "a", CommandRequest{Type: "INTEL", Action: "SHARE", To: 2}, 120); err != nil || !result.OK {
		t.Fatalf("sharing old scan: %v %+v", err, result)
	}
	check := func(visible bool) {
		t.Helper()
		for _, cmd := range []string{"MARKET", "ROUTE"} {
			r, err := ExecuteCommand(ctx, pool, "b", CommandRequest{Type: cmd, Commodity: "ORE", RequestID: cmd}, 120)
			if err != nil || !r.OK || strings.Contains(r.Message, "Alice") != visible || strings.Contains(r.Message, "stale") != visible {
				t.Fatalf("%s expected visible=%v: %s %v", cmd, visible, r.Message, err)
			}
			if visible && cmd == "ROUTE" && !strings.Contains(r.Message, "ORE x10") {
				t.Fatalf("incorrect demand: %s", r.Message)
			}
		}
	}
	check(false)
	if _, err := pool.Exec(ctx, "INSERT INTO player_discoveries(player_id,sector_id) VALUES ('b',2)"); err != nil {
		t.Fatal(err)
	}
	check(true)
	if _, err := pool.Exec(ctx, "DELETE FROM corp_members WHERE player_id='b'"); err != nil {
		t.Fatal(err)
	}
	check(false)
}

func BenchmarkRouteChoices(b *testing.B) {
	now := time.Now()
	adj := make(map[int][]int)
	var intel []PortIntel
	for i := 1; i <= 200; i++ {
		adj[i] = []int{i%200 + 1, (i+5)%200 + 1, (i+41)%200 + 1}
		r := PortIntel{SectorID: i, ScannedAt: now, OreMode: "BUY", OrePrice: 30, OreBaseQty: 100}
		if i%2 == 1 {
			r.OreMode = "SELL"
			r.OreQty = 100
			r.OrePrice = 10
		}
		if i%11 == 0 {
			r.Risk = "mines"
		}
		intel = append(intel, r)
	}
	p := Player{SectorID: 1, Turns: 100, CargoMax: 90, Credits: 10000}
	for b.Loop() {
		options, err := routeChoices(b.Context(), now, p, adj, intel, "ORE")
		if err != nil || len(options) != 3 {
			b.Fatalf("unexpected result %v %v", options, err)
		}
	}
}
