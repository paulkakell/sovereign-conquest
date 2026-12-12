package game

import (
	"testing"
)

func TestUniverseGenerationIntegrity(t *testing.T) {
	ctx := t.Context()
	pool := newGameTestPool(t)
	cfg := UniverseConfig{Seed: 2002, Sectors: 25}
	exec := func(q string) {
		t.Helper()
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	exec("ALTER TABLE warps ADD CHECK (from_sector < 3)")
	if err := EnsureUniverse(ctx, pool, cfg); err == nil {
		t.Fatal("interrupted generation reported success")
	}
	var empty bool
	if err := pool.QueryRow(ctx, "SELECT NOT EXISTS (SELECT FROM sectors) AND NOT EXISTS(SELECT FROM universe_generation)").Scan(&empty); err != nil || !empty {
		t.Fatal("partial generation was committed", err)
	}
	exec("ALTER TABLE warps DROP CONSTRAINT warps_from_sector_check")
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { errs <- EnsureUniverse(ctx, pool, cfg) }()
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if err := EnsureProtectorateSectors(ctx, pool, cfg.Seed); err != nil {
		t.Fatal(err)
	}
	if err := EnsureUniverse(ctx, pool, UniverseConfig{Sectors: 350, Seed: 9}); err != nil {
		t.Fatal(err)
	}
	var intact bool
	if err := pool.QueryRow(ctx, `SELECT seed=2002 AND sector_count=25 AND (SELECT count(*) FROM sectors)=25
		AND NOT EXISTS(SELECT FROM economic_discrepancies) FROM universe_generation`).Scan(&intact); err != nil || !intact {
		t.Fatal("unexpected world or balances", err)
	}
	// The old binary left no generation marker. A complete map can be adopted
	// in place, but a broken ring must fail before a new marker is recorded.
	exec("DELETE FROM universe_generation")
	if err := EnsureUniverse(ctx, pool, cfg); err != nil {
		t.Fatal(err)
	}
	exec("DELETE FROM warps WHERE from_sector=1 AND to_sector=2")
	if err := EnsureUniverse(ctx, pool, cfg); err == nil {
		t.Fatal("ignored change to known map")
	}
	exec("DELETE FROM universe_generation")
	if err := EnsureUniverse(ctx, pool, cfg); err == nil {
		t.Fatal("ignored interrupted legacy world")
	}
}

func TestProtectedStartAndInvasion(t *testing.T) {
	ctx := t.Context()
	pool := newGameTestPool(t)
	if err := EnsureUniverse(ctx, pool, UniverseConfig{Sectors: 30, Seed: 2002}); err != nil {
		t.Fatal(err)
	}
	if err := EnsureProtectorateSectors(ctx, pool, 2002); err != nil {
		t.Fatal(err)
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, err := starter(ctx, tx)
	if err != nil {
		t.Fatal(err)
	}
	credits := p.Credits
	if _, err := tx.Exec(ctx, `INSERT INTO events(sector_id,kind,title,description,ends_at)
		VALUES ($1,'INVASION','Legacy event','legacy',now()+interval '1 hour')`, p.SectorID); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := applySectorEventOnEntry(ctx, tx, &p); err != nil || p.Credits != credits {
		t.Fatal("lost credits in protected sector", err)
	}
	if _, err := tx.Exec(ctx, "UPDATE sectors SET is_protectorate=false"); err != nil {
		t.Fatal(err)
	}
	if _, err := starter(ctx, tx); err == nil {
		t.Fatal("unprotected spawn")
	}
}
