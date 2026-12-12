package api

import (
	"encoding/json"
	"strings"
	"testing"

	"sovereignconquest/internal/game"
)

func TestMapAndPreviewVisibility(t *testing.T) {
	f := newAdminFixture(t)
	ctx := t.Context()
	token := f.token("pilot")
	for _, x := range []struct{ method, path string }{{"GET", "/api/map"}, {"GET", "/api/admin/jobs"}, {"POST", "/api/preview"}} {
		f.expect(401, x.method, x.path, "", nil)
	}
	f.expect(403, "GET", "/api/admin/jobs", token, nil)
	jobs := f.expect(200, "GET", "/api/admin/jobs", f.token("admin"), nil)
	if strings.Count(jobs.Body.String(), "consecutive_failures") != 4 {
		t.Fatal("missing job status")
	}
	for _, q := range []string{"?player_id=admin-player", "?after=-1", "?after=1&after=2", "?after=x"} {
		f.expect(400, "GET", "/api/map"+q, token, nil)
	}
	f.expect(400, "POST", "/api/preview", token, map[string]any{"type": "MOVE", "to": 2, "player_id": "admin-player"})
	if _, err := f.pool.Exec(ctx, `
 INSERT INTO player_discoveries(player_id,sector_id) VALUES ('admin-player',2);
 INSERT INTO warps(from_sector,to_sector) VALUES(1,2);
 INSERT INTO planets(sector_id,name,owner_player_id,storage_ore) VALUES(1,'Private','admin-player',388);
 UPDATE sectors SET is_protectorate=true WHERE id=2`); err != nil {
		t.Fatal(err)
	}
	m := f.expect(200, "GET", "/api/map", token, nil)
	if strings.Contains(m.Body.String(), "Frontier") || !strings.Contains(m.Body.String(), `"warps":[]`) || m.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(m.Body)
	}
	for _, who := range []string{"pilot", "admin"} {
		resp := f.expect(200, "GET", "/api/state", f.token(who), nil)
		var v struct {
			Sector game.SectorView `json:"sector"`
		}
		if err := json.Unmarshal(resp.Body.Bytes(), &v); err != nil || v.Sector.Planet == nil || (v.Sector.Planet.StorageOre == 388) != (who == "admin") {
			t.Fatalf("unexpected storage for %s: %v", who, err)
		}
	}
	cmd := game.CommandRequest{Type: "MOVE", To: 2}
	response := f.expect(200, "POST", "/api/preview", token, cmd)
	var q game.CommandPreview
	if err := json.Unmarshal(response.Body.Bytes(), &q); err != nil || !q.OK || !strings.Contains(q.Risk, "Unexplored") || q.Turns != 1 || len(q.Quote) != 64 {
		t.Fatalf("bad preview: %+v", q)
	}
	cmd.Quote = q.Quote
	f.expect(409, "POST", "/api/command", f.token("admin"), cmd)
	f.expect(200, "POST", "/api/command", token, cmd)
	m = f.expect(200, "GET", "/api/map", token, nil)
	if !strings.Contains(m.Body.String(), "Frontier") {
		t.Fatal(m.Body)
	}
	if _, err := f.pool.Exec(ctx, `INSERT INTO sectors(id,name) SELECT i,'known'||i FROM generate_series(3,505)i;
 INSERT INTO player_discoveries(player_id,sector_id) SELECT 'pilot-player',id FROM sectors ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	m = f.expect(200, "GET", "/api/map", token, nil)
	if !strings.Contains(m.Body.String(), `"next_after":500`) || strings.Contains(m.Body.String(), "known501") {
		t.Fatal("incorrect page boundary")
	}
	m = f.expect(200, "GET", "/api/map?after=500", token, nil)
	if !strings.Contains(m.Body.String(), "known505") || strings.Contains(m.Body.String(), "next_after") {
		t.Fatal(m.Body)
	}
	if _, err := f.pool.Exec(ctx, "UPDATE users SET must_change_password=true WHERE id='pilot'"); err != nil {
		t.Fatal(err)
	}
	f.expect(403, "GET", "/api/map", token, nil)
	f.expect(403, "POST", "/api/preview", token, cmd)
}

func TestStaleAndReplayedOrder(t *testing.T) {
	f := newAdminFixture(t)
	token := f.token("pilot")
	ctx := t.Context()
	if _, err := f.pool.Exec(ctx, `INSERT INTO ports VALUES(1,'SELL',100,100,20,2,'BUY',0,100,10,1,'BUY',0,100,10,1)`); err != nil {
		t.Fatal(err)
	}
	cmd := game.CommandRequest{Type: "TRADE", Action: "BUY", Commodity: "ORE", Quantity: 2, RequestID: "order-123"}
	getQuote := func() game.CommandPreview {
		t.Helper()
		var preview game.CommandPreview
		w := f.expect(200, "POST", "/api/preview", token, cmd)
		if err := json.Unmarshal(w.Body.Bytes(), &preview); err != nil || !preview.OK || preview.Credits >= 0 || preview.Turns != 1 {
			t.Fatal(w.Body)
		}
		return preview
	}
	before := getQuote()
	if _, err := f.pool.Exec(ctx, "UPDATE ports SET ore_base_price=50 WHERE sector_id=1"); err != nil {
		t.Fatal(err)
	}
	cmd.Quote = before.Quote
	w := f.expect(409, "POST", "/api/command", token, cmd)
	if !strings.Contains(w.Body.String(), "STALE_QUOTE") {
		t.Fatal(w.Body)
	}
	current := getQuote()
	cmd.Quote = current.Quote
	if current.Quote == before.Quote {
		t.Fatal("unchanged quote")
	}
	for n := 0; n < 2; n++ {
		w = f.expect(200, "POST", "/api/command", token, cmd)
		var r game.CommandResponse
		if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil || !r.OK || r.State.Credits != 1000+current.Credits || r.State.Turns != 49 || r.State.CargoOre != 2 {
			t.Fatal(w.Body)
		}
	}
	var ok bool
	if err := f.pool.QueryRow(ctx, `SELECT (SELECT ore_qty FROM ports WHERE sector_id=1)=98 AND NOT EXISTS(SELECT FROM economic_discrepancies) AND (SELECT count(*) FROM command_receipts)=1`).Scan(&ok); err != nil || !ok {
		t.Fatalf("trade mutated more than once: %v", err)
	}
}
