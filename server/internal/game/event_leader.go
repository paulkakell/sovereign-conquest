package game

import (
	"context"
	"math/rand"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const eventLeaderLockKey int64 = 77252003

func StartEventTickerLeader(ctx context.Context, pool *pgxpool.Pool, tickSeconds int) {
	if tickSeconds > 0 && tickSeconds < 10 {
		tickSeconds = 10
	}
	rng := rand.New(rand.NewSource(time.Now().UnixNano())) // #nosec G404 -- non-security gameplay events.
	startScheduledTicker(ctx, "event_generation", pool, eventLeaderLockKey, tickSeconds, func(ctx context.Context, tx pgx.Tx) error {
		return generateEvents(ctx, tx, rng)
	})
}

func generateEvents(ctx context.Context, tx pgx.Tx, rng *rand.Rand) error {
	if _, err := tx.Exec(ctx, "UPDATE events SET active=false WHERE active=true AND ends_at <= now()"); err != nil {
		return err
	}
	var activeCount int
	if err := tx.QueryRow(ctx, "SELECT COUNT(1) FROM events WHERE active=true").Scan(&activeCount); err != nil {
		return err
	}
	if activeCount >= 5 || rng.Float64() > 0.35 {
		return nil
	}
	return createRandomEvent(ctx, tx, rng)
}
