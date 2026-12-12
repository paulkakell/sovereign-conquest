package game

import (
	"context"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type RouteSuggestion struct {
	Commodity      string
	BuySectorID    int
	BuySectorName  string
	SellSectorID   int
	SellSectorName string

	BuyPrice  int
	SellPrice int

	BuyScannedAt  time.Time
	SellScannedAt time.Time

	StepsToBuy                  int
	StepsBuyToSell              int
	TotalMoves                  int
	TotalTurns                  int
	TradeQty                    int
	ProfitPerUnit               int
	ProfitPerTrip               int64
	score                       float64
	Path                        []int
	Reserve                     int64
	Unknown                     int
	Risk, BuySource, SellSource string
}

func executeRouteCommand(ctx context.Context, tx pgx.Tx, p Player, cmd CommandRequest) (string, error) {
	filter := strings.ToUpper(strings.TrimSpace(cmd.Commodity))
	if filter != "" && filter != "ORE" && filter != "ORGANICS" && filter != "EQUIPMENT" {
		return "Choose ORE, ORGANICS, or EQUIPMENT.", nil
	}
	intel, err := LoadPortIntel(ctx, tx, p.ID)
	if err != nil {
		return "", err
	}
	if len(intel) == 0 {
		return "No route intel yet. Use SCAN at a port.", nil
	}
	adj, err := loadDiscoveredAdjacency(ctx, tx, p.ID)
	if err != nil {
		return "", err
	}
	now := time.Now().UTC()
	options, err := routeChoices(ctx, now, p, adj, intel, filter)
	if err != nil {
		return "", err
	}
	if len(options) == 0 {
		return "No profitable route fits your charted paths, credits, free cargo space and turns. Scan more ports or check your resources.", nil
	}
	lines := []string{"Routes from authorized snapshots. Check current prices and risks before trading. Unknown sectors along a route have no usable hazard scan."}
	for i, s := range options {
		lines = append(lines, fmt.Sprintf("%d. %s x%d | %d turns | estimated gross profit %d credits", i+1, s.Commodity, s.TradeQty, s.TotalTurns, s.ProfitPerTrip),
			fmt.Sprintf("Buy in sector %d at %d (%s). Sell in sector %d at %d (%s).", s.BuySectorID, s.BuyPrice, s.BuySource, s.SellSectorID, s.SellPrice, s.SellSource),
			fmt.Sprintf("Path %v | observed risks %s | %d unknown | repair and raid reserve %d credits.", s.Path, s.Risk, s.Unknown, s.Reserve))
	}
	return strings.Join(lines, "\n"), nil
}

// BestRouteSuggestion preserves the original unbounded budget helper.
func BestRouteSuggestion(now time.Time, currentSector int, cargoMax int, adjacency map[int][]int, intel []PortIntel, commodityFilter string) (RouteSuggestion, bool) {
	options, _ := routeChoices(context.Background(), now, Player{SectorID: currentSector, CargoMax: cargoMax, Credits: math.MaxInt64, Turns: math.MaxInt}, adjacency, intel, commodityFilter)
	if len(options) == 0 {
		return RouteSuggestion{}, false
	}
	return options[0], true
}

type routeLeg struct {
	previous int
	moves    int
	reserve  int64
	unknown  int
}

// Reuse a queue and predecessor map across supplier searches. All storage
// belongs to this request, never to a shared cache of another pilot's chart.
func chartPaths(ctx context.Context, p Player, start int, adj map[int][]int, reports map[int]PortIntel, avoid bool, paths map[int]routeLeg, queue []int) error {
	clear(paths)
	paths[start] = routeLeg{}
	queue = append(queue[:0], start)
	for head := 0; head < len(queue); head++ {
		if head%512 == 0 && ctx.Err() != nil {
			return ctx.Err()
		}
		at := queue[head]
		before := paths[at]
		if before.moves >= p.Turns-2 {
			continue
		}
		for _, next := range adj[at] {
			if _, exists := paths[next]; exists {
				continue
			}
			scan, known := reports[next]
			leg := before
			leg.moves++
			leg.previous = at
			if !known || scan.Risk == "unverified" {
				leg.unknown++
			} else if scan.Risk != "" {
				if avoid {
					continue
				}
				if strings.Contains(scan.Risk, "mines") {
					leg.reserve += MineRepairCost(p.ShipType, mineTriggerCap)
				}
				if strings.Contains(scan.Risk, "invasion") {
					leg.reserve += 600
				}
			}
			paths[next] = leg
			queue = append(queue, next)
		}
	}
	return nil
}

func pathTo(legs map[int]routeLeg, end int) []int {
	path := make([]int, legs[end].moves+1)
	for i := len(path) - 1; i >= 0; i-- {
		path[i] = end
		end = legs[end].previous
	}
	return path
}

func routeChoices(ctx context.Context, now time.Time, p Player, adj map[int][]int, intel []PortIntel, filter string) ([]RouteSuggestion, error) {
	free := p.CargoMax - totalCargo(&p)
	if free < 1 || p.Credits < 1 || p.Turns < 2 {
		return nil, nil
	}
	reports := make(map[int]PortIntel, len(intel))
	withHazards := false
	for _, r := range intel {
		reports[r.SectorID] = r
		if r.Risk != "" && r.Risk != "unverified" {
			withHazards = true
		}
	}
	commodities := []string{"ORE", "ORGANICS", "EQUIPMENT"}
	if filter != "" {
		commodities = []string{filter}
	}
	type quote struct {
		id, price, qty int
	}
	var options []RouteSuggestion
	size := min(len(adj)+1, 4096)
	approach := make(map[int]routeLeg, size)
	onward := make(map[int]routeLeg, size)
	queue := make([]int, 0, size)
	for _, avoid := range []bool{false, true} {
		if avoid && !withHazards {
			break
		}
		if err := chartPaths(ctx, p, p.SectorID, adj, reports, avoid, approach, queue); err != nil {
			return nil, err
		}
		for _, c := range commodities {
			var buys, sells []quote
			for _, r := range intel {
				mode, price, qty, capacity, ok := extractCommodity(r, c)
				if !ok || price <= 0 {
					continue
				}
				if mode == "SELL" && qty > 0 {
					if _, reached := approach[r.SectorID]; reached && int64(price) <= p.Credits {
						buys = append(buys, quote{r.SectorID, price, qty})
					}
				} else if mode == "BUY" && capacity > qty {
					sells = append(sells, quote{r.SectorID, price, capacity - qty})
				}
			}
			if len(sells) == 0 {
				continue
			}
			// Bound the candidate search on large universes. Pick affordable
			// suppliers and high bids before scoring travel, age and risk.
			sort.SliceStable(buys, func(i, j int) bool { return buys[i].price < buys[j].price })
			sort.SliceStable(sells, func(i, j int) bool { return sells[i].price > sells[j].price })
			for _, b := range buys[:min(len(buys), 64)] {
				if b.price >= sells[0].price {
					break
				}
				first := approach[b.id]
				if err := chartPaths(ctx, p, b.id, adj, reports, avoid, onward, queue); err != nil {
					return nil, err
				}
				for _, s := range sells[:min(len(sells), 128)] {
					margin := s.price - b.price
					if margin <= 0 {
						break
					}
					second, ok := onward[s.id]
					if !ok || s.id == b.id {
						continue
					}
					moves := first.moves + second.moves
					turns := moves + 2
					reserve := first.reserve + second.reserve
					if turns > p.Turns || reserve >= p.Credits {
						continue
					}
					budget := (p.Credits - reserve) / int64(b.price)
					qty := int(min(budget, int64(free), int64(b.qty), int64(s.qty)))
					profit := int64(qty) * int64(margin)
					if profit <= reserve {
						continue
					}
					buy, sell := reports[b.id], reports[s.id]
					oldest := buy.ScannedAt
					if sell.ScannedAt.Before(oldest) {
						oldest = sell.ScannedAt
					}
					score := float64(profit-reserve) * float64(freshnessWeight(now.Sub(oldest))) / float64(turns)
					if len(options) == 3 && score <= options[2].score {
						continue
					}
					if avoid && reserve == 0 && slices.ContainsFunc(options, func(r RouteSuggestion) bool {
						return r.BuySectorID == b.id && r.SellSectorID == s.id && r.Commodity == c && r.Reserve == 0
					}) {
						continue
					}
					path := append(pathTo(approach, b.id), pathTo(onward, s.id)[1:]...)
					var risks []string
					for _, sector := range path[1:] {
						if risk := reports[sector].Risk; risk != "" && risk != "unverified" {
							risks = append(risks, fmt.Sprintf("%d %s", sector, risk))
						}
					}
					if len(risks) == 0 {
						risks = []string{"none recorded"}
					}
					options = append(options, RouteSuggestion{
						Commodity: c, BuySectorID: b.id, BuySectorName: buy.SectorName, SellSectorID: s.id, SellSectorName: sell.SectorName,
						BuyPrice: b.price, SellPrice: s.price, BuyScannedAt: buy.ScannedAt, SellScannedAt: sell.ScannedAt,
						BuySource: buy.provenance(now), SellSource: sell.provenance(now),
						StepsToBuy: first.moves, StepsBuyToSell: second.moves, TotalMoves: moves, TotalTurns: turns,
						TradeQty: qty, ProfitPerUnit: margin, ProfitPerTrip: profit, score: score, Reserve: reserve,
						Unknown: first.unknown + second.unknown, Path: path, Risk: strings.Join(risks, ", "),
					})
					sort.SliceStable(options, func(i, j int) bool { return options[i].score > options[j].score })
					options = options[:min(len(options), 3)]
				}
			}
		}
	}
	return options, nil
}

func freshnessWeight(age time.Duration) int64 {
	if age < 0 {
		age = 0
	}
	if age <= 15*time.Minute {
		return 1000
	}
	if age <= time.Hour {
		return 900
	}
	if age <= 3*time.Hour {
		return 750
	}
	if age <= 12*time.Hour {
		return 600
	}
	return 500
}

func extractCommodity(pi PortIntel, commodity string) (mode string, price int, qty int, baseQty int, ok bool) {
	switch commodity {
	case "ORE":
		return pi.OreMode, pi.OrePrice, pi.OreQty, pi.OreBaseQty, true
	case "ORGANICS":
		return pi.OrganicsMode, pi.OrganicsPrice, pi.OrganicsQty, pi.OrganicsBaseQty, true
	case "EQUIPMENT":
		return pi.EquipmentMode, pi.EquipmentPrice, pi.EquipmentQty, pi.EquipmentBaseQty, true
	default:
		return "", 0, 0, 0, false
	}
}

func loadDiscoveredAdjacency(ctx context.Context, tx pgx.Tx, playerID string) (map[int][]int, error) {
	rows, err := tx.Query(ctx, `
		SELECT w.from_sector, w.to_sector FROM warps w
		JOIN player_discoveries f ON f.player_id=$1 AND f.sector_id=w.from_sector
		JOIN player_discoveries t ON t.player_id=$1 AND t.sector_id=w.to_sector
		ORDER BY w.from_sector,w.to_sector
	`, playerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	adj := make(map[int][]int)
	for rows.Next() {
		var from, to int
		if err := rows.Scan(&from, &to); err != nil {
			return nil, err
		}
		adj[from] = append(adj[from], to)
	}
	return adj, rows.Err()
}
