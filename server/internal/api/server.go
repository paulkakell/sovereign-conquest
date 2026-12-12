package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"sovereignconquest/internal/auth"
	"sovereignconquest/internal/config"
	"sovereignconquest/internal/game"
	"sovereignconquest/internal/util"
)

type Server struct {
	Cfg  config.Config
	Pool *pgxpool.Pool
}

func (s *Server) Router() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.RequestID)
	r.Use(middleware.RealIP)
	r.Use(middleware.Recoverer)
	r.Use(middleware.Timeout(15 * time.Second))

	r.Get("/api/healthz", func(w http.ResponseWriter, r *http.Request) {
		// Health/version checks should never be cached (used by the UI for live version badging).
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"name":    config.AppName,
			"version": config.Version,
		})
	})
	r.Get("/api/version", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":      true,
			"name":    config.AppName,
			"version": config.Version,
		})
	})
	r.Get("/api/help", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":   true,
			"help": game.HelpLines(),
		})
	})

	r.Post("/api/register", s.handleRegister)
	r.Post("/api/login", s.handleLogin)

	r.Group(func(protected chi.Router) {
		protected.Use(s.authMiddleware)
		protected.Get("/api/state", s.handleState)
		protected.Get("/api/map", s.handlePlayerMap)
		protected.Post("/api/preview", s.handlePreview)
		protected.With(s.adminMiddleware).Get("/api/admin/jobs", s.handleJobs)
		protected.Post("/api/command", s.handleCommand)
		protected.Post("/api/change_password", s.handleChangePassword)
		// Direct messages / bug reporting
		protected.Get("/api/messages/inbox", s.handleInboxMessages)
		protected.Get("/api/messages/sent", s.handleSentMessages)
		protected.Get("/api/messages/unread_count", s.handleUnreadMessageCount)
		protected.Post("/api/messages/mark_read", s.handleMarkMessagesRead)
		protected.Post("/api/messages/delete", s.handleDeleteMessage)
		protected.Post("/api/messages/send", s.handleSendMessage)
		protected.Post("/api/messages/report", s.handleReportMessage)
		protected.Get("/api/messages/attachments/{id}", s.handleDownloadMessageAttachment)
		protected.Group(func(admin chi.Router) {
			admin.Use(s.adminMiddleware)
			admin.Get("/api/admin/ansi_map", s.handleAdminAnsiMap)
			admin.Get("/api/admin/users", s.handleAdminUsers)
			admin.Get("/api/admin/users/{id}", s.handleAdminUser)
			admin.Patch("/api/admin/users/{id}", s.handleAdminUserUpdate)
			admin.Post("/api/admin/users/{id}/moderation", s.handleAdminUserModeration)
			if s.Cfg.AdminSecret != "" {
				admin.Post("/api/admin/soft_wipe", s.handleAdminSoftWipe)
			}
		})
		protected.Post("/api/bug_report", s.handleBugReport)
	})

	if s.Cfg.WebRoot != "" {
		r.NotFound(spaHandler(s.Cfg.WebRoot))
	}

	return r
}

type ctxKey string

const ctxPlayerID ctxKey = "player_id"
const ctxUserID ctxKey = "user_id"
const ctxSession ctxKey = "session"
const ctxClaims ctxKey = "claims"

func (s *Server) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := r.Header.Get("Authorization")
		if len(h) > 8192 || !strings.HasPrefix(h, "Bearer ") {
			writeError(w, http.StatusUnauthorized, "missing bearer token")
			return
		}
		token := strings.TrimPrefix(h, "Bearer ")
		claims, err := auth.ParseToken(s.Cfg.JWTSecret, token)
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid token")
			return
		}
		if s.Pool == nil {
			writeError(w, http.StatusServiceUnavailable, "database unavailable")
			return
		}
		session, err := auth.LoadSession(r.Context(), s.Pool, claims.UserID, claims.PlayerID)
		if !checkSession(w, session, claims, err) {
			return
		}
		if session.MustChangePassword && r.URL.Path != "/api/state" && r.URL.Path != "/api/change_password" {
			writeAccessError(w, http.StatusForbidden, "password_change_required", "Change your password before continuing.")
			return
		}
		ctx := context.WithValue(r.Context(), ctxPlayerID, claims.PlayerID)
		ctx = context.WithValue(ctx, ctxUserID, claims.UserID)
		ctx = context.WithValue(ctx, ctxSession, session)
		ctx = context.WithValue(ctx, ctxClaims, claims)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func playerIDFrom(ctx context.Context) (string, bool) {
	v := ctx.Value(ctxPlayerID)
	id, ok := v.(string)
	return id, ok
}

