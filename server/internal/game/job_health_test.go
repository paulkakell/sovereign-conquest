package game

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

func TestPatrolRollbackReusesDrawAndRecordsFailure(t *testing.T) {
	ctx := t.Context()
	pool := newGameTestPool(t)
	if _, err := pool.Exec(ctx, "INSERT INTO sectors(id,name,is_protectorate) VALUES(1,'Home',true)"); err != nil {
		t.Fatal(err)
	}
	var attempts []int
	retry := errors.New("retry tick")
	work := func(ctx context.Context, tx pgx.Tx) error {
		if err := updateProtectorate(ctx, tx); err != nil {
			return err
		}
		var n int
		if err := tx.QueryRow(ctx, "SELECT protectorate_fighters FROM sectors WHERE id=1").Scan(&n); err != nil {
			return err
		}
		attempts = append(attempts, n)
		if len(attempts) == 1 {
			return retry
		}
		return nil
	}
	for i := 0; i < 2; i++ {
		ran, _, err := runScheduledTask(ctx, pool, "protectorate_patrol", protectorateTickerLockKey, time.Minute, work)
		if i == 0 && (!errors.Is(err, retry) || ran) || i == 1 && (err != nil || !ran) {
			t.Fatalf("attempt %d: %v", i, err)
		}
		var failures, runs int
		var failure bool
		if err := pool.QueryRow(ctx, "SELECT consecutive_failures,last_failure_at IS NOT NULL,(SELECT count(*) FROM job_runs) FROM job_health WHERE name='protectorate_patrol'").Scan(&failures, &failure, &runs); err != nil || !failure || failures != 1-i || runs != i {
			t.Fatalf("failure count %d, runs %d: %v", failures, runs, err)
		}
	}
	if attempts[0] != attempts[1] {
		t.Fatal("rerolled patrol on retry")
	}
}
