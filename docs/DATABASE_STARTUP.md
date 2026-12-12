# Database startup and recovery

Since 01.09.01, the game has shipped `entrypoint.sh`, `check.sh` and `reconcile.sh` in
[the PostgreSQL 16 image](../docker/db/Dockerfile). The bundled database
checks the configured credentials on every start, including existing volumes.
The only required database mount is the data directory.

## Upgrade an existing Dockhand stack

A log entry saying `bash: /opt/sc-db/entrypoint.sh: No such file or directory`
means PostgreSQL cannot start the wrapper. A bind mount can hide the packaged
files even when Docker successfully pulls the new image. Updating the game
image alone leaves the database container unchanged.

1. Close access and stop all API workers. Record the stack name, old images,
   network names and current data mount. Keep a tested backup and a protected
   copy of the existing settings. If the database cannot start, preserve a
   snapshot of the stopped cluster before making changes.
2. In the current stack, use the two image settings below. Update any older
   environment overrides. If the Compose file still specifies
   `image: postgres:16-alpine` literally, change the `db.image` line too.
   See [root Compose](../docker-compose.yml) and the
   [bind example](../deploy/docker-compose.bind.yml) for the variable syntax.
3. Remove the old `db.entrypoint` and `db.command` overrides. Remove any
   mount or inline config targeting `/opt/sc-db` or the individual scripts.
   Keep the existing health check and the API's `service_healthy` dependency.
4. Preserve the source of `/var/lib/postgresql/data`. Keep the same Compose
   project for `db_data` or the original bind path, such as
   `/dockershare/containers/conquest/db`. Verify the directory holds the
   intended cluster before redeploying. Preserve custom networks, database
   name and role. Do not start two PostgreSQL servers against one directory.
5. If the website uses host port 3001 and Dockhand uses 3000, set
   `WEB_PORT=5000` if free. Keep `API_PORT` distinct on the root profile.
   Save and redeploy both services, pulling the new images.
6. Look for `credentials_verified` in the database log. Wait for a healthy
   `db` and a running `api`, then verify the version and saved game before
   reopening access. A stack restart alone keeps the old container settings.

```dotenv
SC_IMAGE=ghcr.io/paulkakell/sovereign-conquest:01.10.01
SC_DB_IMAGE=ghcr.io/paulkakell/sovereign-conquest:db-01.10.01
```

For a game bound to loopback port 5000, run these checks on the Docker host.

```bash
curl -fsS http://127.0.0.1:5000/api/readyz
curl -fsS http://127.0.0.1:5000/api/version
```

## Production and application migrations