func mustPlayerID(ctx context.Context) string {
	id, _ := playerIDFrom(ctx)
	return id
}

func userIDFrom(ctx context.Context) (string, bool) {
	v := ctx.Value(ctxUserID)
	id, ok := v.(string)
	return id, ok
}

type registerRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type authResponse struct {
	Token  string           `json:"token"`
	State  game.PlayerState `json:"state"`
	Sector game.SectorView  `json:"sector"`
	Logs   []game.LogEntry  `json:"logs,omitempty"`
}

type changePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	req.Username = strings.TrimSpace(req.Username)
	if len(req.Username) < 3 || len(req.Username) > 20 {
		writeError(w, http.StatusBadRequest, "username must be 3-20 chars")
		return
	}
	if err := auth.ValidatePasswordLength(req.Password); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create account")
		return
	}

	tx, err := s.Pool.Begin(r.Context())
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	defer func() { _ = tx.Rollback(r.Context()) }()

	var userID, playerID string
	userID, err = util.NewID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create account")
		return
	}
	playerID, err = util.NewID()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create account")
		return
	}

	err = tx.QueryRow(r.Context(), `
		INSERT INTO users(id, username, password_hash)
		VALUES ($1, $2, $3)
		RETURNING id
	`, userID, req.Username, hash).Scan(&userID)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			writeError(w, http.StatusBadRequest, "username unavailable")
			return
		}
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	if err := game.CreateStarterPlayer(r.Context(), tx, playerID, userID, false); err != nil {
		writeError(w, http.StatusInternalServerError, "unable to initialize player")
		return
	}
	if err := game.InsertLog(r.Context(), tx, playerID, "SYSTEM", "Welcome to Sovereign Conquest. Start with SCAN, then MOVE and TRADE."); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	if err := tx.Commit(r.Context()); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	token, err := auth.MintToken(s.Cfg.JWTSecret, userID, playerID, 7*24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to mint token")
		return
	}

	state, sector, logs, err := s.loadState(r.Context(), playerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, authResponse{Token: token, State: state, Sector: sector, Logs: logs})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req registerRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	req.Username = strings.TrimSpace(req.Username)

	var userID, playerID, hash string
	var session auth.Session
	err := s.Pool.QueryRow(r.Context(), `
		SELECT u.id, p.id, u.password_hash, u.session_version, u.account_status, u.suspended_until
		FROM users u
		JOIN players p ON p.user_id = u.id
		WHERE u.username = $1
	`, req.Username).Scan(&userID, &playerID, &hash, &session.Version, &session.Status, &session.SuspendedUntil)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if !auth.CheckPassword(hash, req.Password) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}
	if !checkAccountAccess(w, session) {
		return
	}

	token, err := auth.MintTokenForSession(s.Cfg.JWTSecret, userID, playerID, session.Version, 7*24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to mint token")
		return
	}

	state, sector, logs, err := s.loadState(r.Context(), playerID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, authResponse{Token: token, State: state, Sector: sector, Logs: logs})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	uid, ok := userIDFrom(r.Context())
	if !ok || uid == "" {
		writeError(w, http.StatusUnauthorized, "missing user context")
		return
	}

	var req changePasswordRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if err := auth.ValidatePasswordLength(req.NewPassword); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	var hash string
	if err := s.Pool.QueryRow(r.Context(), "SELECT password_hash FROM users WHERE id=$1", uid).Scan(&hash); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	if !auth.CheckPassword(hash, req.OldPassword) {
		writeError(w, http.StatusUnauthorized, "invalid credentials")
		return
	}

	newHash, err := auth.HashPassword(req.NewPassword)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to update password")
		return
	}

	// Compare the original hash and session version so a concurrent reset or ban
	// cannot be overwritten by a password-change request already in flight.
	session, _ := r.Context().Value(ctxSession).(auth.Session)
	var version int64
	err = s.Pool.QueryRow(r.Context(), `
		UPDATE users
		SET password_hash=$2, must_change_password=false, password_changed_at=now(),
		    session_version=session_version+1, account_revision=account_revision+1
		WHERE id=$1 AND password_hash=$3 AND session_version=$4
		RETURNING session_version
	`, uid, newHash, hash, session.Version).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		writeAccessError(w, http.StatusUnauthorized, "session_revoked", "Account changed. Please sign in again.")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	token, err := auth.MintTokenForSession(s.Cfg.JWTSecret, uid, mustPlayerID(r.Context()), version, 7*24*time.Hour)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "Password updated. Please sign in again.")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "token": token})
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	pid, ok := playerIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing player context")
		return
	}

	state, sector, logs, err := s.loadState(r.Context(), pid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":     true,
		"state":  state,
		"sector": sector,
		"logs":   logs,
	})
}

