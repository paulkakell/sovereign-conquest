package api

import (
	"encoding/json"
	"strings"
	"testing"

	"sovereignconquest/internal/game"
)

func TestResetBodyValidation(t *testing.T) {
	for _, body := range []string{`null`, `[]`, `{}` + `{}`, `{"season_name":null}`, `{"reset_corps":1}`, `{"reset_corps":null}`, `{"season_name":"season\n2"}`, `{"extra":true}`, `{"reset_corps":false,"reset_corps":true}`, `{"season_name":"` + strings.Repeat("a", 81) + `"}`, "", "{"} {
		if _, ok := decodeReset(strings.NewReader(body)); ok {
			t.Errorf("accepted %q", body)
		}
	}
	if req, ok := decodeReset(strings.NewReader(`{"season_name":" Winter ","reset_corps":true}`)); !ok || req.SeasonName != "Winter" || !req.ResetCorps {
		t.Fatal("valid reset request rejected")
	}
}

func TestRegistrationAndSeasonReset(t *testing.T) {
	t.Setenv("SEASON_MODE", "casual")
	f := newAdminFixture(t)
	ctx := t.Context()
	exec := func(q string) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	assert := func(q string) {
		t.Helper()
		var ok bool
		if err := f.pool.QueryRow(ctx, q).Scan(&ok); err != nil || !ok {
			t.Fatal("unexpected database state", q, err)
		}
	}
	const path = "/api/admin/soft_wipe"
	token := f.token("admin")
	exec(`INSERT INTO warps(from_sector,to_sector) VALUES (1,2),(2,1);
		UPDATE sectors SET is_protectorate=true WHERE id=2;
		UPDATE players SET credits=40000,xp=800,level=3,ship_type='FREIGHTER',ship_cargo_upgrades=1,
			ship_turn_upgrades=1,turns=99,turns_max=120,cargo_max=95,cargo_ore=12 WHERE id='pilot-player';
		INSERT INTO corporations(id,name,credits) VALUES('corp','First',248);
		INSERT INTO corp_members(corp_id,player_id,role) VALUES ('corp','pilot-player','LEADER');
		INSERT INTO planets(sector_id,name,owner_corp_id,founder_player_id,storage_ore) VALUES(1,'Test','corp','pilot-player',100);`)
	if err := game.EnsureProtectorateSectors(ctx, f.pool, 2002); err != nil {
		t.Fatal(err)
	}
	w := f.expect(200, "POST", "/api/register", "", map[string]string{"username": "newpilot", "password": integrationPassword})
	var fresh authResponse
	if err := json.Unmarshal(w.Body.Bytes(), &fresh); err != nil || fresh.State.SectorID != 2 || !fresh.Sector.IsProtectorate || fresh.State.Turns != game.BaseTurns() {
		t.Fatal("registration missed protected spawn", err)
	}
	f.expect(400, "POST", path, token, nil)
	t.Setenv("SEASON_MODE", "competitive")
	f.expect(403, "POST", path, token, map[string]bool{})
	t.Setenv("SEASON_MODE", "casual")
	// Abort the final audit write. All previous mutations must roll back.
	exec("ALTER TABLE admin_audit_log ADD CONSTRAINT no_reset CHECK (action <> 'season_reset')")
	f.expect(500, "POST", path, token, map[string]bool{})
	assert("SELECT credits=40000 AND ship_type='FREIGHTER' AND season_id=1 AND (SELECT count(*) FROM seasons)=1 FROM players WHERE id='pilot-player'")
	exec("ALTER TABLE admin_audit_log DROP CONSTRAINT no_reset")
	f.expect(200, "POST", path, token, map[string]any{"season_name": "Second", "reset_corps": false})
	assert(`SELECT bool_and(ship_type='SCOUT' AND ship_cargo_upgrades=0 AND ship_turn_upgrades=0 AND credits=1000
		AND xp=0 AND level=1 AND cargo_max=30 AND cargo_ore=0 AND sector_id=2 AND turns=turns_max
		AND turns_max=(SELECT base_turns FROM turn_rules) AND season_id=(SELECT id FROM seasons WHERE active)) FROM players`)
	assert(`SELECT (SELECT count(*) FROM player_discoveries WHERE sector_id=2)=4
		AND (SELECT count(*) FROM admin_audit_log WHERE action='season_reset' AND actor_user_id='admin')=1
		AND (SELECT credits=0 FROM corporations WHERE id='corp')
		AND (SELECT founder_player_id IS NULL AND owner_corp_id IS NULL AND storage_ore=0 FROM planets WHERE sector_id=1)
		AND NOT EXISTS (SELECT FROM economic_discrepancies)`)
	result, err := game.ExecuteCommand(ctx, f.pool, "pilot-player", game.CommandRequest{Type: "SHIPYARD", Action: "SELL"}, 120)
	if err == nil || result.OK || result.Error != "INVALID_SHIP" {
		t.Fatal("retained ship sale succeeded", err, result.Error)
	}
	f.expect(200, "POST", path, token, map[string]bool{"reset_corps": true})
	assert("SELECT NOT EXISTS (SELECT FROM corporations) AND NOT EXISTS (SELECT FROM corp_members) AND NOT EXISTS(SELECT FROM economic_discrepancies)")
}
