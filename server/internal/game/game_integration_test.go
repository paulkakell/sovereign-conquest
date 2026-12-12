package game

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"sovereignconquest/internal/schema"
)

// newGameTestPool gives every connection in the test its own shared schema.
// Restrict search_path to that schema even when the test drops a table.
func newGameTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("SC_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("SC_TEST_DATABASE_URL is required for PostgreSQL integration")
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
	namespace := fmt.Sprintf("sc_game_test_%d", time.Now().UnixNano())
	identifier := pgx.Identifier{namespace}.Sanitize()
	if _, err := root.Exec(ctx, "CREATE SCHEMA "+identifier); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := root.Exec(ctx, "DROP SCHEMA "+identifier+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	cfg.ConnConfig.RuntimeParams["search_path"] = namespace
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := schema.PrepareSeasonSchema(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if err := schema.Ensure(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}
