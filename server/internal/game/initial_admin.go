package game

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"sovereignconquest/internal/auth"
	"sovereignconquest/internal/util"
)

type InitialAdminResult struct {
	Created       bool
	Promoted      bool
	PasswordReset bool
	Username      string
}

type initialAdminPlan int

const (
	planCreateNew initialAdminPlan = iota
	planEnsureExistingAdmin
	planNoopExistingNonAdmin
	planPromoteExisting
)

func decideInitialAdminPlan(userFound bool, existingIsAdmin bool, anyAdminsExist bool) initialAdminPlan {
	if !userFound {
		if anyAdminsExist {
			// An administrator may have renamed the bootstrap account.
			return planNoopExistingNonAdmin
		}
		return planCreateNew
	}
	if existingIsAdmin {
		return planEnsureExistingAdmin
	}
	if anyAdminsExist {
		return planNoopExistingNonAdmin
	}
	return planPromoteExisting
}

// EnsureInitialAdmin creates (if missing) a single seeded admin account intended for
// local/dev bootstrap and server administration. The seeded account always requires
// a password change on first login.
//
// This function is safe to call on every startup.
func EnsureInitialAdmin(ctx context.Context, pool *pgxpool.Pool, username, password string) (InitialAdminResult, error) {
	uname := strings.TrimSpace(username)
	if uname == "" {
		uname = "admin"
	}
	pw := strings.TrimSpace(password)
	if pw == "" {
		return InitialAdminResult{}, fmt.Errorf("initial administrator password is required")
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return InitialAdminResult{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(7107001)"); err != nil {
		return InitialAdminResult{}, err
	}

	// Lookup whether the configured initial admin username already exists.
	var existingUserID string
	var existingIsAdmin bool
	userLookupErr := tx.QueryRow(ctx, "SELECT id, is_admin FROM users WHERE username=$1", uname).Scan(&existingUserID, &existingIsAdmin)
	userFound := userLookupErr == nil
	if userLookupErr != nil && !errors.Is(userLookupErr, pgx.ErrNoRows) {
		return InitialAdminResult{}, userLookupErr
	}

	// Determine whether any admin user exists (needed to safely decide promotion behavior).
	anyAdminsExist := false
	var ok int
	if err := tx.QueryRow(ctx, "SELECT 1 FROM users WHERE is_admin=true LIMIT 1").Scan(&ok); err == nil {
		anyAdminsExist = true
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return InitialAdminResult{}, err
	}

	plan := decideInitialAdminPlan(userFound, existingIsAdmin, anyAdminsExist)
	if plan == planNoopExistingNonAdmin {
		// Username exists but is not admin, and an admin already exists elsewhere.
		if err := tx.Commit(ctx); err != nil {
			return InitialAdminResult{}, err
		}
		return InitialAdminResult{Created: false, Username: uname}, nil
	}

	if plan == planEnsureExistingAdmin {
		// Ensure a player row exists for login.
		if err := ensurePlayerForUser(ctx, tx, existingUserID); err != nil {
			return InitialAdminResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return InitialAdminResult{}, err
		}
		return InitialAdminResult{Created: false, Username: uname}, nil
	}

	if plan == planPromoteExisting {
		// Recovery path: if no admins exist, promote the configured username to admin and
		// reset its password to the configured initial password.
		//
		// This prevents an "admin" username collision from permanently blocking bootstrap.
		hash, err := auth.HashPassword(pw)
		if err != nil {
			return InitialAdminResult{}, err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE users
			SET is_admin=true,
				must_change_password=true,
				password_hash=$2,
				password_changed_at=now(),
				session_version=session_version+1,
				account_revision=account_revision+1
			WHERE id=$1
		`, existingUserID, hash); err != nil {
			return InitialAdminResult{}, err
		}
		if err := ensurePlayerForUser(ctx, tx, existingUserID); err != nil {
			return InitialAdminResult{}, err
		}
		var pid string
		if err := tx.QueryRow(ctx, "SELECT id FROM players WHERE user_id=$1", existingUserID).Scan(&pid); err != nil {
			return InitialAdminResult{}, err
		}
		if err := InsertLog(ctx, tx, pid, "SYSTEM", "Initial admin bootstrap: account promoted to admin; password reset required."); err != nil {
			return InitialAdminResult{}, err
		}
		if err := tx.Commit(ctx); err != nil {
			return InitialAdminResult{}, err
		}
		return InitialAdminResult{Created: false, Promoted: true, PasswordReset: true, Username: uname}, nil
	}

	userID, err := util.NewID()
	if err != nil {
		return InitialAdminResult{}, err
	}
	playerID, err := util.NewID()
	if err != nil {
		return InitialAdminResult{}, err
	}
	hash, err := auth.HashPassword(pw)
	if err != nil {
		return InitialAdminResult{}, err
	}

	// Create the admin user.
	if _, err := tx.Exec(ctx, `
		INSERT INTO users(id, username, password_hash, is_admin, must_change_password)
		VALUES ($1,$2,$3,true,true)
	`, userID, uname, hash); err != nil {
		return InitialAdminResult{}, err
	}

	if err := CreateStarterPlayer(ctx, tx, playerID, userID, true); err != nil {
		return InitialAdminResult{}, err
	}
	if err := InsertLog(ctx, tx, playerID, "SYSTEM", "Initial admin account created. You must change the default password before playing."); err != nil {
		return InitialAdminResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return InitialAdminResult{}, err
	}

	return InitialAdminResult{Created: true, Username: uname}, nil
}

func ensurePlayerForUser(ctx context.Context, tx pgx.Tx, userID string) error {
	var pid string
	err := tx.QueryRow(ctx, "SELECT id FROM players WHERE user_id=$1", userID).Scan(&pid)
	if err == nil {
		return nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return err
	}

	playerID, err := util.NewID()
	if err != nil {
		return err
	}
	return CreateStarterPlayer(ctx, tx, playerID, userID, true)
}
