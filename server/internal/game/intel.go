package game

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type PortIntel struct {
	SectorID   int
	SectorName string
	ScannedAt  time.Time
	Source     string
	Scope      string
	SeasonID   int
	Risk       string

	OreMode    string
	OreQty     int
	OreBaseQty int
	OrePrice   int

	OrganicsMode    string
	OrganicsQty     int
	OrganicsBaseQty int
	OrganicsPrice   int

	EquipmentMode    string
	EquipmentQty     int
	EquipmentBaseQty int
	EquipmentPrice   int
}

func CaptureScanIntel(ctx context.Context, tx pgx.Tx, playerID string, sectorID int) error {
	var seasonID int
	var ship string
	if err := tx.QueryRow(ctx, "SELECT season_id, ship_type FROM players WHERE id=$1 AND sector_id=$2", playerID, sectorID).Scan(&seasonID, &ship); err != nil {
		return err
	}
	targets := []int{sectorID}
	// A scout refreshes up to eight charted exits. Never discover a remote
	// sector or reveal an unvisited port as a side effect of a scan.
	if ship == "SCOUT" {
		rows, err := tx.Query(ctx, `
			SELECT w.to_sector FROM warps w
			JOIN player_discoveries d ON d.sector_id=w.to_sector AND d.player_id=$1
			WHERE w.from_sector=$2 AND w.to_sector<>$2 ORDER BY w.to_sector LIMIT 8
		`, playerID, sectorID)
		if err != nil {
			return err
		}
		neighbors, err := pgx.CollectRows(rows, pgx.RowTo[int])
		if err != nil {
			return err
		}
		targets = append(targets, neighbors...)
	}
	for _, id := range targets {
		if err := captureObservation(ctx, tx, playerID, id, seasonID); err != nil {
			return err
		}
	}
	return nil
}

func captureObservation(ctx context.Context, tx pgx.Tx, playerID string, sectorID, seasonID int) error {
	var port portForUpdate
	err := tx.QueryRow(ctx, `
		SELECT
			ore_mode, ore_qty, ore_base_qty, ore_base_price,
			organics_mode, organics_qty, organics_base_qty, organics_base_price,
			equipment_mode, equipment_qty, equipment_base_qty, equipment_base_price
		FROM ports
		WHERE sector_id = $1
	`, sectorID).Scan(
		&port.OreMode, &port.OreQty, &port.OreBaseQty, &port.OreBasePrice,
		&port.OrganicsMode, &port.OrganicsQty, &port.OrganicsBaseQty, &port.OrganicsBasePrice,
		&port.EquipmentMode, &port.EquipmentQty, &port.EquipmentBaseQty, &port.EquipmentBasePrice,
	)
	// Empty sectors still carry valuable hazard observations.
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	var mined bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM mines WHERE sector_id=$1 AND qty>0)", sectorID).Scan(&mined); err != nil {
		return err
	}
	var risks []string
	if mined {
		risks = append(risks, "mines")
	}

	// Apply any active event price modifiers in this sector.
	oePct := 100
	orgPct := 100
	eqPct := 100
	if ev, ok, err := LoadActiveEvent(ctx, tx, sectorID); err != nil {
		return err
	} else if ok {
		if ev.Kind == "INVASION" {
			risks = append(risks, "invasion")
		}
		oePct = pricePercentForCommodity(ev, "ORE")
		orgPct = pricePercentForCommodity(ev, "ORGANICS")
		eqPct = pricePercentForCommodity(ev, "EQUIPMENT")
	}

	oePrice := PricePerUnitWithPercent(port.OreBasePrice, port.OreBaseQty, port.OreQty, oePct)
	orgPrice := PricePerUnitWithPercent(port.OrganicsBasePrice, port.OrganicsBaseQty, port.OrganicsQty, orgPct)
	eqPrice := PricePerUnitWithPercent(port.EquipmentBasePrice, port.EquipmentBaseQty, port.EquipmentQty, eqPct)

	_, err = tx.Exec(ctx, `
		INSERT INTO player_sector_intel (
			player_id, sector_id, season_id, risk, scanned_at,
			ore_mode, ore_qty, ore_base_qty, ore_price,
			organics_mode, organics_qty, organics_base_qty, organics_price,
			equipment_mode, equipment_qty, equipment_base_qty, equipment_price
		) VALUES (
			$1,$2,$3,$16,clock_timestamp(),
			$4,$5,$6,$7,
			$8,$9,$10,$11,
			$12,$13,$14,$15
		)
		ON CONFLICT (player_id, sector_id) DO UPDATE SET
			season_id=EXCLUDED.season_id, risk=EXCLUDED.risk, scanned_at = EXCLUDED.scanned_at,
			ore_mode = EXCLUDED.ore_mode,
			ore_qty = EXCLUDED.ore_qty,
			ore_base_qty = EXCLUDED.ore_base_qty,
			ore_price = EXCLUDED.ore_price,
			organics_mode = EXCLUDED.organics_mode,
			organics_qty = EXCLUDED.organics_qty,
			organics_base_qty = EXCLUDED.organics_base_qty,
			organics_price = EXCLUDED.organics_price,
			equipment_mode = EXCLUDED.equipment_mode,
			equipment_qty = EXCLUDED.equipment_qty,
			equipment_base_qty = EXCLUDED.equipment_base_qty,
			equipment_price = EXCLUDED.equipment_price
	`,
		playerID, sectorID, seasonID,
		port.OreMode, port.OreQty, port.OreBaseQty, oePrice,
		port.OrganicsMode, port.OrganicsQty, port.OrganicsBaseQty, orgPrice,
		port.EquipmentMode, port.EquipmentQty, port.EquipmentBaseQty, eqPrice, strings.Join(risks, " + "),
	)
	return err
}

