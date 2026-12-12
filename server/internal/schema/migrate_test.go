package schema

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func isolatedSchema(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("SC_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("set SC_TEST_DATABASE_URL to run PostgreSQL migration tests")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	root, err := pgx.ConnectConfig(ctx, cfg.ConnConfig.Copy())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := root.Close(ctx); err != nil {
			t.Error(err)
		}
	})
	name := fmt.Sprintf("sc_schema_%d", time.Now().UnixNano())
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := root.Exec(ctx, "CREATE SCHEMA "+ident); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := root.Exec(ctx, "DROP SCHEMA "+ident+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg.ConnConfig.RuntimeParams["search_path"] = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestRejectOutOfOrderSQL(t *testing.T) {
	for _, names := range [][]string{{"002_late.sql"}, {"001_first.sql", "001_second.sql"}, {"one.sql"}} {
		files := fstest.MapFS{}
		for _, name := range names {
			files["migrations/"+name] = &fstest.MapFile{Data: []byte("SELECT 1")}
		}
		if _, err := steps(files); err == nil {
			t.Fatalf("accepted migration gap: %v", names)
		}
	}
}

func TestMigrationParityAndSerialization(t *testing.T) {
	ctx := t.Context()
	var fresh string
	for _, path := range []string{"empty", "legacy", "current"} {
		t.Run(path, func(t *testing.T) {
			pool := isolatedSchema(t)
			exec := func(query string) {
				t.Helper()
				if _, err := pool.Exec(ctx, query); err != nil {
					t.Fatal(err)
				}
			}
			if path != "empty" {
				exec(seasonPreflightDDL + ddl + userManagementDDL)
				exec(`INSERT INTO users(id,username,password_hash) VALUES('p','pilot','unused');
				INSERT INTO sectors(id,name) VALUES (1,'Home');
				INSERT INTO players(id,user_id,sector_id,season_id,credits) VALUES ('p','p',1,1,1400);
				INSERT INTO corporations(id,name) VALUES ('c','First');
				INSERT INTO planets(sector_id,name,owner_player_id,owner_corp_id) VALUES (1,'Home','p','c');`)
				if path == "legacy" {
					exec(`ALTER TABLE players DROP COLUMN season_id,DROP COLUMN xp,DROP COLUMN ship_type;
					ALTER TABLE users DROP COLUMN session_version,DROP COLUMN account_revision, DROP COLUMN account_status;
					DROP TABLE scheduled_jobs;`)
				}
			}
			errs := make(chan error, 2)
			for i := 0; i < 2; i++ {
				go func() { errs <- Ensure(ctx, pool) }()
			}
			for i := 0; i < 2; i++ {
				if err := <-errs; err != nil {
					t.Fatal(err)
				}
			}
			var catalog string
			if err := pool.QueryRow(ctx, catalogSQL).Scan(&catalog); err != nil {
				t.Fatal(err)
			}
			if path == "empty" {
				fresh = catalog
			} else {
				if fresh != catalog {
					t.Fatal("restored and fresh catalogs differ")
				}
				var ok bool
				if err := pool.QueryRow(ctx, `SELECT p.owner_player_id IS NULL AND p.founder_player_id='p'
					AND p.owner_corp_id='c' AND m.prior_player_id='p' AND m.prior_corp_id='c' AND m.decision='CORP'
					FROM planets p JOIN planet_title_mappings m ON p.id=m.planet_id AND m.sector_id=p.sector_id WHERE p.sector_id=1`).Scan(&ok); err != nil || !ok {
					t.Fatal("incorrect title mapping", err)
				}
				if err := pool.QueryRow(ctx, `SELECT credits=1400 AND season_id=1 AND ship_type='SCOUT' AND xp=0
					AND (SELECT count(*) FROM economic_entries WHERE account_id='p' AND asset='CREDITS' AND entry_kind='OPENING')=1
					FROM players WHERE id='p'`).Scan(&ok); err != nil || !ok {
					t.Fatal("bad balance or backfill", err)
				}
			}
			list, err := steps(migrations)
			if err != nil {
				t.Fatal(err)
			}
			var count int
			if err := pool.QueryRow(ctx, "SELECT count(*) FROM schema_migrations").Scan(&count); err != nil || count != len(list) {
				t.Fatal("incorrect history", count, err)
			}
		})
	}
}

func TestMigrationRollbackAndDrift(t *testing.T) {
	ctx := t.Context()
	pool := isolatedSchema(t)
	broken := fstest.MapFS{"migrations/001_broken.sql": {Data: []byte("CREATE TABLE scratch(id int); SELECT 1/0;")}}
	if err := lockedSchema(ctx, pool, func(tx pgx.Tx) error { return migrate(ctx, tx, broken) }); err == nil {
		t.Fatal("expected migration to roll back")
	}
	var empty bool
	if err := pool.QueryRow(ctx, "SELECT to_regclass('schema_migrations') IS NULL AND to_regclass('scratch') IS NULL AND to_regclass('users') IS NULL").Scan(&empty); err != nil || !empty {
		t.Fatal("partial migration leaked", err)
	}
	if err := Ensure(ctx, pool); err != nil {
		t.Fatal(err)
	}
	for _, query := range []string{
		"ALTER TABLE players DISABLE TRIGGER player_journal",
		"ALTER TABLE players ENABLE TRIGGER player_journal; ALTER TABLE logs ALTER COLUMN message DROP NOT NULL",
		"ALTER TABLE logs ALTER COLUMN message SET NOT NULL; UPDATE schema_migrations SET checksum='invalid' WHERE version=0",
	} {
		if _, err := pool.Exec(ctx, query); err != nil {
			t.Fatal(err)
		}
		if err := Ensure(ctx, pool); err == nil || !strings.Contains(err.Error(), "drift") {
			t.Fatal("undetected drift", err)
		}
	}
}
