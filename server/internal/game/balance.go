package game

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
)

const defaultBaseTurns = 100

var activeTurnBase atomic.Int32

// BaseTurns is read by registration, reset and every hull purchase or sale.
func BaseTurns() int {
	if n := activeTurnBase.Load(); n != 0 {
		return int(n)
	}
	return defaultBaseTurns
}

// ConfigureTurns applies a rule change exactly once per database at startup.
// Updating the cap never grants turns. A decrease must not destroy saved turns.
func ConfigureTurns(ctx context.Context, pool *pgxpool.Pool, raw string) error {
	base := defaultBaseTurns
	if v := strings.TrimSpace(raw); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < defaultBaseTurns || n > 720 {
			return fmt.Errorf("BASE_TURNS must be an integer from 100 through 720")
		}
		base = n
	}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var previous int
	if err := tx.QueryRow(ctx, "SELECT base_turns FROM turn_rules WHERE singleton FOR UPDATE").Scan(&previous); err != nil {
		return err
	}
	if previous != base {
		// Touch only standard hull + upgrade capacities. Administrative overrides
		// (including the bootstrap administrator) keep their custom values.
		// Derive bonuses from the same catalog that prices hull switches.
		for _, def := range shipCatalog {
			if _, err := tx.Exec(ctx, `
				UPDATE players SET turns_max=turns_max+$1::integer
				WHERE ship_type=$2 AND turns_max=$3::integer + $4::integer*ship_turn_upgrades
			`, base-previous, def.Type, previous+def.TurnsMax, turnsPerUpgrade); err != nil {
				return err
			}
		}
		if base < previous {
			var tooMany bool
			if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM players WHERE turns > turns_max)").Scan(&tooMany); err != nil {
				return err
			}
			if tooMany {
				return fmt.Errorf("BASE_TURNS decrease would discard banked turns, restore the previous base of %d", previous)
			}
		}
		if _, err := tx.Exec(ctx, "UPDATE turn_rules SET base_turns=$1, revision=revision+1, changed_at=now() WHERE singleton", base); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	activeTurnBase.Store(int32(base))
	return nil
}

func MineRepairCost(shipType string, triggered int) int64 {
	damage := mineDamageCredits(triggered)
	if shipType == "INTERCEPTOR" {
		return damage / 2
	}
	return damage
}

func ShipProfile(shipType string) string {
	switch shipType {
	case "SCOUT":
		return "Recon, scans nearby discovered ports"
	case "TRADER":
		return "Hauling, twice the starter cargo capacity"
	case "FREIGHTER":
		return "Bulk hauling, three times the starter cargo capacity"
	case "INTERCEPTOR":
		return "Patrol, 50% lower mine repair costs and 40 extra turn capacity"
	}
	return ""
}
