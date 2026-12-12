package game

import (
	"context"
	"errors"
	"math/rand"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"sovereignconquest/internal/schema"
)

func TestNextTickKeepsOriginalCadence(t *testing.T) {
	last := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	const period = 10 * time.Second
	for _, tc := range []struct {
		elapsed time.Duration
		due     bool
		wait    time.Duration
	}{
		{3 * time.Second, false, 7 * time.Second},
		{period - time.Microsecond, false, time.Microsecond},
		{period, true, period},
		{period + time.Millisecond, true, period - time.Millisecond},
		{48*time.Hour + 2*time.Second, true, 8 * time.Second},
	} {
		due, wait := nextTick(last.Add(tc.elapsed), last, period)
		if due != tc.due || wait != tc.wait {
			t.Errorf("elapsed %v: due=%v wait=%v, want %v %v", tc.elapsed, due, wait, tc.due, tc.wait)
		}
	}
}

func TestScheduledWorkersShareDeadline(t *testing.T) {
	ctx := t.Context()
	pool := newGameTestPool(t)
	other, err := pgxpool.NewWithConfig(ctx, pool.Config())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := pool.Exec(ctx, `
		INSERT INTO sectors(id,name) VALUES (1,'one');
		INSERT INTO planets(sector_id,name,production_ore) VALUES (1,'planet',7)`); err != nil {
		t.Fatal(err)
	}
	const name = "planet_production"
	checkOre := func(want int) {
		t.Helper()
		var ore int
		if err := pool.QueryRow(ctx, "SELECT storage_ore FROM planets WHERE sector_id=1").Scan(&ore); err != nil || ore != want {
			t.Fatalf("ore=%d want=%d err=%v", ore, want, err)
		}
	}
	run := func(worker *pgxpool.Pool, period time.Duration, want bool) {
		t.Helper()
		ran, wait, err := runScheduledTask(ctx, worker, name, planetTickerLockKey, period, producePlanets)
		if err != nil || ran != want || wait <= 0 || wait > period {
			t.Fatalf("ran=%v want=%v wait=%v err=%v", ran, want, wait, err)
		}
	}

	// A second pool attempts the same job while the lock is held, and again
	// after commit. The lock covers the first case, the deadline the second.
	ran, _, err := runScheduledTask(ctx, pool, name, planetTickerLockKey, time.Minute, func(ctx context.Context, tx pgx.Tx) error {
		run(other, time.Minute, false)
		return producePlanets(ctx, tx)
	})
	if err != nil || !ran {
		t.Fatalf("first execution ran=%v err=%v", ran, err)
	}
	run(other, time.Minute, false)
	checkOre(7)

	// Re-applying startup DDL cannot clear the deadline. Move the schedule
	// back by half a period to model staggered timers without sleeping.
	if err := schema.Ensure(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE scheduled_jobs SET next_due_at=clock_timestamp()+interval '30 seconds'"); err != nil {
		t.Fatal(err)
	}
	run(other, time.Minute, false)
	run(other, 20*time.Second, true)
	run(pool, 20*time.Second, false)
	checkOre(14)

	// Downtime rolls forward to the next deadline in one bounded mutation.
	if _, err := pool.Exec(ctx, "UPDATE scheduled_jobs SET next_due_at=clock_timestamp()-interval '1 day'"); err != nil {
		t.Fatal(err)
	}
	run(pool, time.Minute, true)
	run(other, time.Minute, false)
	checkOre(21)
}

func TestScheduledFailureRollsBackAndRetries(t *testing.T) {
	ctx := t.Context()
	pool := newGameTestPool(t)
	if _, err := pool.Exec(ctx, "INSERT INTO sectors(id,name,is_protectorate) VALUES (1,'one',true)"); err != nil {
		t.Fatal(err)
	}
	injected := errors.New("stop after patrol update")
	ran, _, err := runScheduledTask(ctx, pool, "protectorate_patrol", protectorateTickerLockKey, time.Minute, func(ctx context.Context, tx pgx.Tx) error {
		if err := updateProtectorate(ctx, tx); err != nil {
			return err
		}
		return injected
	})
	if ran || !errors.Is(err, injected) {
		t.Fatalf("expected patrol failure: ran=%v err=%v", ran, err)
	}
	var jobs, fighters int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM scheduled_jobs),protectorate_fighters FROM sectors WHERE id=1").Scan(&jobs, &fighters); err != nil || jobs != 0 || fighters != 0 {
		t.Fatalf("failed task changed database: jobs=%d fighters=%d err=%v", jobs, fighters, err)
	}
	for _, want := range []bool{true, false} {
		ran, _, err = runScheduledTask(ctx, pool, "protectorate_patrol", protectorateTickerLockKey, time.Minute, updateProtectorate)
		if err != nil || ran != want {
			t.Fatalf("patrol retry ran=%v want=%v err=%v", ran, want, err)
		}
	}
	if err := pool.QueryRow(ctx, "SELECT protectorate_fighters FROM sectors WHERE id=1").Scan(&fighters); err != nil || fighters < protectorateMinFighters || fighters > protectorateMaxFighters {
		t.Fatalf("patrol count %d out of bounds: %v", fighters, err)
	}

	// Reverse the additive migration in the isolated test schema.
	if _, err := pool.Exec(ctx, "DROP TABLE scheduled_jobs"); err != nil {
		t.Fatal(err)
	}
	if err := schema.Ensure(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var restored int
	if err := pool.QueryRow(ctx, "SELECT (SELECT count(*) FROM scheduled_jobs),protectorate_fighters FROM sectors WHERE id=1").Scan(&jobs, &restored); err != nil || jobs != 0 || restored != fighters {
		t.Fatalf("migration modified world state: jobs=%d fighters=%d err=%v", jobs, restored, err)
	}
}

func TestScheduledEventsAndPortsAdvanceIndependently(t *testing.T) {
	ctx := t.Context()
	pool := newGameTestPool(t)
	if _, err := pool.Exec(ctx, `
		INSERT INTO sectors(id,name,is_protectorate) VALUES (1,'one',true);
		INSERT INTO events(kind,sector_id,title,description,ends_at) VALUES ('LIMITED',1,'expired','test',now()-interval '1 second')`); err != nil {
		t.Fatal(err)
	}
	if err := EnsureProtectorateSectors(ctx, pool, 2002); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, "UPDATE ports SET ore_qty=0"); err != nil {
		t.Fatal(err)
	}
	event := func(ctx context.Context, tx pgx.Tx) error {
		// This seed exercises the creation branch after expiring the old event.
		return generateEvents(ctx, tx, rand.New(rand.NewSource(2)))
	}
	for _, want := range []bool{true, false} {
		ran, _, err := runScheduledTask(ctx, pool, "event_generation", eventLeaderLockKey, time.Minute, event)
		if err != nil || ran != want {
			t.Fatalf("event ran=%v want=%v err=%v", ran, want, err)
		}
		ran, _, err = runScheduledTask(ctx, pool, "port_regeneration", portTickerLockKey, time.Minute, regeneratePorts)
		if err != nil || ran != want {
			t.Fatalf("port ran=%v want=%v err=%v", ran, want, err)
		}
	}
	var expired, active int
	var once bool
	err := pool.QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE NOT active),count(*) FILTER (WHERE active AND ends_at>now()),
			(SELECT ore_qty=ore_regen FROM ports WHERE sector_id=1) FROM events`).Scan(&expired, &active, &once)
	if err != nil || expired != 1 || active != 1 || !once {
		t.Fatalf("expired=%d active=%d one regeneration=%v err=%v", expired, active, once, err)
	}
}
