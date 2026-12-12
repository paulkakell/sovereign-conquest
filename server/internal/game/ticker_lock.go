package game

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// nextTick anchors the schedule to the last processed deadline, not a worker's
// local wake-up time. One execution covers the latest due interval after downtime.
// An interval change takes effect relative to the last processed deadline.
func nextTick(now, last time.Time, interval time.Duration) (due bool, wait time.Duration) {
	if last.IsZero() {
		return true, interval
	}
	elapsed := now.Sub(last)
	if elapsed < interval {
		return false, interval - elapsed
	}
	return true, interval - elapsed%interval
}

// Each task keeps the advisory lock through commit. A later worker must also
// read the persisted deadline, even if nobody else holds the lock anymore.
func runScheduledTask(
	ctx context.Context,
	pool *pgxpool.Pool,
	name string,
	lockKey int64,
	interval time.Duration,
	work func(context.Context, pgx.Tx) error,
) (bool, time.Duration, error) {
	if pool == nil {
		return false, interval, fmt.Errorf("database pool is required")
	}
	if interval < time.Second || interval%time.Second != 0 {
		return false, interval, fmt.Errorf("scheduled interval must be positive whole seconds")
	}

	executed, wait, err := executeJob(ctx, pool, name, lockKey, interval, work)
	if err != nil && ctx.Err() == nil {
		// The failed work has already rolled back. Never store raw errors or SQL.
		logCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if _, writeErr := pool.Exec(logCtx, `UPDATE job_health SET last_failure_at=clock_timestamp(),
			consecutive_failures=consecutive_failures+1 WHERE name=$1`, name); writeErr != nil {
			return false, wait, errors.Join(err, writeErr)
		}
	}
	return executed, wait, err
}

func executeJob(ctx context.Context, pool *pgxpool.Pool, name string, lockKey int64, interval time.Duration, work func(context.Context, pgx.Tx) error) (bool, time.Duration, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, interval, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(77252006)"); err != nil {
		return false, interval, err
	}
	var acquired bool
	if err := tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock($1)", lockKey).Scan(&acquired); err != nil {
		return false, interval, err
	}
	if !acquired {
		return false, interval, nil
	}

	// Read in a new statement after locking so the snapshot includes any
	// preceding worker's commit. All replicas use the database clock.
	var now, last time.Time
	err = tx.QueryRow(ctx, `
		SELECT clock_timestamp(), next_due_at - interval_seconds * interval '1 second'
		FROM scheduled_jobs WHERE name=$1
	`, name).Scan(&now, &last)
	if errors.Is(err, pgx.ErrNoRows) {
		err = tx.QueryRow(ctx, "SELECT clock_timestamp()").Scan(&now)
	}
	if err != nil {
		return false, interval, err
	}
	due, wait := nextTick(now, last, interval)
	if !due {
		return false, wait, nil
	}
	if err := work(ctx, tx); err != nil {
		return false, interval, err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO scheduled_jobs(name, interval_seconds, next_due_at)
		VALUES ($1, $2, $3)
		ON CONFLICT (name) DO UPDATE
		SET interval_seconds=EXCLUDED.interval_seconds, next_due_at=EXCLUDED.next_due_at
	`, name, int64(interval/time.Second), now.Add(wait))
	if err != nil {
		return false, interval, err
	}
	// The run and its seed are recorded in the same transaction as production.
	// A patrol can be reproduced with its seed and sector ID without persisting
	// a copy of every sector on every tick. Keep one week of run history.
	deadline := now.Add(wait - interval)
	if _, err = tx.Exec(ctx, `
		INSERT INTO job_runs(name,deadline,draw_seed,outcome)
		SELECT name,$2,next_seed,CASE name
		 WHEN 'event_generation' THEN coalesce((SELECT jsonb_build_object('kind',kind,'sector',sector_id,
		   'commodity',commodity,'price_percent',price_percent,'severity',severity,'ends_at',ends_at)
		   FROM events WHERE started_at=now() AND active LIMIT 1),'{"created":false}'::jsonb)
		 WHEN 'protectorate_patrol' THEN jsonb_build_object('algorithm','sector-hash-v1')
		 ELSE '{"applied":true}'::jsonb END
		FROM job_health WHERE name=$1`, name, deadline); err != nil {
		return false, interval, err
	}
	if _, err = tx.Exec(ctx, `UPDATE job_health SET next_seed=DEFAULT,
		last_success_at=clock_timestamp(),consecutive_failures=0 WHERE name=$1`, name); err != nil {
		return false, interval, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM job_runs WHERE name=$1 AND deadline < now()-interval '7 days'`, name); err != nil {
		return false, interval, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, interval, err
	}
	return true, wait, nil
}
