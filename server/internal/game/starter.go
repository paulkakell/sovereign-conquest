package game

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// Registration, recovery and a season reset use the same starter hull and
// capacities. Existing pilots are never moved by a routine restart.
func starter(ctx context.Context, tx pgx.Tx) (Player, error) {
	ship, ok := findShipDef("SCOUT")
	if !ok {
		return Player{}, errors.New("missing starter ship")
	}
	p := Player{Credits: 1000, Level: 1, ShipType: ship.Type, CargoMax: ship.CargoMax, Turns: BaseTurns(), TurnsMax: BaseTurns()}
	if err := tx.QueryRow(ctx, `
		SELECT s.id FROM sectors s JOIN ports port ON port.sector_id=s.id
		WHERE s.is_protectorate AND s.protectorate_fighters>0
		AND EXISTS(SELECT FROM warps w WHERE w.from_sector=s.id AND w.to_sector<>s.id)
		ORDER BY s.id LIMIT 1`).Scan(&p.SectorID); err != nil {
		return Player{}, fmt.Errorf("protected starter sector with port and exit required: %w", err)
	}
	return p, nil
}

// CreateStarterPlayer must run inside the transaction creating the user.
func CreateStarterPlayer(ctx context.Context, tx pgx.Tx, playerID, userID string, admin bool) error {
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(77252006)"); err != nil {
		return err
	}
	p, err := starter(ctx, tx)
	if err != nil {
		return err
	}
	if admin {
		p.Credits = 100000
		p.Turns = 9999
		p.TurnsMax = 9999
	}
	if err := tx.QueryRow(ctx, "SELECT id FROM seasons WHERE active").Scan(&p.SeasonID); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO players(id,user_id,credits,ship_type,turns,turns_max,sector_id,cargo_max,season_id)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9)`, playerID, userID, p.Credits, p.ShipType, p.Turns, p.TurnsMax, p.SectorID, p.CargoMax, p.SeasonID)
	if err != nil {
		return err
	}
	return MarkDiscovered(ctx, tx, playerID, p.SectorID)
}