func LoadPortIntel(ctx context.Context, q interface {
	Query(context.Context, string, ...any) (pgx.Rows, error)
}, playerID string) ([]PortIntel, error) {
	rows, err := q.Query(ctx, `
		WITH observations AS (
			SELECT i.*, 'PRIVATE' AS scope FROM player_sector_intel i WHERE i.player_id=$1
			UNION ALL
			SELECT i.*, 'CORP' AS scope FROM intel_shares h
			JOIN corp_members viewer ON viewer.corp_id=h.corp_id AND viewer.player_id=$1
			JOIN players source ON source.id=h.player_id
			CROSS JOIN LATERAL jsonb_populate_record(NULL::player_sector_intel,h.snapshot) i
			WHERE source.season_id=i.season_id AND i.player_id=h.player_id AND i.sector_id=h.sector_id
		), visible AS (
			SELECT DISTINCT ON (o.sector_id) o.* FROM observations o
			JOIN players viewer ON viewer.id=$1 AND viewer.season_id=o.season_id
			JOIN player_discoveries d ON d.player_id=$1 AND d.sector_id=o.sector_id
			ORDER BY o.sector_id, o.scanned_at DESC, o.scope, o.player_id
		)
		SELECT
			psi.sector_id,
			s.name,
			psi.scanned_at, u.username, psi.scope, psi.season_id, psi.risk,
			psi.ore_mode, psi.ore_qty, psi.ore_base_qty, psi.ore_price,
			psi.organics_mode, psi.organics_qty, psi.organics_base_qty, psi.organics_price,
			psi.equipment_mode, psi.equipment_qty, psi.equipment_base_qty, psi.equipment_price
		FROM visible psi
		JOIN sectors s ON s.id = psi.sector_id
		JOIN players source ON source.id=psi.player_id
		JOIN users u ON u.id=source.user_id
		ORDER BY psi.scanned_at DESC, psi.sector_id
	`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]PortIntel, 0, 32)
	for rows.Next() {
		var pi PortIntel
		if err := rows.Scan(
			&pi.SectorID,
			&pi.SectorName,
			&pi.ScannedAt, &pi.Source, &pi.Scope, &pi.SeasonID, &pi.Risk,
			&pi.OreMode, &pi.OreQty, &pi.OreBaseQty, &pi.OrePrice,
			&pi.OrganicsMode, &pi.OrganicsQty, &pi.OrganicsBaseQty, &pi.OrganicsPrice,
			&pi.EquipmentMode, &pi.EquipmentQty, &pi.EquipmentBaseQty, &pi.EquipmentPrice,
		); err != nil {
			return nil, err
		}
		out = append(out, pi)
	}
	return out, rows.Err()
}