func (s *Server) loadState(ctx context.Context, playerID string) (game.PlayerState, game.SectorView, []game.LogEntry, error) {
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		return game.PlayerState{}, game.SectorView{}, nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	p, err := game.LoadPlayerForUpdate(ctx, tx, playerID)
	if err != nil {
		return game.PlayerState{}, game.SectorView{}, nil, err
	}

	// Turns regenerate on demand, but the last regen timestamp must be persisted to avoid double counting.
	game.RegenTurns(&p, s.Cfg.TurnRegenSeconds, time.Now().UTC())
	if err := game.SavePlayer(ctx, tx, p); err != nil {
		return game.PlayerState{}, game.SectorView{}, nil, err
	}

	sector, err := game.LoadSectorView(ctx, tx, p.SectorID, playerID)
	if err != nil {
		return game.PlayerState{}, game.SectorView{}, nil, err
	}

	logs, err := game.LoadRecentLogs(ctx, tx, playerID, 20)
	if err != nil {
		return game.PlayerState{}, game.SectorView{}, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return game.PlayerState{}, game.SectorView{}, nil, err
	}
	return p.ToState(), sector, logs, nil
}

func (s *Server) handleCommand(w http.ResponseWriter, r *http.Request) {
	pid, ok := playerIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing player context")
		return
	}

	var cmd game.CommandRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&cmd); err != nil || decoder.Decode(new(any)) != io.EOF {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}

	uid, haveUser := userIDFrom(r.Context())
	session, haveSession := r.Context().Value(ctxSession).(auth.Session)
	if !haveUser || !haveSession {
		writeError(w, http.StatusUnauthorized, "missing account context")
		return
	}
	resp, err := game.ExecuteSessionCommand(r.Context(), s.Pool, pid, uid, session.Version, cmd, s.Cfg.TurnRegenSeconds)
	if err != nil {
		var ce game.CommandError
		if errors.As(err, &ce) {
			status := http.StatusBadRequest
			switch resp.Error {
			case "SESSION_REVOKED":
				status = http.StatusUnauthorized
			case "REQUEST_ID_CONFLICT", "RECEIPT_ACCESS_CHANGED", "SEASON_CHANGED", "STALE_QUOTE":
				status = http.StatusConflict
			}
			writeJSON(w, status, resp)
			return
		}
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusBadRequest, "invalid command")
			return
		}
		writeError(w, http.StatusInternalServerError, "server error")
		return
	}

	writeJSON(w, http.StatusOK, resp)
}

// ---- Direct messaging / bug reporting ----

const (
	maxDirectMessageSubjectLen = 120
	maxDirectMessageBodyLen    = 4000
	maxBugReportBodyLen        = 8000

	maxAttachmentCount      = 5
	maxAttachmentBytes      = 5 << 20  // 5 MiB each
	maxTotalUploadBytes     = 25 << 20 // 25 MiB total request cap
	maxMultipartMemory      = 8 << 20  // 8 MiB in-memory before spilling to disk
	maxAttachmentNameLen    = 200
	defaultMessageListLimit = 20
	defaultMessageListMax   = 50
)

type sendMessageJSONRequest struct {
	ToUsername       string `json:"to_username"`
	Subject          string `json:"subject"`
	Body             string `json:"body"`
	RelatedMessageID *int64 `json:"related_message_id,omitempty"`
}

type reportMessageRequest struct {
	MessageID int64 `json:"message_id"`
}

type attachmentInput struct {
	Filename    string
	ContentType string
	Data        []byte
}

