package game

import (
	"context"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	portTickerLockKey   int64 = 77252001
	planetTickerLockKey int64 = 77252002
)

func StartPortTicker(ctx context.Context, pool *pgxpool.Pool, tickSeconds int) {
	startScheduledTicker(ctx, "port_regeneration", pool, portTickerLockKey, tickSeconds, regeneratePorts)
}

// A buyer consumes stock to make room for incoming trades. A seller produces it.
// Each commodity at a port can have a different mode and regeneration rate.
func regeneratePorts(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `
		UPDATE ports SET
			ore_qty = CASE ore_mode
				WHEN 'BUY' THEN GREATEST(0, ore_qty - ore_regen)
				WHEN 'SELL' THEN LEAST(ore_base_qty, ore_qty + ore_regen)
				ELSE ore_qty END,
			organics_qty = CASE organics_mode
				WHEN 'BUY' THEN GREATEST(0, organics_qty - organics_regen)
				WHEN 'SELL' THEN LEAST(organics_base_qty, organics_qty + organics_regen)
				ELSE organics_qty END,
			equipment_qty = CASE equipment_mode
				WHEN 'BUY' THEN GREATEST(0, equipment_qty - equipment_regen)
				WHEN 'SELL' THEN LEAST(equipment_base_qty, equipment_qty + equipment_regen)
				ELSE equipment_qty END
	`)
	return err
}

func StartPlanetTicker(ctx context.Context, pool *pgxpool.Pool, tickSeconds int) {
	startScheduledTicker(ctx, "planet_production", pool, planetTickerLockKey, tickSeconds, producePlanets)
}

func producePlanets(ctx context.Context, tx pgx.Tx) error {
	_, err := tx.Exec(ctx, `
		UPDATE planets SET
			storage_ore = LEAST(storage_max, storage_ore + production_ore),
			storage_organics = LEAST(storage_max, storage_organics + production_organics),
			storage_equipment = LEAST(storage_max, storage_equipment + production_equipment),
			last_produced = now()
	`)
	return err
}

func startScheduledTicker(
	ctx context.Context,
	name string,
	pool *pgxpool.Pool,
	lockKey int64,
	tickSeconds int,
	work func(context.Context, pgx.Tx) error,
) {
	if tickSeconds <= 0 {
		slog.Info("scheduled task disabled", "task", name)
		return
	}
	if tickSeconds < 5 {
		tickSeconds = 5
	}

	if int64(tickSeconds) > int64(time.Duration(1<<63-1)/time.Second) {
		slog.Error("scheduled interval exceeds supported duration", "task", name, "seconds", tickSeconds)
		return
	}
	interval := time.Duration(tickSeconds) * time.Second
	go func() {
		timer := time.NewTimer(interval)
		defer timer.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-timer.C:
				executed, wait, err := runScheduledTask(ctx, pool, name, lockKey, interval, work)
				timer.Reset(wait)
				if err != nil {
					slog.Error("scheduled task failed", "task", name, "error", err)
					continue
				}
				if executed {
					slog.Debug("scheduled task completed", "task", name)
				}
			}
		}
	}()
}
