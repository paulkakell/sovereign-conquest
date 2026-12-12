package game

import (
	"context"
	"errors"
	"fmt"
	"math/rand"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ActiveEvent struct {
	Kind         string
	SectorID     int
	Commodity    string
	PricePercent int
	Severity     int
	Title        string
	Description  string
	EndsAt       time.Time
}

func (e ActiveEvent) ToView() EventView {
	return EventView{
		Kind:         e.Kind,
		SectorID:     e.SectorID,
		Commodity:    e.Commodity,
		PricePercent: e.PricePercent,
		Severity:     e.Severity,
		Title:        e.Title,
		Description:  e.Description,
		EndsAt:       e.EndsAt,
	}
}

func LoadActiveEvent(ctx context.Context, q interface {
	QueryRow(context.Context, string, ...any) pgx.Row
}, sectorID int) (ActiveEvent, bool, error) {
	var e ActiveEvent
	err := q.QueryRow(ctx, `
		SELECT kind, sector_id, commodity, price_percent, severity, title, description, ends_at
		FROM events
		WHERE active=true AND ends_at > now() AND sector_id=$1
		LIMIT 1
	`, sectorID).Scan(&e.Kind, &e.SectorID, &e.Commodity, &e.PricePercent, &e.Severity, &e.Title, &e.Description, &e.EndsAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ActiveEvent{}, false, nil
	}
	if err != nil {
		return ActiveEvent{}, false, err
	}
	return e, true, nil
}

func pricePercentForCommodity(e ActiveEvent, commodity string) int {
	if e.Kind != "ANOMALY" && e.Kind != "LIMITED" {
		return 100
	}
	p := e.PricePercent
	if p < 10 || p > 300 {
		return 100
	}
	c := strings.ToUpper(strings.TrimSpace(e.Commodity))
	if c == "" {
		c = "ALL"
	}
	if c == "ALL" || c == strings.ToUpper(commodity) {
		return p
	}
	return 100
}

func applySectorEventOnEntry(ctx context.Context, tx pgx.Tx, p *Player) (respMsg string, logKind string, logMsg string, err error) {
	e, ok, err := LoadActiveEvent(ctx, tx, p.SectorID)
	if err != nil || !ok {
		return "", "", "", err
	}

	remaining := time.Until(e.EndsAt)
	if remaining < 0 {
		remaining = 0
	}

	switch e.Kind {
	case "INVASION":
		protected, err := IsProtectorateSector(ctx, tx, p.SectorID)
		if err != nil || protected {
			return "", "", "", err
		}
		// Credits penalty on entry (capped at available credits).
		penalty := int64(e.Severity) * 200
		if penalty < 0 {
			penalty = 0
		}
		if penalty > p.Credits {
			penalty = p.Credits
		}
		p.Credits -= penalty
		respMsg = fmt.Sprintf("Invasion alert: %s. Raiders seize %d credits.", e.Title, penalty)
		logKind = "COMBAT"
		logMsg = respMsg
		return respMsg, logKind, logMsg, nil
	case "ANOMALY", "LIMITED":
		respMsg = fmt.Sprintf("Event active: %s (ends in %s).", e.Title, formatDurationShort(remaining))
		logKind = "SYSTEM"
		logMsg = respMsg
		return respMsg, logKind, logMsg, nil
	default:
		respMsg = fmt.Sprintf("Event active: %s (ends in %s).", e.Title, formatDurationShort(remaining))
		logKind = "SYSTEM"
		logMsg = respMsg
		return respMsg, logKind, logMsg, nil
	}
}

// Keep the older entry point on the same durable schedule.
func StartEventTicker(ctx context.Context, pool *pgxpool.Pool, tickSeconds int) {
	StartEventTickerLeader(ctx, pool, tickSeconds)
}

func createRandomEvent(ctx context.Context, tx pgx.Tx, rng *rand.Rand) error {
	roll := rng.Intn(100)
	kind := "ANOMALY"
	if roll < 60 {
		kind = "ANOMALY"
	} else if roll < 85 {
		kind = "INVASION"
	} else {
		kind = "LIMITED"
	}

	var sectorID int
	var err error
	if kind == "INVASION" {
		err = tx.QueryRow(ctx, `SELECT id FROM sectors WHERE NOT is_protectorate ORDER BY hashtextextended(id::text,$1),id LIMIT 1`, rng.Int63()).Scan(&sectorID)
	} else {
		err = tx.QueryRow(ctx, `SELECT sector_id FROM ports ORDER BY hashtextextended(sector_id::text,$1),sector_id LIMIT 1`, rng.Int63()).Scan(&sectorID)
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	commodity := "ALL"
	pricePercent := 100
	severity := 1
	title := ""
	desc := ""

	switch kind {
	case "ANOMALY":
		commodities := []string{"ORE", "ORGANICS", "EQUIPMENT"}
		commodity = commodities[rng.Intn(len(commodities))]
		if rng.Intn(2) == 0 {
			pricePercent = 80 + rng.Intn(11) // 80..90
			title = fmt.Sprintf("%s Glut", commodity)
			desc = fmt.Sprintf("A sudden surplus has depressed %s prices in this sector.", strings.ToLower(commodity))
		} else {
			pricePercent = 115 + rng.Intn(26) // 115..140
			title = fmt.Sprintf("%s Spike", commodity)
			desc = fmt.Sprintf("Demand is surging; %s prices are elevated in this sector.", strings.ToLower(commodity))
		}
		severity = 1 + rng.Intn(2)
	case "LIMITED":
		commodity = "ALL"
		pricePercent = 85 + rng.Intn(31) // 85..115
		severity = 1
		title = "Transient Market"
		desc = "A short-lived market distortion is affecting local prices."
	case "INVASION":
		commodity = "ALL"
		pricePercent = 100
		severity = 1 + rng.Intn(3) // 1..3
		title = "Raider Invasion"
		desc = "Hostile raiders are harassing traffic in this sector. Entry may cost credits."
	}

	durMin := 20 + rng.Intn(41) // 20..60
	if kind == "LIMITED" {
		durMin = 10 + rng.Intn(21) // 10..30
	} else if kind == "INVASION" {
		durMin = 15 + rng.Intn(46) // 15..60
	}

	// Another active event in the selected sector is an expected no-op.
	// Other errors must roll back both expiration and the schedule advance.
	_, err = tx.Exec(ctx, `
		INSERT INTO events(kind, sector_id, commodity, price_percent, severity, title, description, started_at, ends_at, active)
		VALUES ($1,$2,$3,$4,$5,$6,$7,now(),now()+make_interval(mins => $8),true)
		ON CONFLICT (sector_id) WHERE active=true DO NOTHING
	`, kind, sectorID, commodity, pricePercent, severity, title, desc, durMin)
	return err
}