func (s *Server) handleInboxMessages(w http.ResponseWriter, r *http.Request) {
	pid, ok := playerIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing player context")
		return
	}

	limit := parseLimit(r, defaultMessageListLimit, defaultMessageListMax)
	msgs, err := game.LoadInboxDirectMessages(r.Context(), s.Pool, pid, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"messages": msgs,
	})
}

func (s *Server) handleSentMessages(w http.ResponseWriter, r *http.Request) {
	pid, ok := playerIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing player context")
		return
	}

	limit := parseLimit(r, defaultMessageListLimit, defaultMessageListMax)
	msgs, err := game.LoadSentDirectMessages(r.Context(), s.Pool, pid, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":       true,
		"messages": msgs,
	})
}

type markReadMessagesRequest struct {
	MessageIDs []int64 `json:"message_ids"`
}

type deleteMessageRequest struct {
	MessageID int64 `json:"message_id"`
}

func (s *Server) handleUnreadMessageCount(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pid := mustPlayerID(ctx)

	c, err := game.CountUnreadDirectMessages(ctx, s.Pool, pid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "unread": c})
}

func (s *Server) handleMarkMessagesRead(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pid := mustPlayerID(ctx)

	var req markReadMessagesRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if len(req.MessageIDs) == 0 {
		writeError(w, http.StatusBadRequest, "message_ids required")
		return
	}

	updated, err := game.MarkDirectMessagesRead(ctx, s.Pool, pid, req.MessageIDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "updated": updated})
}

