package game

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func requireLedger(t *testing.T, db *pgxpool.Pool, assertion string, args ...any) {
	t.Helper()
	var ok bool
	if err := db.QueryRow(t.Context(), assertion, args...).Scan(&ok); err != nil || !ok {
		t.Fatalf("journal assertion failed (%s): %v", assertion, err)
	}
}

func TestParallelReceiptsAndConservation(t *testing.T) {
	db := newTradeTestPool(t)
	ctx := t.Context()
	if _, err := db.Exec(ctx, "UPDATE ports SET ore_qty=80 WHERE sector_id=1"); err != nil {
		t.Fatal(err)
	}
	cmd := CommandRequest{Type: " TRADE ", Action: "sell", Commodity: "ore", Quantity: 4, RequestID: "same-sale", SeasonID: 1}
	type outcome struct {
		r   CommandResponse
		err error
	}
	out := make(chan outcome, 8)
	for i := 0; i < cap(out); i++ {
		go func() {
			r, err := ExecuteCommand(ctx, db, "a", cmd, 120)
			out <- outcome{r, err}
		}()
	}
	var first string
	for i := 0; i < cap(out); i++ {
		res := <-out
		if res.err != nil || !res.r.OK || res.r.RequestID != cmd.RequestID || res.r.EventID == 0 || res.r.State.Turns != 98 || res.r.State.CargoOre != 6 {
			t.Fatalf("unexpected sale result %+v, %v", res.r, res.err)
		}
		body, err := json.Marshal(res.r)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = string(body)
		} else if string(body) != first {
			t.Fatalf("parallel retry returned another result: %s vs %s", first, body)
		}
	}
	requireLedger(t, db, `SELECT (SELECT count(*) FROM command_receipts)=1
		AND (SELECT count(*) FROM domain_events WHERE kind='TRADE.SELL' AND actor_id='a' AND visibility='PRIVATE')=1
		AND (SELECT count(*) FROM logs WHERE kind='ACTION')=1
		AND (SELECT ore_qty FROM ports WHERE sector_id=1)=84
		AND (SELECT count(*) FROM economic_entries WHERE event_id IS NOT NULL AND entry_kind='FAUCET' AND asset='CREDITS')=1
		AND count(*)=2 AND sum(delta)=0
		FROM economic_entries WHERE event_id IS NOT NULL AND asset='ORE' AND entry_kind='TRANSFER'`)
	cmd.Type, cmd.Action = "trade", " SELL "
	if r, err := ExecuteCommand(ctx, db, "a", cmd, 120); err != nil || r.State.CargoOre != 6 {
		t.Fatal("normalized retry", r, err)
	}
	cmd.Quantity++
	if r, err := ExecuteCommand(ctx, db, "a", cmd, 120); err == nil || r.Error != "REQUEST_ID_CONFLICT" || r.State.ID != "" {
		t.Fatal("accepted changed body", r, err)
	}
	if r, err := ExecuteCommand(ctx, db, "b", cmd, 120); err != nil || r.State.ID != "b" || r.State.CargoOre != 5 {
		t.Fatal("actor isolation", r, err)
	}
	cmd.SeasonID = 2
	if r, err := ExecuteCommand(ctx, db, "b", cmd, 120); err == nil || r.Error != "SEASON_CHANGED" {
		t.Fatal("accepted wrong season", r, err)
	}
	requireLedger(t, db, "SELECT NOT EXISTS (SELECT 1 FROM economic_discrepancies)")
}

func TestReceiptFailsClosedOnAccessChange(t *testing.T) {
	db := newCorpTestPool(t)
	ctx := t.Context()
	cmd := CommandRequest{Type: "CORP", Action: "DEPOSIT", Quantity: 12, RequestID: "deposit"}
	resp, err := ExecuteCommand(ctx, db, "b", cmd, 120)
	if err != nil || !resp.OK {
		t.Fatal(resp, err)
	}
	requireLedger(t, db, `SELECT count(*)=2 AND sum(delta)=0 AND bool_and(entry_kind='TRANSFER')
		FROM economic_entries WHERE event_id=$1 AND asset='CREDITS'`, resp.EventID)
	read := CommandRequest{Type: "CORP", Action: "INFO", RequestID: "info"}
	if r, err := ExecuteCommand(ctx, db, "b", read, 120); err != nil || !strings.Contains(r.Message, "First") {
		t.Fatal(r, err)
	}
	requireLedger(t, db, `SELECT result->>'message'='' AND NOT EXISTS(SELECT FROM logs WHERE message LIKE 'Corporation:%')
		FROM command_receipts WHERE request_id='info'`)
	for _, action := range []string{"LEAVE", "JOIN"} {
		if _, err := ExecuteCommand(ctx, db, "b", CommandRequest{Type: "CORP", Action: action, Name: "First"}, 120); err != nil {
			t.Fatal(err)
		}
		r, err := ExecuteCommand(ctx, db, "b", cmd, 120)
		if err == nil || r.Error != "RECEIPT_ACCESS_CHANGED" || r.State.ID != "" || len(r.Logs) != 0 {
			t.Fatal("replayed revoked data", r, err)
		}
		if action == "LEAVE" {
			if r, err := ExecuteCommand(ctx, db, "b", read, 120); err != nil || strings.Contains(r.Message, "First") {
				t.Fatal("old private read", r, err)
			}
		}
	}
	requireLedger(t, db, `SELECT credits=12 AND NOT EXISTS (SELECT FROM economic_discrepancies)
		FROM corporations WHERE id='one'`)
}

