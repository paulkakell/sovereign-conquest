package game

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"strings"
	"time"
)

// A quote is a change detector, never authority to execute a command. Every
// command still passes all server-side permission and resource checks.
type CommandPreview struct {
	OK      bool   `json:"ok"`
	Quote   string `json:"quote,omitempty"`
	Message string `json:"message"`
	Error   string `json:"error,omitempty"`
	Turns   int    `json:"turns"`
	Credits int64  `json:"credits"`
	Risk    string `json:"risk"`
}

func PreviewCommand(ctx context.Context, pool *pgxpool.Pool, playerID string, cmd CommandRequest, regenSeconds int) (CommandPreview, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return CommandPreview{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(77252006)"); err != nil {
		return CommandPreview{}, err
	}
	p, err := LoadPlayerForUpdate(ctx, tx, playerID)
	if err != nil {
		return CommandPreview{}, err
	}
	RegenTurns(&p, regenSeconds, time.Now().UTC())
	return quoteFor(ctx, tx, p, cmd)
}

func checkCommandQuote(ctx context.Context, tx pgx.Tx, p Player, cmd CommandRequest) (bool, error) {
	result, err := quoteFor(ctx, tx, p, cmd)
	return result.OK && result.Quote == cmd.Quote, err
}

func deniedPreview(reason string) (CommandPreview, error) {
	return CommandPreview{Error: "PREVIEW_REJECTED", Message: reason}, nil
}