func (pi PortIntel) provenance(now time.Time) string {
	age := formatAgeShort(now, pi.ScannedAt)
	if now.Sub(pi.ScannedAt) > time.Hour {
		age += " stale"
	}
	return fmt.Sprintf("%s by %s, season %d, age %s", pi.Scope, pi.Source, pi.SeasonID, age)
}

func executeIntelCommand(ctx context.Context, tx pgx.Tx, p Player, cmd CommandRequest) (phase2Result, error) {
	switch cmd.Action {
	case "", "LIST":
		reports, err := LoadPortIntel(ctx, tx, p.ID)
		if err != nil {
			return phase2Result{}, err
		}
		lines := []string{"Latest authorized scans of discovered sectors. Use SCAN to refresh."}
		now := time.Now().UTC()
		for i, report := range reports {
			if i == 30 {
				lines = append(lines, "Showing the newest 30 sectors.")
				break
			}
			risk := report.Risk
			if risk == "" {
				risk = "no hazard observed"
			}
			market := "no port"
			if report.OreMode != "" {
				market = fmt.Sprintf("ore %s %d, organics %s %d, equipment %s %d", report.OreMode, report.OrePrice, report.OrganicsMode, report.OrganicsPrice, report.EquipmentMode, report.EquipmentPrice)
			}
			lines = append(lines, fmt.Sprintf("Sector %d | %s | %s | %s | %s", report.SectorID, report.ScannedAt.UTC().Format(time.RFC3339), report.provenance(now), risk, market))
		}
		return phase2Result{OK: true, Message: strings.Join(lines, "\n")}, nil
	case "SHARE", "REVOKE":
		if cmd.To < 1 || cmd.To > 1_000_000 {
			return phase2Result{ErrorCode: "INVALID_SECTOR", Message: "Specify the sector of your own scan."}, nil
		}
	default:
		return phase2Result{ErrorCode: "UNKNOWN_SUBCOMMAND", Message: "Use INTEL LIST, INTEL SHARE <sector>, or INTEL REVOKE <sector>."}, nil
	}
	if p.CorpID == "" {
		return phase2Result{ErrorCode: "NOT_IN_CORP", Message: "Join a corporation to share scans."}, nil
	}
	if cmd.Action == "REVOKE" {
		tag, err := tx.Exec(ctx, "DELETE FROM intel_shares WHERE corp_id=$1 AND player_id=$2 AND sector_id=$3", p.CorpID, p.ID, cmd.To)
		if err != nil {
			return phase2Result{}, err
		}
		if tag.RowsAffected() == 0 {
			return phase2Result{ErrorCode: "NOT_SHARED", Message: "You have no shared scan for that sector."}, nil
		}
		return phase2Result{OK: true, Message: "Your shared scan has been withdrawn."}, nil
	}
	tag, err := tx.Exec(ctx, `
		INSERT INTO intel_shares(corp_id,player_id,sector_id,snapshot)
		SELECT $1,i.player_id,i.sector_id,to_jsonb(i)
		FROM player_sector_intel i
		JOIN player_discoveries d USING (player_id,sector_id)
		WHERE i.player_id=$2 AND i.sector_id=$3 AND i.season_id=$4
		ON CONFLICT (player_id,sector_id) DO UPDATE
		SET snapshot=EXCLUDED.snapshot,shared_at=now()
		WHERE intel_shares.corp_id=EXCLUDED.corp_id
	`, p.CorpID, p.ID, cmd.To, p.SeasonID)
	if err != nil {
		return phase2Result{}, err
	}
	if tag.RowsAffected() == 0 {
		return phase2Result{ErrorCode: "NO_SCAN", Message: "You can share only a sector you personally scanned this season."}, nil
	}
	return phase2Result{OK: true, Message: "Scan shared with your corporation at its original observation time."}, nil
}
