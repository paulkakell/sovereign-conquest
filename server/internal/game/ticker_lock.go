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

	tx, err := pool.Begin(ctx)
	if err != nil {
		return false, interval, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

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
	if err := tx.Commit(ctx); err != nil {
		return false, interval, err
	}
	return true, wait, nil
}
