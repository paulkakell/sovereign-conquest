package game

import (
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func checkCorpCommand(t *testing.T, pool *pgxpool.Pool, player string, cmd CommandRequest, wantCode string) CommandResponse {
	t.Helper()
	r, err := ExecuteCommand(t.Context(), pool, player, cmd, 120)
	var rejection CommandError
	if r.OK != (wantCode == "") || r.Error != wantCode || (err != nil && !errors.As(err, &rejection)) {
		t.Fatalf("player %s, %+v expected %q, got %+v, %v", player, cmd, wantCode, r, err)
	}
	return r
}

func TestCorpRecruitmentAndRoleBoundaries(t *testing.T) {
	pool := newCorpTestPool(t)
	run := func(id, action, name, text, code string) CommandResponse {
		t.Helper()
		return checkCorpCommand(t, pool, id, CommandRequest{Type: "CORP", Action: action, Name: name, Text: text, Quantity: 1}, code)
	}
	run("b", "POLICY", "INVITE", "", "FORBIDDEN")
	run("b", "ROLE", "Bob", "LEADER", "FORBIDDEN")
	run("a", "ROLE", "Alice", "OFFICER", "FORBIDDEN")
	run("a", "ROLE", "Carol", "LEADER", "NOT_FOUND")
	run("a", "POLICY", "APPLICATION", "", "")
	run("d", "JOIN", "First", "", "APPLICATION_REQUIRED")
	run("d", "APPLY", "First", "", "")
	run("d", "APPLY", "First", "", "ALREADY_PENDING")
	run("b", "PENDING", "", "", "FORBIDDEN")
	if !strings.Contains(run("a", "PENDING", "", "", "").Message, "Dave") {
		t.Fatal("applicant missing")
	}
	run("c", "ACCEPT", "Dave", "", "NOT_FOUND")
	run("d", "CANCEL", "First", "", "")
	run("a", "ACCEPT", "Dave", "", "NOT_FOUND")
	run("d", "APPLY", "First", "", "")
	run("a", "REJECT", "Dave", "", "")
	run("d", "APPLY", "First", "", "")
	run("a", "ACCEPT", "Dave", "", "")
	if !strings.Contains(run("d", "ROSTER", "", "", "").Message, "Alice") {
		t.Fatal("member roster missing")
	}
	run("d", "WITHDRAW", "", "", "FORBIDDEN")
	run("a", "DEPOSIT", "", "", "")
	run("a", "ROLE", "Dave", "OFFICER", "")
	run("d", "WITHDRAW", "", "", "")
	run("d", "ROLE", "Dave", "LEADER", "FORBIDDEN")
	run("a", "ROLE", "Dave", "MEMBER", "")
	run("d", "WITHDRAW", "", "", "FORBIDDEN")
	run("a", "KICK", "Dave", "", "")
	run("d", "ROSTER", "", "", "NOT_IN_CORP")
	run("a", "POLICY", "INVITE", "", "")
	run("d", "JOIN", "First", "", "INVITE_REQUIRED")
	run("d", "APPLY", "First", "", "APPLICATION_CLOSED")
	run("a", "INVITE", "Dave", "", "")
	if !strings.Contains(run("d", "INVITES", "", "", "").Message, "First") {
		t.Fatal("invitation missing")
	}
	run("a", "REVOKE", "Dave", "", "")
	run("d", "JOIN", "First", "", "INVITE_REQUIRED")
	run("a", "INVITE", "Dave", "", "")
	run("d", "JOIN", "First", "", "")
	run("d", "LEAVE", "", "", "")
	run("d", "JOIN", "First", "", "INVITE_REQUIRED")
	run("a", "ROLE", "Bob", "LEADER", "")
	run("a", "KICK", "Bob", "", "FORBIDDEN")
	run("b", "POLICY", "OPEN", "", "")
	run("d", "JOIN", "First", "", "")
	run("b", "LEAVE", "", "", "")
	if got := run("a", "INFO", "", "", "").State.CorpRole; got != "LEADER" {
		t.Fatalf("expected officer succession, got %s", got)
	}
	var count int
	if err := pool.QueryRow(t.Context(), "SELECT count(*) FROM corp_audit WHERE corp_id='one' AND action='SUCCESSION' AND subject='a'").Scan(&count); err != nil || count != 1 {
		t.Fatalf("succession audit count=%d err=%v", count, err)
	}
}

func TestPlanetTitleConfirmationAndRevocation(t *testing.T) {
	pool := newCorpTestPool(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, "UPDATE players SET credits=10000"); err != nil {
		t.Fatal(err)
	}
	planet := func(id, action, name, text string, to int, code string) CommandResponse {
		t.Helper()
		return checkCorpCommand(t, pool, id, CommandRequest{Type: "PLANET", Action: action, Name: name, Text: text, To: to, Commodity: "ORE", Quantity: 1}, code)
	}
	r := planet("b", "COLONIZE", "Kepler", "", 0, "")
	if r.Sector.Planet == nil || r.Sector.Planet.OwnerType != "PLAYER" {
		t.Fatal("colonization must start as personal property")
	}
	if _, err := pool.Exec(ctx, "UPDATE planets SET storage_ore=37"); err != nil {
		t.Fatal(err)
	}
	planet("b", "TRANSFER", "First", "", 1, "CONFIRM_REQUIRED")
	planet("b", "TRANSFER", "Second", "CONFIRM", 1, "CONFIRM_REQUIRED")
	planet("b", "TRANSFER", "First", "CONFIRM", 2, "CONFIRM_REQUIRED")
	planet("a", "TRANSFER", "First", "CONFIRM", 1, "NOT_OWNER")
	planet("a", "LOAD", "", "", 0, "NO_ACCESS")
	planet("d", "TRANSFER", "First", "CONFIRM", 1, "NOT_IN_CORP")
	r = planet("b", "TRANSFER", "First", "CONFIRM", 1, "")
	if r.Sector.Planet.OwnerType != "CORP" || r.Sector.Planet.StorageOre != 37 {
		t.Fatal("incorrect transfer")
	}
	planet("b", "TRANSFER", "First", "CONFIRM", 1, "NOT_OWNER")
	planet("b", "LOAD", "", "", 0, "FORBIDDEN")
	planet("b", "UPGRADE_CITADEL", "", "", 0, "FORBIDDEN")
	planet("a", "LOAD", "", "", 0, "")
	planet("a", "UPGRADE_CITADEL", "", "", 0, "")
	if _, err := pool.Exec(ctx, "UPDATE planets SET owner_player_id='b'"); err == nil {
		t.Fatal("allowed dual title")
	}
	checkCorpCommand(t, pool, "b", CommandRequest{Type: "CORP", Action: "LEAVE"}, "")
	planet("b", "LOAD", "", "", 0, "NO_ACCESS")
	planet("b", "UNLOAD", "", "", 0, "NO_ACCESS")
	r = planet("b", "INFO", "", "", 0, "")
	if strings.Contains(r.Message, "36/") || r.Sector.Planet.StorageOre != 0 {
		t.Fatal("former member received protected cargo counts")
	}
	checkCorpCommand(t, pool, "a", CommandRequest{Type: "CORP", Action: "LEAVE"}, "ASSETS_REMAIN")
	var valid bool
	err := pool.QueryRow(ctx, `
		SELECT founder_player_id='b' AND owner_player_id IS NULL AND owner_corp_id='one'
		AND storage_ore=36 AND citadel_level=1
		AND (SELECT count(*) FROM corp_audit WHERE action='PLANET_TRANSFER' AND actor_player_id='b')=1
		FROM planets WHERE sector_id=1`).Scan(&valid)
	if err != nil || !valid {
		t.Fatalf("incorrect title or audit: %v %v", valid, err)
	}
}

func TestCorpConcurrentSuccessionAndAuditFailure(t *testing.T) {
	pool := newCorpTestPool(t)
	ctx := t.Context()
	checkCorpCommand(t, pool, "d", CommandRequest{Type: "CORP", Action: "JOIN", Name: "First"}, "")
	if _, err := pool.Exec(ctx, "ALTER TABLE corp_audit ADD CONSTRAINT reject_role CHECK(action<>'ROLE')"); err != nil {
		t.Fatal(err)
	}
	_, err := ExecuteCommand(ctx, pool, "a", CommandRequest{Type: "CORP", Action: "ROLE", Name: "Bob", Text: "LEADER"}, 120)
	var rejected CommandError
	if err == nil || errors.As(err, &rejected) {
		t.Fatalf("audit failure must roll back: %v", err)
	}
	if _, err := pool.Exec(ctx, "ALTER TABLE corp_audit DROP CONSTRAINT reject_role"); err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, name := range []string{"Bob", "Dave"} {
		go func() {
			<-start
			_, err := ExecuteCommand(ctx, pool, "a", CommandRequest{Type: "CORP", Action: "ROLE", Name: name, Text: "LEADER"}, 120)
			results <- err
		}()
	}
	close(start)
	wins := 0
	for range 2 {
		err := <-results
		if err == nil {
			wins++
		} else if !errors.As(err, &rejected) {
			t.Fatal(err)
		}
	}
	var leaders, records int
	err = pool.QueryRow(ctx, `
		SELECT count(*),(SELECT count(*) FROM corp_audit WHERE action='ROLE')
		FROM corp_members WHERE corp_id='one' AND role='LEADER'`).Scan(&leaders, &records)
	if err != nil || wins != 1 || leaders != 1 || records != 1 {
		t.Fatalf("wins=%d leaders=%d records=%d err=%v", wins, leaders, records, err)
	}
}

func TestCorpBalanceBounds(t *testing.T) {
	pool := newCorpTestPool(t)
	if _, err := pool.Exec(t.Context(), `
		UPDATE corporations SET credits=9223372036854775807 WHERE id='one';
		UPDATE players SET credits=9223372036854775807 WHERE id='a'`); err != nil {
		t.Fatal(err)
	}
	for _, action := range []string{"DEPOSIT", "WITHDRAW"} {
		result := checkCorpCommand(t, pool, "a", CommandRequest{Type: "CORP", Action: action, Quantity: 1}, "BALANCE_LIMIT")
		if result.State.Credits != 1<<63-1 || result.State.CorpCredits != 1<<63-1 {
			t.Fatal("balance changed on rejection")
		}
	}
}

func TestCorpApplicationAdmissionRace(t *testing.T) {
	pool := newCorpTestPool(t)
	ctx := t.Context()
	for _, leader := range []string{"a", "c"} {
		checkCorpCommand(t, pool, leader, CommandRequest{Type: "CORP", Action: "POLICY", Name: "APPLICATION"}, "")
	}
	for _, name := range []string{"First", "Second"} {
		checkCorpCommand(t, pool, "d", CommandRequest{Type: "CORP", Action: "APPLY", Name: name}, "")
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for _, leader := range []string{"a", "c"} {
		go func() {
			<-start
			_, err := ExecuteCommand(ctx, pool, leader, CommandRequest{Type: "CORP", Action: "ACCEPT", Name: "Dave"}, 120)
			results <- err
		}()
	}
	close(start)
	wins := 0
	for range 2 {
		var rejected CommandError
		if err := <-results; err == nil {
			wins++
		} else if !errors.As(err, &rejected) {
			t.Fatal(err)
		}
	}
	var memberships, pending int
	err := pool.QueryRow(ctx, `
		SELECT count(*),(SELECT count(*) FROM corp_requests WHERE player_id='d')
		FROM corp_members WHERE player_id='d'`).Scan(&memberships, &pending)
	if err != nil || wins != 1 || memberships != 1 || pending != 0 {
		t.Fatalf("wins=%d memberships=%d pending=%d err=%v", wins, memberships, pending, err)
	}
}