func TestFailedAccountingCannotCommit(t *testing.T) {
	for _, table := range []string{"economic_entries", "domain_events", "command_receipts"} {
		t.Run(table, func(t *testing.T) {
			db := newCorpTestPool(t)
			ctx := t.Context()
			// Fixed test-only failure injection after fixture initialization.
			ddl := map[string]string{
				"economic_entries": "ALTER TABLE economic_entries ADD CHECK(false) NOT VALID",
				"domain_events":    "ALTER TABLE domain_events ADD CHECK(false) NOT VALID",
				"command_receipts": "ALTER TABLE command_receipts ADD CHECK(false) NOT VALID",
			}
			if _, err := db.Exec(ctx, ddl[table]); err != nil {
				t.Fatal(err)
			}
			cmd := CommandRequest{Type: "CORP", Action: "DEPOSIT", Quantity: 10, RequestID: "fail"}
			r, err := ExecuteCommand(ctx, db, "a", cmd, 120)
			var ce CommandError
			if err == nil || errors.As(err, &ce) || r.OK || r.Error != "db error" {
				t.Fatal("command did not abort", r, err)
			}
			requireLedger(t, db, `SELECT (SELECT credits FROM players WHERE id='a')=1000
				AND (SELECT credits FROM corporations WHERE id='one')=0 AND NOT EXISTS(SELECT FROM logs)
				AND NOT EXISTS(SELECT FROM command_receipts) AND NOT EXISTS(SELECT FROM domain_events)
				AND NOT EXISTS(SELECT FROM economic_discrepancies)`)
		})
	}
}

func TestRejectionReceiptAndSystemJournal(t *testing.T) {
	db := newTradeTestPool(t)
	ctx := t.Context()
	cmd := CommandRequest{Type: "TRADE", Action: "SELL", Quantity: 1, Commodity: "ORE", RequestID: "full"}
	for i := 0; i < 2; i++ {
		if r, err := ExecuteCommand(ctx, db, "a", cmd, 120); err == nil || r.Error != "TRADE_ERROR" || r.EventID != 0 {
			t.Fatal(r, err)
		}
		if _, err := db.Exec(ctx, "UPDATE ports SET ore_qty=80 WHERE sector_id=1"); err != nil {
			t.Fatal(err)
		}
	}
	requireLedger(t, db, `SELECT NOT EXISTS(SELECT FROM domain_events) AND (SELECT count(*) FROM command_receipts)=1
		AND (SELECT cargo_ore FROM players WHERE id='a')=10`)
	if _, err := db.Exec(ctx, `INSERT INTO planets(sector_id,name,storage_ore) VALUES (1,'test',12);
		UPDATE planets SET storage_ore=6,citadel_level=1;
		UPDATE players SET ship_type='TRADER',ship_turn_upgrades=1 WHERE id='a';
		INSERT INTO mines(sector_id,owner_player_id,qty) VALUES (1,'a',3);
		DELETE FROM mines; DELETE FROM planets;`); err != nil {
		t.Fatal(err)
	}
	requireLedger(t, db, `SELECT NOT EXISTS (SELECT FROM economic_discrepancies)
		AND EXISTS(SELECT FROM economic_entries WHERE asset='SHIP_TRADER' AND entry_kind='FAUCET')
		AND EXISTS(SELECT FROM economic_entries WHERE asset='SHIP_SCOUT' AND entry_kind='SINK')
		AND EXISTS(SELECT FROM economic_entries WHERE asset='MINES' AND delta=-3)
		AND EXISTS(SELECT FROM economic_entries WHERE asset='CITADEL' AND delta=1)`)
}

func TestTransactionalCommandAuthorization(t *testing.T) {
	db := newCorpTestPool(t)
	ctx := t.Context()
	cmd := CommandRequest{Type: "CORP", Action: "DEPOSIT", Quantity: 15, RequestID: "same-id"}
	if r, err := ExecuteSessionCommand(ctx, db, "a", "a", 0, cmd, 120); err != nil || !r.OK {
		t.Fatal(r, err)
	}
	for _, tc := range []struct{ user, sql string }{
		{"b", "SELECT 1"},
		{"a", "UPDATE users SET session_version=1 WHERE id='a'"},
		{"a", "UPDATE users SET session_version=0,account_status='suspended' WHERE id='a'"},
		{"a", "UPDATE users SET account_status='banned' WHERE id='a'"},
		{"a", "UPDATE users SET account_status='active',must_change_password=true WHERE id='a'"},
	} {
		if _, err := db.Exec(ctx, tc.sql); err != nil {
			t.Fatal(err)
		}
		r, err := ExecuteSessionCommand(ctx, db, "a", tc.user, 0, cmd, 120)
		if err == nil || r.OK || r.State.ID != "" || r.Error != "SESSION_REVOKED" {
			t.Fatalf("unauthorized receipt replay: %+v, %v", r, err)
		}
	}
	requireLedger(t, db, "SELECT credits=15 AND (SELECT count(*) FROM command_receipts)=1 FROM corporations WHERE id='one'")
}
