package game

import (
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func newCorpTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := newGameTestPool(t)
	_, err := pool.Exec(t.Context(), `
		INSERT INTO sectors(id,name) VALUES (1,'Home');
		INSERT INTO users(id,username,password_hash) VALUES
			('a','Alice','unused'), ('b','Bob','unused'), ('c','Carol','unused'), ('d','Dave','unused');
		INSERT INTO players(id,user_id,sector_id,season_id,credits,turns)
			SELECT id,id,1,1,1000,50 FROM users;
		INSERT INTO corporations(id,name) VALUES ('one','First'), ('two','Second');
		INSERT INTO corp_members(corp_id,player_id,role) VALUES
			('one','a','LEADER'), ('one','b','MEMBER'), ('two','c','LEADER');
	`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestCorpSayDeliversOncePerMember(t *testing.T) {
	pool := newCorpTestPool(t)
	ctx := t.Context()
	cmd := CommandRequest{Type: "CORP", Action: "SAY", Text: "  O'Brien\nreports in  "}
	for _, tc := range []struct {
		command CommandRequest
		code    string
	}{
		{cmd, "NOT_IN_CORP"},
		{CommandRequest{Type: "CORP", Action: "CREATE", Name: "FIRST"}, "NAME_UNAVAILABLE"},
	} {
		response, err := ExecuteCommand(ctx, pool, "d", tc.command, 120)
		var rejection CommandError
		if !errors.As(err, &rejection) || response.OK || response.Error != tc.code {
			t.Fatalf("expected %s, got %+v, %v", tc.code, response, err)
		}
	}
	response, err := ExecuteCommand(ctx, pool, "a", cmd, 120)
	if err != nil || !response.OK || response.Message != "Corp message sent." {
		t.Fatalf("send returned %+v, %v", response, err)
	}
	const payload = "[First] Alice: O'Brien reports in"
	if len(response.Logs) != 1 || response.Logs[0].Message != payload {
		t.Fatalf("unexpected sender logs: %+v", response.Logs)
	}
	var messages int
	if err := pool.QueryRow(ctx, "SELECT COUNT(*) FROM corp_messages WHERE corp_id='one' AND player_id='a' AND message=$1", "O'Brien reports in").Scan(&messages); err != nil || messages != 1 {
		t.Fatalf("expected one saved message, got %d, %v", messages, err)
	}
	for _, player := range []string{"a", "b", "c", "d"} {
		logs, err := LoadRecentLogs(ctx, pool, player, 20)
		if err != nil {
			t.Fatal(err)
		}
		if player == "c" || player == "d" {
			if len(logs) != 0 {
				t.Fatalf("outsider %s received %+v", player, logs)
			}
		} else if len(logs) != 1 || logs[0].Kind != "CORP" || logs[0].Message != payload {
			t.Fatalf("wrong delivery to %s: %+v", player, logs)
		}
	}
}

func TestCommandFailuresRollBack(t *testing.T) {
	say := CommandRequest{Type: "CORP", Action: "SAY", Text: "Test"}
	for _, tc := range []struct {
		name    string
		command CommandRequest
		setup   string
	}{
		{"recipient write fails", say, "ALTER TABLE logs ADD CHECK (player_id <> 'b')"},
		{"recipient row silently skipped", say, `
			CREATE FUNCTION skip_recipient() RETURNS trigger LANGUAGE plpgsql AS $$
				BEGIN RETURN NULL; END; $$;
			CREATE TRIGGER skip_recipient BEFORE INSERT ON logs
				FOR EACH ROW WHEN (NEW.player_id='b') EXECUTE FUNCTION skip_recipient();
		`},
		{"log write fails after deposit", CommandRequest{Type: "CORP", Action: "DEPOSIT", Quantity: 12}, "ALTER TABLE logs ADD CHECK (kind <> 'ACTION')"},
		{"player save fails after delivery", say, "ALTER TABLE players ADD CHECK (credits < 1000) NOT VALID"},
		{"sector read fails after delivery", say, "ALTER TABLE mines RENAME TO missing_mines"},
		{"commit fails after delivery", say, `
			ALTER TABLE logs ADD CONSTRAINT singleton_kind UNIQUE(kind) DEFERRABLE INITIALLY DEFERRED;
		`},
		{"save fails on rejection", CommandRequest{Type: "MOVE", To: -1}, "ALTER TABLE players ADD CHECK (credits < 1000) NOT VALID"},
		{"commit fails on insufficient turns", CommandRequest{Type: "SCAN"}, `
			UPDATE players SET turns=0 WHERE id='a';
			CREATE FUNCTION reject_save() RETURNS trigger LANGUAGE plpgsql AS $$
				BEGIN RAISE EXCEPTION 'deferred save failed'; END; $$;
			CREATE CONSTRAINT TRIGGER reject_save AFTER UPDATE ON players
				DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION reject_save();
		`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := t.Context()
			pool := newCorpTestPool(t)
			if _, err := pool.Exec(ctx, tc.setup); err != nil {
				t.Fatal(err)
			}
			response, err := ExecuteCommand(ctx, pool, "a", tc.command, 120)
			var rejection CommandError
			if err == nil || errors.As(err, &rejection) || response.OK || response.Error != "db error" || response.Message != "" {
				t.Fatalf("expected database failure, got %+v, %v", response, err)
			}
			var rolledBack bool
			err = pool.QueryRow(ctx, `
				SELECT NOT EXISTS (SELECT 1 FROM corp_messages)
					AND NOT EXISTS (SELECT 1 FROM logs)
					AND (SELECT credits=1000 FROM players WHERE id='a')
					AND (SELECT credits=0 FROM corporations WHERE id='one')
			`).Scan(&rolledBack)
			if err != nil || !rolledBack {
				t.Fatalf("expected all command writes to roll back, got %v, %v", rolledBack, err)
			}
		})
	}
}

// Two members can send before either commits. The foreign key for a delivered
// log needs a key-share lock on its recipient, even if that player is mid-turn.
func TestConcurrentCorpSendersCanDeliverBeforeCommit(t *testing.T) {
	ctx := t.Context()
	pool := newCorpTestPool(t)
	first, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = first.Rollback(ctx) }()
	second, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = second.Rollback(ctx) }()
	for _, tx := range []pgx.Tx{first, second} {
		if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '2s'"); err != nil {
			t.Fatal(err)
		}
	}
	a, err := LoadPlayerForUpdate(ctx, first, "a")
	if err != nil {
		t.Fatal(err)
	}
	b, err := LoadPlayerForUpdate(ctx, second, "b")
	if err != nil {
		t.Fatal(err)
	}
	if result, err := corpSay(ctx, first, a, "First"); err != nil || !result.OK {
		t.Fatalf("first delivery: %+v, %v", result, err)
	}
	if result, err := corpSay(ctx, second, b, "Second"); err != nil || !result.OK {
		t.Fatalf("second delivery: %+v, %v", result, err)
	}
	for _, tx := range []pgx.Tx{first, second} {
		if err := tx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"a", "b"} {
		logs, err := LoadRecentLogs(ctx, pool, id, 20)
		if err != nil || len(logs) != 2 || logs[0].Message == logs[1].Message {
			t.Fatalf("expected both messages for %s: %+v, %v", id, logs, err)
		}
	}
}
