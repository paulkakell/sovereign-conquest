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

type CommandError struct {
	Msg string
}

func (e CommandError) Error() string { return e.Msg }

func RegenTurns(p *Player, regenSeconds int, now time.Time) int {
	if regenSeconds < 10 {
		regenSeconds = 10
	}
	if p.LastTurnRegen.IsZero() {
		p.LastTurnRegen = now
		return 0
	}
	delta := now.Sub(p.LastTurnRegen)
	if delta <= 0 {
		return 0
	}
	added := int(delta.Seconds()) / regenSeconds
	if added <= 0 {
		return 0
	}
	p.Turns += added
	if p.Turns > p.TurnsMax {
		p.Turns = p.TurnsMax
	}
	p.LastTurnRegen = p.LastTurnRegen.Add(time.Duration(added*regenSeconds) * time.Second)
	return added
}

type logToInsert struct {
	kind string
	msg  string
}

func normalizeCommand(cmd CommandRequest) CommandRequest {
	cmd.Type = strings.ToUpper(strings.TrimSpace(cmd.Type))
	cmd.Action = strings.ToUpper(strings.TrimSpace(cmd.Action))
	cmd.Commodity = strings.ToUpper(strings.TrimSpace(cmd.Commodity))
	cmd.Name = strings.TrimSpace(cmd.Name)
	cmd.Text = strings.TrimSpace(cmd.Text)

	return cmd
}

// ExecuteCommand is the engine entry point for trusted, in-process callers.
func ExecuteCommand(ctx context.Context, pool *pgxpool.Pool, playerID string, cmd CommandRequest, regenSeconds int) (CommandResponse, error) {
	return executeOnce(ctx, pool, playerID, normalizeCommand(cmd), regenSeconds, nil)
}

// ExecuteSessionCommand revalidates the authenticated principal inside the
// database transaction, before a prior receipt can release any private state.
func ExecuteSessionCommand(ctx context.Context, pool *pgxpool.Pool, playerID, userID string, sessionVersion int64, cmd CommandRequest, regenSeconds int) (CommandResponse, error) {
	return executeOnce(ctx, pool, playerID, normalizeCommand(cmd), regenSeconds, &commandSession{userID, sessionVersion})
}

