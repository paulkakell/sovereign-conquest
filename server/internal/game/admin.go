package game

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type SoftWipeRequest struct {
	SeasonName     string
	ResetCorps     bool
	ActorUserID    string
	SessionVersion int64
}

type SoftWipeResult struct {
	NewSeasonID   int       `json:"new_season_id"`
	NewSeasonName string    `json:"new_season_name"`
	PlayersReset  int64     `json:"players_reset"`
	CorpsReset    bool      `json:"corps_reset"`
	At            time.Time `json:"at"`
}

var ErrResetForbidden = errors.New("an active administrator is required for a season reset")

// SoftWipe starts a noncompetitive season. Accounting history, prior command
// receipts and administrative evidence must survive the change of season.
func SoftWipe(ctx context.Context, pool *pgxpool.Pool, req SoftWipeRequest) (SoftWipeResult, error) {
	var result SoftWipeResult
	tx, err := pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// Same ordering as bootstrap: serialize administrator changes, then
	// exclude commands and new players for the duration of the reset.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(7107001); SELECT pg_advisory_xact_lock(77252006)"); err != nil {
		return result, err
	}
	var allowed bool
	err = tx.QueryRow(ctx, `
		SELECT is_admin AND NOT must_change_password AND session_version=$2
		    AND (account_status='active' OR (account_status='suspended' AND suspended_until<=now()))
		FROM users WHERE id=$1 FOR UPDATE`, req.ActorUserID, req.SessionVersion).Scan(&allowed)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !allowed) {
		return result, ErrResetForbidden
	}
	if err != nil {
		return result, err
	}
	start, err := starter(ctx, tx)
	if err != nil {
		return result, err
	}
	var previous int
	if err := tx.QueryRow(ctx, "UPDATE seasons SET active=false, ended_at=now() WHERE active RETURNING id").Scan(&previous); err != nil {
		return result, err
	}
	seasonName := strings.TrimSpace(req.SeasonName)
	if seasonName == "" {
		seasonName = fmt.Sprintf("Season %d", previous+1)
	}
	var newID int
	var at time.Time
	if err := tx.QueryRow(ctx, "INSERT INTO seasons(name, active) VALUES ($1,true) RETURNING id,started_at", seasonName).Scan(&newID, &at); err != nil {
		return result, err
	}
	cmdTag, err := tx.Exec(ctx, `
		UPDATE players SET credits=$1,xp=0,level=1,ship_type=$2,ship_cargo_upgrades=0,ship_turn_upgrades=0,
			turns=$3,turns_max=$3,sector_id=$4,cargo_max=$5,cargo_ore=0,cargo_organics=0,cargo_equipment=0,
			last_turn_regen=now(),season_id=$6`, start.Credits, start.ShipType, start.Turns, start.SectorID, start.CargoMax, newID)
	if err != nil {
		return result, err
	}
	if _, err := tx.Exec(ctx, `
		DELETE FROM player_discoveries;
		INSERT INTO player_discoveries(player_id,sector_id) SELECT id, sector_id FROM players;
		DELETE FROM player_sector_intel;
		DELETE FROM logs;
		DELETE FROM events;
		DELETE FROM mines;
		UPDATE planets SET owner_player_id=NULL,owner_corp_id=NULL,founder_player_id=NULL,
			storage_ore=0,storage_organics=0,storage_equipment=0,citadel_level=0,last_produced=now();
		UPDATE ports SET
			ore_qty=CASE ore_mode WHEN 'SELL' THEN ore_base_qty ELSE greatest(1,ore_base_qty/4) END,
			organics_qty=CASE organics_mode WHEN 'SELL' THEN organics_base_qty ELSE greatest(1,organics_base_qty/4) END,
			equipment_qty=CASE equipment_mode WHEN 'SELL' THEN equipment_base_qty ELSE greatest(1,equipment_base_qty/4) END;
		DELETE FROM corp_requests;
		DELETE FROM corp_messages;
		UPDATE users SET account_revision=account_revision+1;
	`); err != nil {
		return result, err
	}
	if req.ResetCorps {
		_, err = tx.Exec(ctx, "DELETE FROM corporations")
	} else {
		_, err = tx.Exec(ctx, "UPDATE corporations SET credits=0")
	}
	if err != nil {
		return result, err
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO admin_audit_log(actor_user_id,action,details)
		VALUES($1,'season_reset',jsonb_build_object('from_season',$2::int,'to_season',$3::int,
			'reset_corps',$4::boolean,'players_reset',$5::bigint,'spawn_sector',$6::int,
			'base_turns',$7::int,'season_name',$8::text))`,
		req.ActorUserID, previous, newID, req.ResetCorps, cmdTag.RowsAffected(), start.SectorID, start.Turns, seasonName); err != nil {
		return result, err
	}
	if err := tx.Commit(ctx); err != nil {
		return result, err
	}
	return SoftWipeResult{
		NewSeasonID: newID, NewSeasonName: seasonName, PlayersReset: cmdTag.RowsAffected(),
		CorpsReset: req.ResetCorps, At: at.UTC(),
	}, nil
}
