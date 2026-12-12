package game

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
)

func corpDenied(code, message string) (phase2Result, error) {
	return phase2Result{ErrorCode: code, Message: message}, nil
}

// Every membership change uses the same corporation row as the treasury
// and planet actions. After waiting, check permissions in a new statement.
// The player's own row is already locked by the command engine.
const memberCorpQuery = `
	SELECT c.id FROM corporations c JOIN corp_members m ON m.corp_id=c.id
	WHERE m.player_id=$1 `

func lockPlayerCorp(ctx context.Context, tx pgx.Tx, p *Player) error {
	return refreshMembership(ctx, tx, p, tx.QueryRow(ctx, memberCorpQuery+"FOR NO KEY UPDATE OF c", p.ID))
}

func lockPlayerCorpRead(ctx context.Context, tx pgx.Tx, p *Player) error {
	return refreshMembership(ctx, tx, p, tx.QueryRow(ctx, memberCorpQuery+"FOR SHARE OF c", p.ID))
}

func refreshMembership(ctx context.Context, tx pgx.Tx, p *Player, row pgx.Row) error {
	var id string
	err := row.Scan(&id)
	if err == nil {
		err = tx.QueryRow(ctx, `
			SELECT c.id, c.name, c.credits, m.role FROM corporations c
			JOIN corp_members m ON m.corp_id=c.id
			WHERE c.id=$1 AND m.player_id=$2`, id, p.ID).
			Scan(&p.CorpID, &p.CorpName, &p.CorpCredits, &p.CorpRole)
	}
	if err == pgx.ErrNoRows {
		p.CorpID, p.CorpName, p.CorpRole, p.CorpCredits = "", "", "", 0
		return nil
	}
	return err
}

func auditCorp(ctx context.Context, tx pgx.Tx, actor Player, corp, action, subject, detail string) error {
	tag, err := tx.Exec(ctx, `
		INSERT INTO corp_audit(season_id,actor_player_id,corp_id,action,subject,detail)
		VALUES ($1,$2,$3,$4,$5,$6)`, actor.SeasonID, actor.ID, corp, action, subject, detail)
	if err == nil && tag.RowsAffected() != 1 {
		return fmt.Errorf("corporation audit entry was not recorded")
	}
	return err
}

func corpChanged(ctx context.Context, tx pgx.Tx, p Player, corp, action, subject, message string) (phase2Result, error) {
	if err := auditCorp(ctx, tx, p, corp, action, subject, message); err != nil {
		return phase2Result{}, err
	}
	return phase2Result{OK: true, Message: message, Logs: []logToInsert{{kind: "ACTION", msg: message}}}, nil
}

func corpDirectory(ctx context.Context, tx pgx.Tx, p Player, action string, page int) (phase2Result, error) {
	if page < 0 || page > 1000000 {
		return corpDenied("INVALID_ARGS", "Use a positive page number.")
	}
	if page == 0 {
		page = 1
	}
	offset := (page - 1) * 100
	var rows pgx.Rows
	var err error
	switch action {
	case "INVITES":
		rows, err = tx.Query(ctx, `
			SELECT c.name, r.kind FROM corp_requests r JOIN corporations c ON c.id=r.corp_id
			WHERE r.player_id=$1 ORDER BY c.name,r.kind LIMIT 101 OFFSET $2`, p.ID, offset)
	case "PENDING":
		if p.CorpRole != "LEADER" {
			return corpDenied("FORBIDDEN", "Only the leader can review recruitment requests.")
		}
		rows, err = tx.Query(ctx, `
			SELECT u.username, r.kind FROM corp_requests r JOIN players pl ON pl.id=r.player_id
			JOIN users u ON u.id=pl.user_id WHERE r.corp_id=$1
			ORDER BY u.username, r.kind LIMIT 101 OFFSET $2`, p.CorpID, offset)
	case "ROSTER":
		if p.CorpID == "" {
			return corpDenied("NOT_IN_CORP", "Join a corporation before requesting its roster.")
		}
		rows, err = tx.Query(ctx, `
			SELECT u.username,m.role FROM corp_members m JOIN players pl ON pl.id=m.player_id
			JOIN users u ON u.id=pl.user_id WHERE m.corp_id=$1
			ORDER BY u.username LIMIT 101 OFFSET $2`, p.CorpID, offset)
	default:
		return corpDenied("UNKNOWN_SUBCOMMAND", "Unknown corporation directory.")
	}
	if err != nil {
		return phase2Result{}, err
	}
	defer rows.Close()
	lines := []string{fmt.Sprintf("%s (page %d)", action, page)}
	for rows.Next() {
		var name, role string
		if err := rows.Scan(&name, &role); err != nil {
			return phase2Result{}, err
		}
		if len(lines) == 101 {
			lines = append(lines, fmt.Sprintf("More entries available. Use CORP %s %d.", action, page+1))
			break
		}
		lines = append(lines, fmt.Sprintf("%q  %s", name, role))
	}
	if err := rows.Err(); err != nil {
		return phase2Result{}, err
	}
	if len(lines) == 1 {
		lines = append(lines, "No entries.")
	}
	return phase2Result{OK: true, Message: strings.Join(lines, "\n")}, nil
}