The following credential reconciliation steps apply to the bundled `db`
service only. The [production overlay](CONFIGURATION.md#required-production-settings)
uses an existing TLS PostgreSQL server and a read-only CA certificate. It
starts only the API. Manage credentials and backups on the external server.
The API refuses plaintext, invalid CA and hostname mismatches in this mode.

Both local and hosted databases run [ordered application migrations](MIGRATIONS.md)
at API startup. Start one updated worker with all previous workers stopped.
Keep a verified pre-upgrade backup. Investigate any rejected schema, invalid
balances or incomplete universe before allowing play. Check migration history
and converted planet titles with a trusted operator connection.

```sql
SELECT version, name, applied_at FROM schema_migrations ORDER BY version;
SELECT sector_id, prior_player_id, prior_corp_id, decision
FROM planet_title_mappings ORDER BY sector_id;
```

Verify the restored backup and prior image if a downgrade is necessary.
See [release recovery](CONFIGURATION.md#rollback) before reverting.
Credential recovery does not reverse application changes.

## Startup behavior

1. Validate the database name, role name, and nonempty password.
2. Initialize a fresh volume with the official PostgreSQL helpers. Existing
   `/docker-entrypoint-initdb.d` hooks still run once on an empty volume.
3. Read the cluster's original administrator name with PostgreSQL stopped. This
   supports volumes initialized with a different or renamed `POSTGRES_USER`.
   A disabled bootstrap login is enabled only when it is the configured login
   being repaired. An unrelated disabled administrator causes a clear failure.
4. Start a temporary server accessible through a private Unix socket and
   loopback TCP. Require SCRAM password authentication for the check.
5. Connect to `POSTGRES_DB` using `POSTGRES_USER` and `POSTGRES_PASSWORD` and run
   `SELECT 1`. If it succeeds, leave the role and database untouched.
6. Otherwise create the missing login or database, set the configured password,
   enable login, clear password expiry, and grant database connection permission.
   Recheck the credentials, then stop the temporary server.
7. Start PostgreSQL with a runtime HBA wrapper requiring SCRAM on IPv4 loopback
   before including the original HBA file. The persistent file is not rewritten,
   and its relative includes still work. The Compose health check requires the completion
   marker and a successful authenticated query. The API waits for database health.

The scripts never drop databases, tables, or roles. New roles created on existing
volumes are ordinary logins; new databases are owned by the configured role.
The official image still creates its initial bootstrap role as a superuser.
Existing ownership and role privileges are retained. Renaming the configured
login does not transfer existing schema/table ownership; plan that separately
when changing the application identity on a populated database. Changing only
the password preserves all existing application privileges and data.

## Settings and examples

| Setting | Required | Example and behavior |
| --- | --- | --- |
| `POSTGRES_USER` | Yes | `sovereign`; missing role is created |
| `POSTGRES_PASSWORD` | Yes | A unique secret; replaces a mismatched/expired password |
| `POSTGRES_DB` | Yes | `sovereign_conquest`; missing database is created |
| `SC_IMAGE` | Optional | Pin the game and API image |
| `SC_DB_IMAGE` | Optional | Pin the matching database image or its verified digest |

Names must contain 1 to 63 UTF-8 bytes and cannot contain tabs or newlines.
`template0`, `template1`, empty passwords, and explicitly configured host `trust`
authentication are rejected. Password punctuation is supported. Single-quote
`.env` values containing `$` to prevent Compose interpolation, following Compose
quoting rules. Avoid printing `docker compose config` output because it contains
resolved secrets; use `docker compose config --quiet` to validate it.

Fresh deployment:

```bash
cp .env.example .env
# Replace the placeholder credentials and application secrets.
docker compose config --quiet
docker compose pull
docker compose up -d --wait
```

Password rotation or repair of an existing volume:

```bash
# Back up PostgreSQL and retain the previous .env securely.
# Edit POSTGRES_PASSWORD in .env, then recreate both services.
docker compose config --quiet
docker compose up -d --force-recreate --wait db api
docker compose logs --tail=50 db
```

`docker compose restart` does not reread an edited `.env`. Use `up` with recreation
after changing values. Changing `POSTGRES_DB` creates a separate empty database
and leaves the old database intact; it does not rename or copy the game universe.
To recover a missing database, use the intended database name and the same command.
Never use `docker compose down -v` for credential recovery; it deletes the volume.

## Security and failure handling

The temporary administrator socket sits in a mode-0700 directory owned by the
PostgreSQL OS user. It accepts local trust only inside that directory; loopback
TCP uses SCRAM, and no temporary listener binds the container's network interface.
Passwords enter SQL through psql environment variables and quoted literals, never
shell-generated SQL or command arguments. Role/database names use quoted SQL
identifiers. Reconciliation does not grant superuser, create-role, or create-db.

Structured events include `checking_credentials`, `reconciling_database_and_role`,
`credentials_verified`, and failure identifiers. They contain no credentials.
Temporary PostgreSQL and SQL error output is private and removed on normal exit.
Do not enable shell tracing around these scripts or secret-bearing commands.

Broken volumes, denied connections, unsupported authentication configuration,
or unsuccessful repair stop startup without marking the database healthy. Take
a backup and investigate the reported event; the wrapper does not remove lock
files, disable database protections, or delete data to force recovery. Custom
PostgreSQL ports/listener overrides are outside this Compose profile, which uses
5432. Local TCP connections must supply a valid SCRAM password, including health
checks. Other persistent HBA settings are retained; legacy trust rules for remote
clients should be replaced with password authentication by the operator. The
resolved HBA path must be absolute without double quotes or line breaks.

## Rollback

For an image downgrade, follow the [rollback instructions](CONFIGURATION.md#rollback).
Keep a backup and the prior environment values before changing credentials.
To undo a password rotation, restore the prior `.env` and run the recreation
command above with the packaged database image. This restores the credential
without replacing the data. Then restore the prior Compose file and application
image if required. Rolling back only the application image does not undo a role
password change. Newly created databases/roles remain; remove them only after
confirming they are unused. Existing database and table ownership is unchanged.

## Regression tests

```bash
python3 scripts/test-db-startup.py
shellcheck docker/db/*.sh
```

The suite builds the database image locally unless `SC_DB_IMAGE` names a
preloaded candidate. It uses disposable, uniquely named volumes and no host network
ports. It covers fresh initialization, legacy volumes, idempotency, rotation and
credential rollback, missing databases/roles, a renamed bootstrap administrator,
disabled/expired logins, quoted input, legacy trust, unsuccessful repair,
invalid configuration, readiness checks, and abrupt restart. It never uses a
deployment's `db_data` volume.

Official behavior references: [PostgreSQL image initialization](https://hub.docker.com/_/postgres),
[single-user mode](https://www.postgresql.org/docs/16/app-postgres.html), and
[psql quoting and environment variables](https://www.postgresql.org/docs/16/app-psql.html).
