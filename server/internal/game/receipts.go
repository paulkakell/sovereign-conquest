package game

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var requestIDPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,96}$`)

func privateLookup(c CommandRequest) bool {
	switch c.Type {
	case "INTEL":
		return c.Action == "" || c.Action == "LIST"
	case "MARKET", "ROUTE":
		return true
	case "CORP":
		switch c.Action {
		case "", "INFO", "ROSTER", "PENDING", "INVITES":
			return true
		}
	case "PLANET":
		return c.Action == "" || c.Action == "INFO"
	}
	return false
}

type commandSession struct {
	userID  string
	version int64
}

func executeOnce(ctx context.Context, pool *pgxpool.Pool, playerID string, cmd CommandRequest, regenSeconds int, session *commandSession) (CommandResponse, error) {
	if cmd.RequestID != "" && !requestIDPattern.MatchString(cmd.RequestID) {
		return rejectCommand("Request ID must contain 1 to 96 letters, digits, underscores or hyphens.", "INVALID_REQUEST_ID")
	}
	if len(cmd.Type) > 32 || len(cmd.Action) > 32 || len(cmd.Commodity) > 32 || len(cmd.Name) > 256 ||
		len(cmd.Text) > 2048 || len(cmd.Quote) > 4096 || strings.ContainsRune(cmd.Type+cmd.Action+cmd.Commodity+cmd.Name+cmd.Text+cmd.Quote, 0) {
		return rejectCommand("A command field is too long or contains an invalid character.", "INVALID_ARGS")
	}
	dbFailure := CommandResponse{Error: "db error"}
	tx, err := pool.Begin(ctx)
	if err != nil {
		return dbFailure, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Serialize with season changes, then with other commands from this actor.
	// Read joined membership and receipts in new statements after the lock wait.
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock_shared(77252006)"); err != nil {
		return dbFailure, err
	}
	if session != nil {
		var valid bool
		err := tx.QueryRow(ctx, `
			SELECT session_version=$2 AND NOT must_change_password
				AND (account_status='active' OR (account_status='suspended' AND coalesce(suspended_until<=now(),false)))
			FROM users WHERE id=$1 FOR SHARE`, session.userID, session.version).Scan(&valid)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !valid) {
			return rejectCommand("Your session changed. Sign in again.", "SESSION_REVOKED")
		}
		if err != nil {
			return dbFailure, err
		}
	}
	if _, err := tx.Exec(ctx, "SELECT id FROM players WHERE id=$1 FOR NO KEY UPDATE", playerID); err != nil {
		return dbFailure, err
	}
	p, err := LoadPlayerForUpdate(ctx, tx, playerID)
	if err != nil {
		return dbFailure, err
	}
	if session != nil && p.UserID != session.userID {
		return rejectCommand("Your session changed. Sign in again.", "SESSION_REVOKED")
	}
	if p.MustChangePass {
		return rejectCommand("Password change required. Use the Change Password form.", "PASSWORD_CHANGE_REQUIRED")
	}
	if cmd.SeasonID != 0 && cmd.SeasonID != p.SeasonID {
		return rejectCommand("The season changed. Refresh your game before submitting another action.", "SEASON_CHANGED")
	}
	// Hold permissions until commit, including on rejected commands and replay.
	// Readers can share the corporation lock. Mutators take the stronger lock
	// up front to avoid conflicting lock upgrades.
	if p.CorpID != "" {
		lock := lockPlayerCorpRead
		if cmd.Type == "CORP" || cmd.Type == "PLANET" || cmd.Type == "INTEL" {
			lock = lockPlayerCorp
		}
		if err := lock(ctx, tx, &p); err != nil {
			return dbFailure, err
		}
	}
	var hash [sha256.Size]byte
	var refresh bool
	if cmd.RequestID != "" {
		body, err := json.Marshal(cmd)
		if err != nil {
			return dbFailure, err
		}
		hash = sha256.Sum256(body)
		var savedHash []byte
		var result []byte
		var canRead bool
		err = tx.QueryRow(ctx, `
			SELECT request_hash, result, access_scope=receipt_scope(player_id)
			FROM command_receipts WHERE season_id=$1 AND player_id=$2 AND request_id=$3`,
			p.SeasonID, p.ID, cmd.RequestID).Scan(&savedHash, &result, &canRead)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return dbFailure, err
		case !bytes.Equal(savedHash, hash[:]):
			return rejectCommand("That request ID belongs to another command.", "REQUEST_ID_CONFLICT")
		case privateLookup(cmd):
			// Read current permissions on every lookup. No restricted snapshot is stored.
			refresh = true
		case !canRead:
			return rejectCommand("Your access changed. Refresh your state to check the original result.", "RECEIPT_ACCESS_CHANGED")
		default:
			var response CommandResponse
			if err := json.Unmarshal(result, &response); err != nil {
				return dbFailure, err
			}
			return commandOutcome(response)
		}
	}

	RegenTurns(&p, regenSeconds, time.Now().UTC())
	if cmd.Quote != "" {
		valid, err := checkCommandQuote(ctx, tx, p, cmd)
		if err != nil {
			return dbFailure, err
		}
		if !valid {
			return rejectCommand("That quote changed. Preview the command again.", "STALE_QUOTE")
		}
	}

	// A savepoint lets a rejected action retain turn regeneration and a stable
	// rejection receipt without persisting partial game writes or an event.
	action, err := tx.Begin(ctx)
	if err != nil {
		return dbFailure, err
	}
	eventID, err := beginDomainEvent(ctx, action, p, cmd)
	if err != nil {
		return dbFailure, err
	}
	response, err := runCommand(ctx, action, p, cmd)
	var rejected CommandError
	switch {
	case errors.As(err, &rejected):
		if err := action.Rollback(ctx); err != nil {
			return dbFailure, err
		}
		response, err = prepareCommandResponse(ctx, tx, p, response, nil)
		if err != nil {
			return dbFailure, err
		}
	case err != nil:
		return dbFailure, err
	default:
		if err := action.Commit(ctx); err != nil {
			return dbFailure, err
		}
		response.EventID = eventID
	}
	response.RequestID = cmd.RequestID
	if cmd.RequestID != "" && !refresh {
		value := response
		if privateLookup(cmd) {
			value = CommandResponse{}
		}
		tag, err := tx.Exec(ctx, `
			INSERT INTO command_receipts(season_id,player_id,request_id,request_hash,access_scope,result,event_id)
			VALUES ($1,$2,$3,$4,receipt_scope($2),$5,nullif($6::bigint,0))`,
			p.SeasonID, p.ID, cmd.RequestID, hash[:], value, response.EventID)
		if err != nil {
			return dbFailure, err
		}
		if tag.RowsAffected() != 1 {
			return dbFailure, errors.New("command receipt was not recorded")
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return dbFailure, err
	}
	return commandOutcome(response)
}

func commandOutcome(response CommandResponse) (CommandResponse, error) {
	if !response.OK {
		return response, CommandError{Msg: response.Message}
	}
	return response, nil
}

// Keep only server-selected identifiers and numbers in events. Chat text,
// quotes, registration data and the request body never belong in the journal.
func beginDomainEvent(ctx context.Context, tx pgx.Tx, p Player, cmd CommandRequest) (int64, error) {
	if privateLookup(cmd) {
		return 0, nil
	}
	kind, objectType, id, transfer := cmd.Type, "sector", fmt.Sprint(p.SectorID), ""
	switch cmd.Type {
	case "MOVE", "INTEL":
		id = fmt.Sprint(cmd.To)
	case "TRADE":
		objectType, transfer = "port", cmd.Commodity
	case "PLANET":
		objectType = "planet_sector"
		if cmd.Action == "LOAD" || cmd.Action == "UNLOAD" {
			transfer = cmd.Commodity
		}
	case "CORP":
		objectType, id = "player", p.ID
		if p.CorpID != "" {
			objectType, id = "corporation", p.CorpID
		}
		if cmd.Action == "DEPOSIT" || cmd.Action == "WITHDRAW" {
			transfer = "CREDITS"
		}
	case "SHIPYARD":
		if cmd.Action == "" || cmd.Action == "INFO" || cmd.Action == "LIST" {
			return 0, nil
		}
		objectType, id = "player", p.ID
	case "MINE":
		if cmd.Action == "" || cmd.Action == "INFO" {
			return 0, nil
		}
	case "SCAN":
	default:
		return 0, nil
	}
	if cmd.Type != "SCAN" && cmd.Type != "MOVE" && cmd.Action != "" {
		kind += "." + cmd.Action
	}
	var eventID int64
	err := tx.QueryRow(ctx, `
		WITH e AS (
			INSERT INTO domain_events(season_id,actor_id,kind,object_type,object_id,payload)
			VALUES ($1,$2,$3,$4,$5,jsonb_build_object('sector',$6::int,'turn_cost',$7::int,'quantity',$8::bigint))
			RETURNING id
		)
		SELECT set_config('sc.event_id',id::text,true)::bigint
		FROM e WHERE set_config('sc.transfer_asset',$9,true) IS NOT NULL`,
		p.SeasonID, p.ID, kind, objectType, id, p.SectorID, effectiveCommandCost(p, cmd), cmd.Quantity, transfer).Scan(&eventID)
	return eventID, err
}