func runCommand(ctx context.Context, tx pgx.Tx, p Player, cmd CommandRequest) (CommandResponse, error) {
	cost := effectiveCommandCost(p, cmd)
	if cost > 0 && p.Turns < cost {
		return rejectCommand("Not enough turns.", "NOT_ENOUGH_TURNS")
	}

	success := false
	message := ""
	logsToInsert := make([]logToInsert, 0, 2)

	switch cmd.Type {
	case "SCAN":
		p.Turns -= cost
		success = true
		message = fmt.Sprintf("Scan complete for sector %d.", p.SectorID)
		logsToInsert = append(logsToInsert, logToInsert{kind: "ACTION", msg: message})
		if err := MarkDiscovered(ctx, tx, p.ID, p.SectorID); err != nil {
			return CommandResponse{Error: "db error"}, err
		}
		if err := CaptureScanIntel(ctx, tx, p.ID, p.SectorID); err != nil {
			return CommandResponse{OK: false, Error: "db error"}, err
		}

	case "MOVE":
		if cmd.To < 1 {
			return rejectCommand("Invalid destination sector.", "INVALID_MOVE")
		}
		if !p.IsAdmin {
			var ok int
			err := tx.QueryRow(ctx, "SELECT 1 FROM warps WHERE from_sector=$1 AND to_sector=$2", p.SectorID, cmd.To).Scan(&ok)
			if errors.Is(err, pgx.ErrNoRows) {
				return rejectCommand("No warp to that sector.", "INVALID_MOVE")
			}
			if err != nil {
				return CommandResponse{OK: false, Error: "db error"}, err
			}
		} else {
			// God mode: allow moving to any existing sector (teleport).
			var ok int
			err := tx.QueryRow(ctx, "SELECT 1 FROM sectors WHERE id=$1", cmd.To).Scan(&ok)
			if errors.Is(err, pgx.ErrNoRows) {
				return rejectCommand("Invalid destination sector.", "INVALID_MOVE")
			}
			if err != nil {
				return CommandResponse{OK: false, Error: "db error"}, err
			}
		}
		p.Turns -= cost
		p.SectorID = cmd.To
		success = true
		moveMsg := fmt.Sprintf("Moved to sector %d.", p.SectorID)
		message = moveMsg
		logsToInsert = append(logsToInsert, logToInsert{kind: "ACTION", msg: moveMsg})
		if err := MarkDiscovered(ctx, tx, p.ID, p.SectorID); err != nil {
			return CommandResponse{Error: "db error"}, err
		}

		evtMsg, evtKind, evtLog, evtErr := applySectorEventOnEntry(ctx, tx, &p)
		if evtErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, evtErr
		}
		if evtMsg != "" {
			message = message + "\n" + evtMsg
			if evtLog != "" {
				logsToInsert = append(logsToInsert, logToInsert{kind: evtKind, msg: evtLog})
			}
		}

		strikeMsg, strikeLog, strikeErr := applyMineStrike(ctx, tx, &p)
		if strikeErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, strikeErr
		}
		if strikeMsg != "" {
			message = message + "\n" + strikeMsg
			if strikeLog != "" {
				logsToInsert = append(logsToInsert, logToInsert{kind: "COMBAT", msg: strikeLog})
			}
		}

	case "MARKET":
		out, execErr := executeMarketCommand(ctx, tx, p, cmd)
		if execErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, execErr
		}
		success = true
		message = out

	case "ROUTE":
		out, execErr := executeRouteCommand(ctx, tx, p, cmd)
		if execErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, execErr
		}
		success = true
		message = out

	case "INTEL":
		out, execErr := executeIntelCommand(ctx, tx, p, cmd)
		if execErr != nil {
			return CommandResponse{Error: "db error"}, execErr
		}
		if !out.OK {
			return rejectCommand(out.Message, out.ErrorCode)
		}
		success = true
		message = out.Message

	case "EVENTS":
		out, execErr := executeEventsCommand(ctx, tx, p)
		if execErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, execErr
		}
		success = true
		message = out
		logsToInsert = append(logsToInsert, logToInsert{kind: "SYSTEM", msg: out})

	case "TRADE":
		tradeMsg, tradeOk, tradeErr := executeTrade(ctx, tx, &p, cmd)
		if tradeErr != nil {
			// Database/transaction error: rollback to avoid partially applied state.
			return CommandResponse{OK: false, Error: "db error"}, tradeErr
		}
		if !tradeOk {
			return rejectCommand(tradeMsg, "TRADE_ERROR")
		}
		p.Turns -= cost
		success = true
		message = tradeMsg
		logsToInsert = append(logsToInsert, logToInsert{kind: "ACTION", msg: tradeMsg})

	case "PLANET":
		out, execErr := executePlanetCommand(ctx, tx, &p, cmd)
		if execErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, execErr
		}
		if !out.OK {
			return rejectCommand(out.Message, out.ErrorCode)
		}
		p.Turns -= cost
		success = true
		message = out.Message
		for _, l := range out.Logs {
			logsToInsert = append(logsToInsert, logToInsert{kind: l.kind, msg: l.msg})
		}

	case "CORP":
		out, execErr := executeCorpCommand(ctx, tx, &p, cmd)
		if execErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, execErr
		}
		if !out.OK {
			return rejectCommand(out.Message, out.ErrorCode)
		}
		p.Turns -= cost
		success = true
		message = out.Message
		for _, l := range out.Logs {
			logsToInsert = append(logsToInsert, logToInsert{kind: l.kind, msg: l.msg})
		}

	case "MINE":
		out, execErr := executeMineCommand(ctx, tx, &p, cmd)
		if execErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, execErr
		}
		if !out.OK {
			return rejectCommand(out.Message, out.ErrorCode)
		}
		p.Turns -= cost
		success = true
		message = out.Message
		for _, l := range out.Logs {
			logsToInsert = append(logsToInsert, logToInsert{kind: l.kind, msg: l.msg})
		}

	case "SHIPYARD":
		out, execErr := executeShipyardCommand(ctx, tx, &p, cmd)
		if execErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, execErr
		}
		if !out.OK {
			return rejectCommand(out.Message, out.ErrorCode)
		}
		success = true
		message = out.Message
		for _, l := range out.Logs {
			logsToInsert = append(logsToInsert, logToInsert{kind: l.kind, msg: l.msg})
		}

	case "RANKINGS":
		out, execErr := executeRankingsCommand(ctx, tx, p)
		if execErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, execErr
		}
		success = true
		message = out
		logsToInsert = append(logsToInsert, logToInsert{kind: "SYSTEM", msg: out})

	case "SEASON":
		out, execErr := executeSeasonCommand(ctx, tx, p)
		if execErr != nil {
			return CommandResponse{OK: false, Error: "db error"}, execErr
		}
		success = true
		message = out
		logsToInsert = append(logsToInsert, logToInsert{kind: "SYSTEM", msg: out})

	case "HELP":
		success = true
		message = helpText()
		logsToInsert = append(logsToInsert, logToInsert{kind: "SYSTEM", msg: message})

	default:
		return rejectCommand("Unknown command.", "UNKNOWN_COMMAND")
	}

	// Award XP for successful actions.
	if success {
		xpGain := XPGainForCommand(cmd, cost)
		if xpGain > 0 {
			leveled, _, newLevel := AwardXP(&p, xpGain)
			if leveled {
				rankMsg := fmt.Sprintf("Rank up! Level %d (%s).", newLevel, RankNameForLevel(newLevel))
				logsToInsert = append(logsToInsert, logToInsert{kind: "SYSTEM", msg: rankMsg})
				message = message + "\n" + rankMsg
			}
		}
	}

	// Never leave restricted lookups in history after sharing or membership ends.
	if privateLookup(cmd) {
		logsToInsert = nil
	}
	return prepareCommandResponse(ctx, tx, p, CommandResponse{OK: success, Message: message}, logsToInsert)
}

