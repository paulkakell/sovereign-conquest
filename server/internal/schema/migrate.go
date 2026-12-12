package schema

import (
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io/fs"
	"path"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrations embed.FS

// Serialize fresh installs and upgrades across replicas. Both the DDL and
// migration ledger roll back on failure, including the legacy prerequisite.
func lockedSchema(ctx context.Context, pool *pgxpool.Pool, run func(pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(77252005)"); err != nil {
			return err
		}
		return run(tx)
	})
}

type migration struct {
	name, sql string
}

func steps(files fs.FS) ([]migration, error) {
	// Freeze the legacy entry once deployed. Add changes as new SQL files.
	list := []migration{{"000_legacy", seasonPreflightDDL + ddl + userManagementDDL}}
	names, err := fs.Glob(files, "migrations/*.sql")
	if err != nil {
		return nil, err
	}
	for i, file := range names {
		name := path.Base(file)
		if !strings.HasPrefix(name, fmt.Sprintf("%03d_", i+1)) {
			return nil, fmt.Errorf("unexpected migration %s, expected sequence %03d", name, i+1)
		}
		sql, err := fs.ReadFile(files, file)
		if err != nil {
			return nil, err
		}
		list = append(list, migration{name, string(sql)})
	}
	return list, nil
}

// Verify the column contracts, indexes and enabled triggers recorded at
// migration time. In particular, a lost journal trigger must block startup
// before it can allow unaccounted writes. Extra objects can coexist.
const catalogSQL = `
	WITH relations AS (
		SELECT oid,relname FROM pg_catalog.pg_class
		WHERE relnamespace=current_schema()::regnamespace AND relkind IN ('r','v')
	), contracts AS (
		SELECT 'column:' || c.relname || '.' || a.attname AS name,
		       jsonb_build_array(format_type(a.atttypid,a.atttypmod),a.attnotnull) AS definition
		FROM relations c JOIN pg_catalog.pg_attribute a ON c.oid=a.attrelid
		WHERE a.attnum>0 AND NOT a.attisdropped
		UNION ALL
		SELECT 'trigger:' || c.relname || '.' || t.tgname,
		       jsonb_build_array(t.tgenabled,t.tgfoid::regproc::text)
		FROM relations c JOIN pg_catalog.pg_trigger t ON t.tgrelid=c.oid
		WHERE NOT t.tgisinternal
		UNION ALL
		SELECT 'index:' || c.relname || '.' || i.indexrelid::regclass::text,
		       jsonb_build_array(i.indisunique,i.indisvalid)
		FROM relations c JOIN pg_catalog.pg_index i ON i.indrelid=c.oid
	)
	SELECT COALESCE(jsonb_object_agg(name,definition),'{}'::jsonb) FROM contracts`

func verifyCatalog(ctx context.Context, tx pgx.Tx, version int) error {
	const check = "SELECT catalog <@ (" + catalogSQL + ") FROM schema_migrations WHERE version=$1"
	var intact bool
	if err := tx.QueryRow(ctx, check, version).Scan(&intact); err != nil {
		return err
	}
	if intact {
		return nil
	}
	// Support the 01.07 additive rollback and re-upgrade path without
	// replaying opening balances or any other one-time migration.
	if _, err := tx.Exec(ctx, scheduleDDL+userManagementDDL); err != nil {
		return err
	}
	if err := tx.QueryRow(ctx, check, version).Scan(&intact); err != nil {
		return err
	}
	if !intact {
		return fmt.Errorf("schema drift after version %d: restore missing or altered objects before upgrade", version)
	}
	return nil
}

func migrate(ctx context.Context, tx pgx.Tx, files fs.FS) error {
	list, err := steps(files)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version integer PRIMARY KEY,
			name text NOT NULL UNIQUE,
			checksum text NOT NULL,
			catalog jsonb NOT NULL,
			applied_at timestamptz NOT NULL DEFAULT now()
		)`); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, "SELECT version, name, checksum FROM schema_migrations ORDER BY version")
	if err != nil {
		return err
	}
	defer rows.Close()
	applied := 0
	for rows.Next() {
		var version int
		var name, checksum string
		if err := rows.Scan(&version, &name, &checksum); err != nil {
			return err
		}
		if version != applied || version >= len(list) || name != list[version].name ||
			checksum != fmt.Sprintf("%x", sha256.Sum256([]byte(list[version].sql))) {
			return fmt.Errorf("schema migration history drift at version %d: verify deployed version and backup", version)
		}
		applied++
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if applied > 0 {
		if err := verifyCatalog(ctx, tx, applied-1); err != nil {
			return err
		}
	}
	for version := applied; version < len(list); version++ {
		item := list[version]
		if _, err := tx.Exec(ctx, item.sql); err != nil {
			return fmt.Errorf("apply migration %s: %w", item.name, err)
		}
		if _, err := tx.Exec(ctx, "INSERT INTO schema_migrations(version,name,checksum,catalog) VALUES ($1,$2,$3,("+catalogSQL+"))",
			version, item.name, fmt.Sprintf("%x", sha256.Sum256([]byte(item.sql)))); err != nil {
			return fmt.Errorf("record migration %s: %w", item.name, err)
		}
	}
	return nil
}
