package game

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

func executeMarketCommand(ctx context.Context, tx pgx.Tx, p Player, cmd CommandRequest) (string, error) {
	intel, err := LoadPortIntel(ctx, tx, p.ID)
	if err != nil {
		return "", err
	}
	count := 0
	for _, r := range intel {
		if r.OreMode != "" || r.OrganicsMode != "" || r.EquipmentMode != "" {
			count++
		}
	}
	if count == 0 {
		return "No market intel yet. Use SCAN in sectors with ports to record prices.", nil
	}
	now := time.Now().UTC()
	lines := []string{fmt.Sprintf("Market intel: %d scanned ports.", count), "Uses personal and authorized corporation scans of discovered ports. Actual prices and stock can change."}
	for _, commodity := range []string{"ORE", "ORGANICS", "EQUIPMENT"} {
		if cmd.Commodity != "" && cmd.Commodity != commodity {
			continue
		}
		type quote struct {
			report     PortIntel
			price, qty int
		}
		var buy, sell quote
		for _, r := range intel {
			mode, price, qty, capacity, ok := extractCommodity(r, commodity)
			if !ok || price < 1 {
				continue
			}
			if mode == "SELL" && qty > 0 && (buy.price == 0 || price < buy.price) {
				buy = quote{r, price, qty}
			}
			if mode == "BUY" && qty < capacity && price > sell.price {
				sell = quote{r, price, capacity - qty}
			}
		}
		if buy.price == 0 || sell.price == 0 {
			lines = append(lines, fmt.Sprintf("%s: scan a stocked seller and a buyer with room to trade.", commodity))
			continue
		}
		lines = append(lines, fmt.Sprintf("%s: BUY @ Sector %d (%s) %d cr (stock %d, %s) | SELL @ Sector %d (%s) %d cr (demand %d, %s) | spread %d/unit",
			commodity, buy.report.SectorID, buy.report.SectorName, buy.price, buy.qty, buy.report.provenance(now),
			sell.report.SectorID, sell.report.SectorName, sell.price, sell.qty, sell.report.provenance(now), sell.price-buy.price))
	}
	if len(lines) == 2 {
		return "Choose ORE, ORGANICS, or EQUIPMENT.", nil
	}
	return strings.Join(lines, "\n"), nil
}