func (s *Server) handleDeleteMessage(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	pid := mustPlayerID(ctx)

	var req deleteMessageRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.MessageID <= 0 {
		writeError(w, http.StatusBadRequest, "message_id required")
		return
	}

	if err := game.DeleteDirectMessage(ctx, s.Pool, pid, req.MessageID); err != nil {
		if errors.Is(err, game.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSendMessage(w http.ResponseWriter, r *http.Request) {
	pid, ok := playerIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing player context")
		return
	}

	toUsername, subject, body, relatedMessageID, atts, parseErr := parseMessagePayload(w, r, maxDirectMessageBodyLen)
	if parseErr != nil {
		writeError(w, http.StatusBadRequest, parseErr.Error())
		return
	}

	// Validate
	toUsername = strings.TrimSpace(toUsername)
	if len(toUsername) < 3 || len(toUsername) > 20 {
		writeError(w, http.StatusBadRequest, "recipient username must be 3-20 chars")
		return
	}
	if len(subject) > maxDirectMessageSubjectLen {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("subject too long (max %d)", maxDirectMessageSubjectLen))
		return
	}
	body = strings.TrimSpace(body)
	if body == "" {
		writeError(w, http.StatusBadRequest, "message body cannot be empty")
		return
	}
	if len(body) > maxDirectMessageBodyLen {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("message too long (max %d)", maxDirectMessageBodyLen))
		return
	}

	ctx := r.Context()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()

	toPID, err := game.LookupPlayerIDByUsername(ctx, tx, toUsername)
	if errors.Is(err, game.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "unknown recipient username")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	if toPID == pid {
		writeError(w, http.StatusBadRequest, "cannot send a message to yourself")
		return
	}

	if relatedMessageID != nil {
		// Related message must be visible to the sender (sender or recipient of the original).
		var okRel bool
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM direct_messages WHERE id=$1 AND (from_player_id=$2 OR to_player_id=$2))`, *relatedMessageID, pid).Scan(&okRel)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "db error")
			return
		}
		if !okRel {
			writeError(w, http.StatusBadRequest, "invalid related_message_id")
			return
		}
	}

	msgID, err := game.InsertDirectMessage(ctx, tx, pid, toPID, game.MessageKindUser, strings.TrimSpace(subject), body, relatedMessageID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	for _, a := range atts {
		if err := game.InsertDirectMessageAttachment(ctx, tx, msgID, a.Filename, a.ContentType, a.Data); err != nil {
			writeError(w, http.StatusInternalServerError, "db error")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Message sent.",
		"id":      msgID,
	})
}

func (s *Server) handleReportMessage(w http.ResponseWriter, r *http.Request) {
	pid, ok := playerIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing player context")
		return
	}

	var req reportMessageRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json")
		return
	}
	if req.MessageID < 1 {
		writeError(w, http.StatusBadRequest, "invalid message_id")
		return
	}

	ctx := r.Context()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()

	reporterUsername, err := game.LookupUsernameByPlayerID(ctx, tx, pid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	reported, atts, err := game.LoadDirectMessageForReport(ctx, tx, pid, req.MessageID)
	if errors.Is(err, game.ErrNotFound) {
		writeError(w, http.StatusNotFound, "message not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	if reported.Kind != game.MessageKindUser {
		writeError(w, http.StatusBadRequest, "only direct user messages can be reported")
		return
	}

	adminPID, err := game.LookupAdminPlayerID(ctx, tx, s.Cfg.InitialAdminUser)
	if errors.Is(err, game.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "admin account not available")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	subject := fmt.Sprintf("Spam/Abuse Report: message #%d", reported.ID)
	body := game.FormatSpamReportBody(reporterUsername, reported)
	related := reported.ID

	reportMsgID, err := game.InsertDirectMessage(ctx, tx, pid, adminPID, game.MessageKindSpamReport, subject, body, &related)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	for _, a := range atts {
		if err := game.InsertDirectMessageAttachment(ctx, tx, reportMsgID, a.Filename, a.ContentType, a.Data); err != nil {
			writeError(w, http.StatusInternalServerError, "db error")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Reported to admin.",
	})
}

func (s *Server) handleAdminAnsiMap(w http.ResponseWriter, r *http.Request) {
	pid, ok := playerIDFrom(r.Context())
	if !ok || pid == "" {
		writeError(w, http.StatusUnauthorized, "missing player context")
		return
	}

	var isAdmin bool
	err := s.Pool.QueryRow(r.Context(), `
		SELECT u.is_admin
		FROM players p
		JOIN users u ON u.id = p.user_id
		WHERE p.id = $1
	`, pid).Scan(&isAdmin)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, http.StatusUnauthorized, "player not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	if !isAdmin {
		writeError(w, http.StatusForbidden, "admin access required")
		return
	}

	ansiMap, err := game.GenerateAdminAnsiMap(r.Context(), s.Pool)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":  true,
		"map": ansiMap,
	})
}

func (s *Server) handleBugReport(w http.ResponseWriter, r *http.Request) {
	pid, ok := playerIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing player context")
		return
	}

	// Only multipart is supported here (attachments).
	r.Body = http.MaxBytesReader(w, r.Body, maxTotalUploadBytes)
	if err := r.ParseMultipartForm(maxMultipartMemory); err != nil { // #nosec G120 -- MaxBytesReader immediately above caps the complete request body.
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusBadRequest, fmt.Sprintf("upload too large (max %d bytes)", maxTotalUploadBytes))
			return
		}
		writeError(w, http.StatusBadRequest, "invalid form data")
		return
	}

	subject := strings.TrimSpace(r.FormValue("subject"))
	if subject == "" {
		subject = "Bug report"
	}
	if len(subject) > maxDirectMessageSubjectLen {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("title too long (max %d)", maxDirectMessageSubjectLen))
		return
	}

	body := strings.TrimSpace(r.FormValue("body"))
	if body == "" {
		writeError(w, http.StatusBadRequest, "description cannot be empty")
		return
	}
	if len(body) > maxBugReportBodyLen {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("description too long (max %d)", maxBugReportBodyLen))
		return
	}

	files := []*multipart.FileHeader{}
	if r.MultipartForm != nil {
		files = r.MultipartForm.File["attachments"]
	}
	attachments, err := readAttachments(files)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	ctx := r.Context()
	tx, err := s.Pool.Begin(ctx)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	defer func() { _ = tx.Rollback(ctx) }()

	reporterUsername, err := game.LookupUsernameByPlayerID(ctx, tx, pid)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	adminPID, err := game.LookupAdminPlayerID(ctx, tx, s.Cfg.InitialAdminUser)
	if errors.Is(err, game.ErrNotFound) {
		writeError(w, http.StatusBadRequest, "admin account not available")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	fullSubject := fmt.Sprintf("Bug Report: %s", subject)
	fullBody := fmt.Sprintf("Bug report submitted by %s.\n\n%s", reporterUsername, body)

	msgID, err := game.InsertDirectMessage(ctx, tx, pid, adminPID, game.MessageKindBugReport, fullSubject, fullBody, nil)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	for _, a := range attachments {
		if err := game.InsertDirectMessageAttachment(ctx, tx, msgID, a.Filename, a.ContentType, a.Data); err != nil {
			writeError(w, http.StatusInternalServerError, "db error")
			return
		}
	}

	if err := tx.Commit(ctx); err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":      true,
		"message": "Bug report sent to admin.",
		"id":      msgID,
	})
}

func (s *Server) handleDownloadMessageAttachment(w http.ResponseWriter, r *http.Request) {
	pid, ok := playerIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing player context")
		return
	}
	uid, ok := userIDFrom(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "missing user context")
		return
	}

	idStr := chi.URLParam(r, "id")
	attID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || attID < 1 {
		writeError(w, http.StatusBadRequest, "invalid attachment id")
		return
	}

	// Determine admin status from users table.
	isAdmin := false
	var adminOK bool
	if err := s.Pool.QueryRow(r.Context(), "SELECT is_admin FROM users WHERE id=$1", uid).Scan(&adminOK); err == nil {
		isAdmin = adminOK
	}

	var filename, contentType string
	var data []byte
	if isAdmin {
		filename, contentType, data, err = game.LoadDirectMessageAttachmentForAdmin(r.Context(), s.Pool, attID)
	} else {
		filename, contentType, data, err = game.LoadDirectMessageAttachmentForPlayer(r.Context(), s.Pool, attID, pid)
	}
	if errors.Is(err, game.ErrNotFound) {
		writeError(w, http.StatusNotFound, "attachment not found")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}

	// Avoid caching attachments.
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", contentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", sanitizeFilename(filename)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func parseLimit(r *http.Request, def, max int) int {
	q := strings.TrimSpace(r.URL.Query().Get("limit"))
	if q == "" {
		return def
	}
	n, err := strconv.Atoi(q)
	if err != nil {
		return def
	}
	if n < 1 {
		return def
	}
	if n > max {
		return max
	}
	return n
}

func parseMessagePayload(w http.ResponseWriter, r *http.Request, maxLen int) (toUsername, subject, body string, relatedMessageID *int64, atts []attachmentInput, err error) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		mr, e := r.MultipartReader()
		if e != nil {
			return "", "", "", nil, nil, fmt.Errorf("invalid multipart: %w", e)
		}
		fields := map[string]string{}
		var attachments []attachmentInput
		for {
			part, e := mr.NextPart()
			if e == io.EOF {
				break
			}
			if e != nil {
				return "", "", "", nil, nil, fmt.Errorf("multipart read error: %w", e)
			}
			name := part.FormName()
			if name == "attachment" {
				fn := part.FileName()
				ct := part.Header.Get("Content-Type")
				data, e := io.ReadAll(io.LimitReader(part, int64(maxAttachmentBytes)+1))
				if e != nil {
					return "", "", "", nil, nil, fmt.Errorf("attachment read error: %w", e)
				}
				if len(data) > maxAttachmentBytes {
					return "", "", "", nil, nil, fmt.Errorf("attachment too large (max %d bytes)", maxAttachmentBytes)
				}
				attachments = append(attachments, attachmentInput{Filename: fn, ContentType: ct, Data: data})
				continue
			}

			val, e := io.ReadAll(io.LimitReader(part, int64(maxLen)+1))
			if e != nil {
				return "", "", "", nil, nil, fmt.Errorf("read error: %w", e)
			}
			if len(val) > maxLen {
				return "", "", "", nil, nil, fmt.Errorf("field too long")
			}
			fields[name] = string(val)
		}

		var rel *int64
		if raw := strings.TrimSpace(fields["related_message_id"]); raw != "" {
			id, e := strconv.ParseInt(raw, 10, 64)
			if e != nil {
				return "", "", "", nil, nil, fmt.Errorf("invalid related_message_id")
			}
			rel = &id
		}

		return fields["to_username"], fields["subject"], fields["body"], rel, attachments, nil
	}

	// JSON
	var payload sendMessageJSONRequest
	dec := json.NewDecoder(io.LimitReader(r.Body, int64(maxLen)+1024))
	if e := dec.Decode(&payload); e != nil {
		return "", "", "", nil, nil, fmt.Errorf("invalid json")
	}
	return payload.ToUsername, payload.Subject, payload.Body, payload.RelatedMessageID, nil, nil
}

func readAttachments(files []*multipart.FileHeader) ([]attachmentInput, error) {
	if len(files) == 0 {
		return nil, nil
	}
	if len(files) > maxAttachmentCount {
		return nil, fmt.Errorf("too many attachments (max %d)", maxAttachmentCount)
	}

	total := int64(0)
	out := make([]attachmentInput, 0, len(files))
	for _, fh := range files {
		if fh == nil {
			continue
		}
		if fh.Size > maxAttachmentBytes {
			return nil, fmt.Errorf("attachment too large: %s (max %d bytes)", sanitizeFilename(fh.Filename), maxAttachmentBytes)
		}
		total += fh.Size
		if total > maxTotalUploadBytes {
			return nil, fmt.Errorf("attachments exceed total upload limit (%d bytes)", maxTotalUploadBytes)
		}

		f, err := fh.Open()
		if err != nil {
			return nil, fmt.Errorf("failed to read attachment")
		}
		bs, rerr := io.ReadAll(io.LimitReader(f, maxAttachmentBytes+1))
		_ = f.Close()
		if rerr != nil {
			return nil, fmt.Errorf("failed to read attachment")
		}
		if int64(len(bs)) > maxAttachmentBytes {
			return nil, fmt.Errorf("attachment too large: %s (max %d bytes)", sanitizeFilename(fh.Filename), maxAttachmentBytes)
		}

		ct := fh.Header.Get("Content-Type")
		if ct == "" {
			ct = http.DetectContentType(bs)
		}

		name := sanitizeFilename(fh.Filename)
		out = append(out, attachmentInput{Filename: name, ContentType: ct, Data: bs})
	}
	return out, nil
}

func sanitizeFilename(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "attachment"
	}
	name = filepath.Base(name)
	if len(name) > maxAttachmentNameLen {
		name = name[:maxAttachmentNameLen]
	}
	return name
}

// decodeReset accepts exactly one object. Reject unknown, duplicate or null
// fields instead of interpreting malformed input as a default season reset.
func decodeReset(r io.Reader) (game.SoftWipeRequest, bool) {
	var req game.SoftWipeRequest
	dec := json.NewDecoder(r)
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return req, false
	}
	seen := make(map[string]bool)
	for dec.More() {
		tok, err := dec.Token()
		key, ok := tok.(string)
		if err != nil || !ok || seen[key] {
			return req, false
		}
		seen[key] = true
		value, err := dec.Token()
		if err != nil {
			return req, false
		}
		switch key {
		case "season_name":
			name, ok := value.(string)
			if !ok || len(name) > 80 || strings.IndexFunc(name, unicode.IsControl) >= 0 {
				return req, false
			}
			req.SeasonName = strings.TrimSpace(name)
		case "reset_corps":
			reset, ok := value.(bool)
			if !ok {
				return req, false
			}
			req.ResetCorps = reset
		default:
			return req, false
		}
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return req, false
	}
	if _, err := dec.Token(); err != io.EOF {
		return req, false
	}
	return req, true
}

func (s *Server) handleAdminSoftWipe(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.AdminSecret == "" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	secret := r.Header.Get("X-Admin-Secret")
	if subtle.ConstantTimeCompare([]byte(secret), []byte(s.Cfg.AdminSecret)) != 1 {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if mode := strings.TrimSpace(os.Getenv("SEASON_MODE")); mode != "" && !strings.EqualFold(mode, "casual") {
		writeError(w, http.StatusForbidden, "soft wipe is available only for casual seasons")
		return
	}
	ctx := r.Context()
	session, ok := ctx.Value(ctxSession).(auth.Session)
	uid, authenticated := userIDFrom(ctx)
	if !authenticated || !ok || !session.IsAdmin || session.MustChangePassword {
		writeError(w, http.StatusForbidden, "administrator access required")
		return
	}
	req, ok := decodeReset(http.MaxBytesReader(w, r.Body, 4096))
	if !ok {
		writeError(w, http.StatusBadRequest, "supply one JSON object with an optional season_name (up to 80 bytes) and reset_corps boolean")
		return
	}
	req.ActorUserID = uid
	req.SessionVersion = session.Version
	res, err := game.SoftWipe(ctx, s.Pool, req)
	if errors.Is(err, game.ErrResetForbidden) {
		writeError(w, http.StatusForbidden, "administrator access required")
		return
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, "db error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "result": res})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]any{"ok": false, "error": msg})
}