func saveCorpRequest(ctx context.Context, tx pgx.Tx, p Player, corp, target, kind string) (phase2Result, error) {
	res, err := tx.Exec(ctx, `
		INSERT INTO corp_requests(corp_id,player_id,kind)
		VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, corp, target, kind)
	if err != nil {
		return phase2Result{}, err
	}
	if res.RowsAffected() == 0 {
		return corpDenied("ALREADY_PENDING", "That request is already pending.")
	}
	msg := "Invitation issued. The player can accept with CORP JOIN " + p.CorpName + "."
	if kind == "APPLICATION" {
		msg = "Application submitted. Use CORP INVITES to check pending requests."
	}
	return corpChanged(ctx, tx, p, corp, kind, target, msg)
}

func cancelCorpRequest(ctx context.Context, tx pgx.Tx, p Player, name string) (phase2Result, error) {
	var id string
	err := tx.QueryRow(ctx, "SELECT id FROM corporations WHERE lower(name)=lower($1) FOR NO KEY UPDATE", name).Scan(&id)
	if err == pgx.ErrNoRows {
		return corpDenied("NOT_FOUND", "Corporation not found.")
	}
	if err != nil {
		return phase2Result{}, err
	}
	res, err := tx.Exec(ctx, "DELETE FROM corp_requests WHERE player_id=$1 AND corp_id=$2", p.ID, id)
	if err != nil {
		return phase2Result{}, err
	}
	if res.RowsAffected() == 0 {
		return corpDenied("NOT_FOUND", "You have no pending requests there.")
	}
	return corpChanged(ctx, tx, p, id, "CANCEL", p.ID, "Pending recruitment requests canceled.")
}

func corpManage(ctx context.Context, tx pgx.Tx, p *Player, cmd CommandRequest) (phase2Result, error) {
	if p.CorpID == "" || p.CorpRole != "LEADER" {
		return corpDenied("FORBIDDEN", "Only the corporation leader can manage membership and roles.")
	}
	if cmd.Action == "POLICY" {
		policy := strings.ToUpper(cmd.Name)
		switch policy {
		case "OPEN", "APPLICATION", "INVITE":
		default:
			return corpDenied("INVALID_ARGS", "Use CORP POLICY OPEN, APPLICATION or INVITE.")
		}
		res, err := tx.Exec(ctx, "UPDATE corporations SET recruitment=$2 WHERE id=$1 AND recruitment<>$2", p.CorpID, policy)
		if err != nil {
			return phase2Result{}, err
		}
		if res.RowsAffected() == 0 {
			return corpDenied("UNCHANGED", "This policy is already in effect.")
		}
		if _, err := tx.Exec(ctx, "DELETE FROM corp_requests WHERE corp_id=$1", p.CorpID); err != nil {
			return phase2Result{}, err
		}
		return corpChanged(ctx, tx, *p, p.CorpID, "POLICY", p.CorpID, "Recruitment set to "+policy+". Pending requests cleared.")
	}

	// Match the same exact, case-sensitive usernames as login. Serialize
	// admissions against self-service joining without a circular lock wait.
	var target string
	var err error
	if cmd.Action == "INVITE" || cmd.Action == "ACCEPT" {
		err = tx.QueryRow(ctx, `
			SELECT pl.id FROM players pl JOIN users u ON u.id=pl.user_id
			WHERE u.username=$1 AND pl.season_id=$2
			FOR NO KEY UPDATE OF pl SKIP LOCKED`, cmd.Name, p.SeasonID).Scan(&target)
		if err == pgx.ErrNoRows {
			return corpDenied("UNAVAILABLE", "Player unavailable. Verify the username and retry.")
		}
		if err != nil {
			return phase2Result{}, err
		}
		var member bool
		if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM corp_members WHERE player_id=$1)", target).Scan(&member); err != nil {
			return phase2Result{}, err
		}
		if member {
			return corpDenied("ALREADY_IN_CORP", "That player already belongs to a corporation.")
		}
	} else {
		target, err = LookupPlayerIDByUsername(ctx, tx, cmd.Name)
		if err == ErrNotFound {
			return corpDenied("NOT_FOUND", "Player not found.")
		}
		if err != nil {
			return phase2Result{}, err
		}
	}
	if target == p.ID {
		return corpDenied("FORBIDDEN", "You cannot target yourself. Use CORP LEAVE or appoint a successor.")
	}
	var message string
	switch cmd.Action {
	case "INVITE":
		return saveCorpRequest(ctx, tx, *p, p.CorpID, target, "INVITE")
	case "ACCEPT", "REJECT", "REVOKE":
		kind := "APPLICATION"
		if cmd.Action == "REVOKE" {
			kind = "INVITE"
		}
		res, err := tx.Exec(ctx, "DELETE FROM corp_requests WHERE corp_id=$1 AND player_id=$2 AND kind=$3", p.CorpID, target, kind)
		if err != nil {
			return phase2Result{}, err
		}
		if res.RowsAffected() == 0 {
			return corpDenied("NOT_FOUND", "No matching pending recruitment request.")
		}
		switch cmd.Action {
		case "REJECT":
			message = "Application rejected."
		case "REVOKE":
			message = "Invitation revoked."
		case "ACCEPT":
			if _, err := tx.Exec(ctx, "INSERT INTO corp_members (corp_id,player_id,role) VALUES ($1,$2,'MEMBER')", p.CorpID, target); err != nil {
				return phase2Result{}, err
			}
			if _, err := tx.Exec(ctx, "DELETE FROM corp_requests WHERE player_id=$1", target); err != nil {
				return phase2Result{}, err
			}
			message = fmt.Sprintf("Application accepted. %q joined as MEMBER.", cmd.Name)
		}
	case "KICK", "ROLE":
		var role string
		err := tx.QueryRow(ctx, "SELECT role FROM corp_members WHERE corp_id=$1 AND player_id=$2", p.CorpID, target).Scan(&role)
		if err == pgx.ErrNoRows {
			return corpDenied("NOT_FOUND", "That player is not a member of your corporation.")
		}
		if err != nil {
			return phase2Result{}, err
		}
		if cmd.Action == "KICK" {
			if _, err := tx.Exec(ctx, "DELETE FROM corp_members WHERE corp_id=$1 AND player_id=$2", p.CorpID, target); err != nil {
				return phase2Result{}, err
			}
			message = fmt.Sprintf("Removed %q from the corporation.", cmd.Name)
			break
		}
		next := strings.ToUpper(cmd.Text)
		if next == role {
			return corpDenied("UNCHANGED", "This player already has that role.")
		}
		switch next {
		case "LEADER":
			if _, err := tx.Exec(ctx, "UPDATE corp_members SET role='OFFICER' WHERE corp_id=$1 AND player_id=$2", p.CorpID, p.ID); err != nil {
				return phase2Result{}, err
			}
			p.CorpRole = "OFFICER"
		case "OFFICER", "MEMBER":
		default:
			return corpDenied("INVALID_ARGS", "Use MEMBER, OFFICER or LEADER.")
		}
		if _, err := tx.Exec(ctx, "UPDATE corp_members SET role=$3 WHERE corp_id=$1 AND player_id=$2", p.CorpID, target, next); err != nil {
			return phase2Result{}, err
		}
		message = fmt.Sprintf("Assigned %q the role of %s.", cmd.Name, next)
	default:
		return corpDenied("UNKNOWN_SUBCOMMAND", "Unknown membership action.")
	}
	return corpChanged(ctx, tx, *p, p.CorpID, cmd.Action, target, message)
}