func quoteFor(ctx context.Context, tx pgx.Tx, p Player, c CommandRequest) (CommandPreview, error) {
	c.Type = strings.ToUpper(strings.TrimSpace(c.Type))
	c.Action = strings.ToUpper(strings.TrimSpace(c.Action))
	c.Commodity = strings.ToUpper(strings.TrimSpace(c.Commodity))
	c.Name = strings.TrimSpace(c.Name)
	c.Text = strings.TrimSpace(c.Text)
	// A caller can allocate a new receipt ID between preview and confirmation.
	c.RequestID, c.Quote = "", ""
	if c.SeasonID != 0 && c.SeasonID != p.SeasonID {
		return deniedPreview("Season changed. Refresh your game.")
	}
	c.SeasonID = p.SeasonID
	if p.MustChangePass {
		return deniedPreview("Password change required.")
	}
	if len(c.Name) > 128 || len(c.Text) > 1024 || len(c.Action) > 40 || len(c.Commodity) > 32 || c.Quantity < 0 || c.To < 0 || c.To > 2147483647 {
		return deniedPreview("Invalid command details.")
	}
	q := CommandPreview{OK: true, Turns: effectiveCommandCost(p, c)}
	if q.Turns > p.Turns {
		return deniedPreview("Not enough turns.")
	}
	if c.Type == "CORP" || c.Type == "PLANET" {
		if err := lockPlayerCorp(ctx, tx, &p); err != nil {
			return CommandPreview{}, err
		}
	}
	start := p
	var targetID int64
	switch c.Type {
	case "MOVE":
		var allowed, known, protected bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM sectors s WHERE s.id=$2 AND ($4 OR EXISTS(SELECT 1 FROM warps WHERE from_sector=$1 AND to_sector=$2))),
  EXISTS(SELECT 1 FROM player_discoveries WHERE player_id=$3 AND sector_id=$2),
  EXISTS(SELECT 1 FROM sectors WHERE id=$2 AND is_protectorate)`, p.SectorID, c.To, p.ID, p.IsAdmin).Scan(&allowed, &known, &protected)
		if err != nil {
			return CommandPreview{}, err
		}
		if !allowed {
			return deniedPreview("No available warp to that sector.")
		}
		q.Message = fmt.Sprintf("Move from sector %d to sector %d.", p.SectorID, c.To)
		q.Risk = "Unexplored. Entry hazards may cost credits."
		if known {
			q.Risk = "Unprotected space. Hazards may have changed since the last scan."
			var risk string
			err = tx.QueryRow(ctx, "SELECT risk FROM player_sector_intel WHERE player_id=$1 AND sector_id=$2 AND season_id=$3", p.ID, c.To, p.SeasonID).Scan(&risk)
			if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return CommandPreview{}, err
			}
			if risk != "" {
				q.Risk += " Last scan: " + risk
			}
			if protected {
				q.Risk = "Galactic Protectorate space."
			}
		}
	case "TRADE":
		// Hold the generation lock as a reader until execution. The port row
		// stays locked as well, so an intervening tick cannot change the quote.
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared($1)", eventLeaderLockKey); err != nil {
			return CommandPreview{}, err
		}
		msg, ok, err := evaluateTrade(ctx, tx, &p, c, false)
		if err != nil {
			return CommandPreview{}, err
		}
		if !ok {
			return deniedPreview(msg)
		}
		q.Message = msg
	case "SHIPYARD":
		result, err := executeShipyardCommand(ctx, tx, &p, c)
		if err != nil {
			return CommandPreview{}, err
		}
		if !result.OK {
			return deniedPreview(result.Message)
		}
		q.Message = result.Message
		if c.Action == "BUY" || c.Action == "SELL" {
			q.Risk = "Changing hulls replaces current upgrades."
		}
	case "PLANET":
		planet, exists, err := loadPlanet(ctx, tx, p.SectorID, true)
		if err != nil {
			return CommandPreview{}, err
		}
		targetID = planet.ID
		if c.Action == "COLONIZE" {
			if exists && (planet.OwnerCorpID.Valid || planet.OwnerPlayerID.Valid) {
				return deniedPreview("This planet is already owned.")
			}
			p.Credits -= planetColonizeCostCredits
			q.Message = fmt.Sprintf("Colonize a personal planet in sector %d.", p.SectorID)
		} else {
			if !exists || !canAccessPlanet(p, planet) {
				return deniedPreview("No accessible planet here.")
			}
			if planet.OwnerCorpID.Valid && !managesCorpAssets(p) && (c.Action == "LOAD" || c.Action == "UPGRADE_CITADEL") {
				return deniedPreview("Only officers and the leader can spend corporate assets.")
			}
			switch c.Action {
			case "TRANSFER":
				if p.CorpID == "" || !planet.OwnerPlayerID.Valid || planet.OwnerPlayerID.String != p.ID || !strings.EqualFold(c.Name, p.CorpName) || c.Text != "CONFIRM" || c.To != p.SectorID {
					return deniedPreview("Confirm your own planet, current sector and corporation name.")
				}
				q.Message = fmt.Sprintf("Transfer %s in sector %d to %s, including %d ore, %d organics and %d equipment.", planet.Name, p.SectorID, p.CorpName, planet.StorageOre, planet.StorageOrganics, planet.StorageEquipment)
				q.Risk = "Your corporation will own this planet and its stored resources."
			case "UPGRADE_CITADEL":
				if planet.CitadelLevel >= citadelMaxLevel {
					return deniedPreview("Citadel is already at maximum level.")
				}
				p.Credits -= citadelUpgradeCost(planet.CitadelLevel + 1)
				q.Message = fmt.Sprintf("Upgrade %s to citadel level %d.", planet.Name, planet.CitadelLevel+1)
			case "LOAD", "UNLOAD":
				if c.Quantity < 1 || c.Quantity > 1000000 || (c.Commodity != "ORE" && c.Commodity != "ORGANICS" && c.Commodity != "EQUIPMENT") {
					return deniedPreview("Choose a commodity and positive quantity.")
				}
				q.Message = fmt.Sprintf("%s %d %s at %s.", c.Action, c.Quantity, c.Commodity, planet.Name)
			default:
				return deniedPreview("Select a planet action.")
			}
		}
	case "MINE":
		switch c.Action {
		case "DEPLOY":
			protected, err := IsProtectorateSector(ctx, tx, p.SectorID)
			if err != nil {
				return CommandPreview{}, err
			}
			if protected || c.Quantity < 1 || c.Quantity > mineMaxDeployPerCmd || c.Quantity > p.CargoEquipment {
				return deniedPreview("Deployment requires enough equipment outside protected space.")
			}
			q.Message = fmt.Sprintf("Deploy %d mines using %d equipment.", c.Quantity, c.Quantity)
		case "SWEEP":
			q.Message = "Sweep hostile mines in this sector."
		default:
			return deniedPreview("Choose DEPLOY or SWEEP.")
		}
	case "CORP":
		switch c.Action {
		case "INVITE", "ACCEPT", "REJECT", "REVOKE", "POLICY", "KICK", "ROLE":
			if p.CorpRole != "LEADER" || p.CorpID == "" {
				return deniedPreview("Only the corporation leader can manage membership and roles.")
			}
		}
		switch c.Action {
		case "DEPOSIT", "WITHDRAW":
			if c.Quantity < 1 || p.CorpID == "" {
				return deniedPreview("Choose a positive amount and join a corporation first.")
			}
			delta := int64(c.Quantity)
			if c.Action == "DEPOSIT" {
				p.Credits -= delta
			} else {
				if (p.CorpRole != "LEADER" && p.CorpRole != "OFFICER") || delta > p.CorpCredits {
					return deniedPreview("Withdrawal exceeds available funds or permissions.")
				}
				if p.Credits > 1<<63-1-delta {
					return deniedPreview("Balance limit exceeded.")
				}
				p.Credits += delta
			}
			q.Message = fmt.Sprintf("%s %d credits at %s.", c.Action, c.Quantity, p.CorpName)
		case "CREATE", "JOIN", "CANCEL", "APPLY", "INVITE", "ACCEPT", "REJECT", "REVOKE", "POLICY", "KICK", "ROLE", "LEAVE":
			q.Message = strings.TrimSpace(fmt.Sprintf("CORP %s %s %s", c.Action, c.Name, c.Text))
			if c.Action == "POLICY" {
				q.Risk = "Changing recruitment policy clears outstanding requests."
			}
			if c.Action == "LEAVE" || c.Action == "KICK" || c.Action == "ROLE" {
				q.Risk = "This changes membership or access to shared assets."
			}
		default:
			return deniedPreview("Choose a corporation action.")
		}
	default:
		return deniedPreview("No preview available for this command.")
	}
	if p.Credits < 0 {
		return deniedPreview("Insufficient credits for this action.")
	}
	q.Credits = p.Credits - start.Credits
	// Include the affected object and player context even if two quotes
	// happen to display the same total. Never include undiscovered hazards.
	fields := []any{start.ID, start.CorpID, start.CorpRole, start.SectorID, start.ShipType, start.ShipCargoUpgrades, start.ShipTurnUpgrades, targetID, c, q}
	b, err := json.Marshal(fields)
	if err != nil {
		return CommandPreview{}, err
	}
	sum := sha256.Sum256(b)
	q.Quote = hex.EncodeToString(sum[:])
	return q, nil
}