func rejectCommand(msg, code string) (CommandResponse, error) {
	return CommandResponse{Message: msg, Error: code}, CommandError{Msg: msg}
}

func prepareCommandResponse(ctx context.Context, tx pgx.Tx, p Player, response CommandResponse, entries []logToInsert) (CommandResponse, error) {
	dbFailure := CommandResponse{Error: "db error"}
	if err := SavePlayer(ctx, tx, p); err != nil {
		return dbFailure, err
	}
	for _, entry := range entries {
		if entry.msg == "" {
			continue
		}
		if err := InsertLog(ctx, tx, p.ID, entry.kind, entry.msg); err != nil {
			return dbFailure, err
		}
	}

	// Read the response on the same connection. A failed read after commit
	// could otherwise induce a retry of a command that already took effect.
	sector, err := LoadSectorView(ctx, tx, p.SectorID, p.ID)
	if err != nil {
		return dbFailure, err
	}
	logs, err := LoadRecentLogs(ctx, tx, p.ID, 20)
	if err != nil {
		return dbFailure, err
	}
	response.State = p.ToState()
	response.Sector = sector
	response.Logs = logs
	return response, nil
}

func HelpLines() []string {
	return []string{
		"First flight",
		"SCAN at your starting port. Move empty through a listed warp. SCAN at other ports, then use ROUTE to find a buyer before loading.",
		"Port SELL means you can buy. Port BUY means you can sell. MARKET shows your actions instead.",
		"Use one command per line. Replace {required} values, omit [optional] values or supply one choice. Leave out the brackets.",
		"",
		"Travel and reports",
		"SCAN (immediate, 1 turn) | MOVE {sector} | EVENTS | INTEL LIST",
		"MARKET [commodity] | ROUTE [commodity] | INTEL SHARE {sector} | INTEL REVOKE {sector}",
		"",
		"Trade and ships",
		"TRADE {BUY|SELL} {ORE|ORGANICS|EQUIPMENT} {quantity}",
		"Try TRADE BUY ORE 3 at a supplier. Review the cost before confirming.",
		"SHIPYARD | SHIPYARD BUY {SCOUT|TRADER|FREIGHTER|INTERCEPTOR} | SHIPYARD SELL | SHIPYARD UPGRADE {CARGO|TURNS}",
		"",
		"Planets and defenses",
		"PLANET INFO | PLANET COLONIZE [name] | PLANET LOAD {commodity} {quantity} | PLANET UNLOAD {commodity} {quantity} | PLANET UPGRADE CITADEL",
		"PLANET TRANSFER {corporation name} CONFIRM (permanently gives away the local planet and its contents)",
		"MINE INFO | MINE DEPLOY {quantity} | MINE SWEEP",
		"",
		"Corporations",
		"CORP INFO | CORP CREATE {name} | CORP JOIN {name} | CORP LEAVE | CORP SAY {message} | CORP DEPOSIT {credits} | CORP WITHDRAW {credits}",
		"CORP ROSTER [page] | CORP PENDING [page] | CORP INVITES [page] | CORP POLICY {OPEN|APPLICATION|INVITE}",
		"CORP APPLY {corp} | CORP CANCEL {corp} | CORP INVITE {user} | CORP REVOKE {user}",
		"CORP ACCEPT {user} | CORP REJECT {user} | CORP KICK {user} | CORP ROLE {user} {MEMBER|OFFICER|LEADER}",
		"",
		"Progress",
		"RANKINGS (top ten by personal credits) | SEASON (current season and start time) | HELP",
	}
}

func helpText() string {
	return strings.Join(HelpLines(), "\n")
}

func effectiveCommandCost(p Player, cmd CommandRequest) int {
	if p.IsAdmin {
		return 0
	}
	return commandCost(cmd)
}

func commandCost(cmd CommandRequest) int {
	switch cmd.Type {
	case "SCAN":
		return 1
	case "MOVE":
		return 1
	case "TRADE":
		return 1
	case "PLANET":
		switch cmd.Action {
		case "COLONIZE":
			return 5
		case "LOAD", "UNLOAD":
			return 1
		case "UPGRADE_CITADEL":
			return 2
		default:
			return 0
		}
	case "MINE":
		switch cmd.Action {
		case "DEPLOY", "SWEEP":
			return 1
		default:
			return 0
		}
	case "HELP", "INTEL", "CORP", "RANKINGS", "SEASON", "MARKET", "ROUTE", "EVENTS", "SHIPYARD":
		return 0
	default:
		return 0
	}
}
