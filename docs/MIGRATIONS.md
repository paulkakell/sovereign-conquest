# Database upgrades and season resets through 01.10.01

The shared version in 01.10.01, the pilot guide in 01.10.00 and the database
packaging change in 01.09.01 all use the 01.09.00 schema. Installations on
these versions have no new migration to apply. See the
[upgrade instructions](CONFIGURATION.md#upgrading-to-011001) and
[rollback procedure](CONFIGURATION.md#rollback).
The preflight and migration details below cover earlier schemas.

## Upgrade a populated universe

1. Schedule a maintenance window. Close player access and stop all API workers. Record the previous release, image digest, active settings, and backup time. Keep the original volume intact.
2. Create and test a PostgreSQL backup. Rehearse the upgrade against an isolated restore before upgrading the live database. Use the same PostgreSQL major version and a dedicated game schema. The API database role needs permission to create and alter its own objects.
3. Review the preflight queries below. Resolve ambiguous ownership or invalid records with the game administrator. Save a copy of the planet title report.
4. Start one new API instance. Startup applies all outstanding migrations in a transaction. Any failed statement rolls back that entire migration batch. Follow the startup error before retrying. Never edit a checksum to bypass a mismatch.
5. Check readiness, version, sign-in, opening balances and protected spawn. Compare the planet mapping with your preflight report. Confirm the game and database backups remain accessible. Start additional workers with matching settings and reopen access.

For a local Compose database, create a custom-format backup using the database service's PostgreSQL client. Configure a separate libpq service named `sc_upgrade_trial` on a trusted test host with an empty disposable database and appropriate restore privileges. Use a restricted password file or secret manager for that connection. The last command runs on that test host.

```bash
set -eu
umask 077
docker compose exec -T db sh -c 'export PGHOST=127.0.0.1 PGUSER="$POSTGRES_USER" PGDATABASE="$POSTGRES_DB" PGPASSWORD="$POSTGRES_PASSWORD" && exec pg_dump --no-password -Fc' > sc-before-011001.dump
pg_restore --dbname=service=sc_upgrade_trial --no-owner --no-acl --exit-on-error --single-transaction sc-before-011001.dump
```

Run the new API against the trial database on an isolated network. Do not change a live Compose project's database name for rehearsal. Restrict access to backups because they contain game messages, account records and password hashes.

### Preflight queries on 01.07.01

Expect exactly one active season. Review all duplicate accounts and invalid asset values. The title query lists personal and corporate co-ownership. Such planets become corporate, with the previous player preserved as founder.

```sql
SELECT id, name FROM seasons WHERE active;
SELECT user_id, count(*) FROM players GROUP BY user_id HAVING count(*) > 1;
SELECT id FROM players WHERE credits < 0 OR turns > turns_max
   OR LEAST(turns,cargo_ore,cargo_organics,cargo_equipment) < 0
   OR cargo_ore::bigint + cargo_organics + cargo_equipment > cargo_max
   OR ship_type NOT IN ('SCOUT','TRADER','FREIGHTER','INTERCEPTOR')
   OR ship_cargo_upgrades NOT BETWEEN 0 AND 20 OR ship_turn_upgrades NOT BETWEEN 0 AND 10;
SELECT id FROM corporations WHERE credits < 0;
SELECT corp_id, player_id, role FROM corp_members WHERE role NOT IN ('LEADER','OFFICER','MEMBER');
SELECT corp_id, count(*) FROM corp_members WHERE role='LEADER' GROUP BY corp_id HAVING count(*) > 1;
SELECT id, sector_id, owner_player_id, owner_corp_id FROM planets
WHERE owner_player_id IS NOT NULL AND owner_corp_id IS NOT NULL ORDER BY id;
```

### Migration contracts

The API serializes migration attempts with a PostgreSQL transaction advisory lock. Version 000 includes the legacy season preflight, schema, and account backfill. Subsequent steps come from embedded, consecutively numbered SQL files in [the migrations directory](../server/internal/schema/migrations). Future changes append a new file. Deployed migrations must remain unchanged.

| Step | Effect |
| --- | --- |
| 001 | Validate legacy records, enforce one pilot per user and one active season, and track universe completion |
| 002 | Add command receipts, structured events, opening balances, journal triggers and reconciliation views |
| 003 | Capture title decisions, normalize planet ownership and enable recruitment and role controls |
| 004 | Record turn rules and private intelligence observations and shares |
| 005 | Record scheduler health, retry seeds and completed work |

The history records script names, SHA-256 checksums and catalog metadata. Missing steps, modifications and unknown future versions block startup. A restart checks recorded columns, types, nullability, index presence and trigger state. Extra objects can coexist. The legacy account and scheduler additions support reapplication after a 01.07 rollback. Keep the history intact and investigate unexpected drift before restoring missing data.

### Verification after upgrade

```sql
SELECT version, name, checksum, applied_at FROM schema_migrations ORDER BY version;
SELECT * FROM universe_generation;
SELECT * FROM planet_title_mappings ORDER BY planet_id;
SELECT count(*) FROM economic_discrepancies;
SELECT name, next_due_at FROM scheduled_jobs ORDER BY name;
```

Expect zero discrepancies. A newly generated map commits its sectors, warps, markets, planets and completion marker together. Retrying after a transaction failure starts from the prior intact state. Legacy maps must have a bidirectional ring, ports and planets. Their original seed remains unknown. A missing graph segment or incomplete legacy map requires review and restoration. Startup never erases or expands a populated universe when the configured seed or size changes.

## Casual reset API

A season reset is destructive. Back up the database and stop player access first. Only a current administrator who has changed the initial password can use `POST /api/admin/soft_wipe`. It requires both a bearer token and the separately configured `X-Admin-Secret`. An empty `ADMIN_SECRET` disables it. `SEASON_MODE=casual` is the default. Competitive and unknown modes reject legacy resets.

```http
POST /api/admin/soft_wipe HTTP/1.1
Authorization: Bearer <administrator token>
X-Admin-Secret: <configured administrative secret>
Content-Type: application/json

{"season_name":"Winter pilot","reset_corps":false}
```

Send a single JSON object of at most 4096 bytes. Both fields are optional. The season name may contain up to 80 bytes without controls. Omitted or blank names use an automatic season label. The default `reset_corps=false` keeps corporations, recruitment policies and members with empty treasuries. Explicit `true` removes corporations and memberships. Both modes clear pending requests and corporation chat.

Every pilot starts with a SCOUT, 1,000 credits, zero XP, level one, no upgrades or cargo, and the configured base turn capacity. The starting sector must have Protectorate patrols, a port and an exit. The reset clears old discoveries, sector intel, game logs, active events, deployments, planet titles, stockpiles and citadels. It repopulates starter discoveries and resets market stock. Account restrictions, direct messages, economic records and audit history survive. The audit records the actor, previous and new season IDs, name, reset options, starter sector and player count. Any failed audit or data update cancels the reset.

A reset request starts a new season every time. After a lost response, inspect the following record before deciding whether to retry.

```sql
SELECT actor_user_id, details, created_at FROM admin_audit_log
WHERE action='season_reset' ORDER BY id DESC LIMIT 1;
```

## Recovery

For a return from 01.10.01 to 01.10.00, keep the current database so pilots retain their progress. Follow the [image rollback procedure](CONFIGURATION.md#rollback).

A failed migration leaves the previous schema and balances intact. If a schema migration committed and the earlier release is required, stop the new workers and restore the tested pre-upgrade backup to a separate database. Restore the previous configuration and pinned image, check the version and game state, then switch traffic. Keep the new database for reconciliation. A backup restore loses later progress unless separately recovered. An image downgrade alone cannot undo title changes, a season reset or new permissions.
