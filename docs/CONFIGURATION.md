# Sovereign Conquest Configuration

This guide describes the configuration contract for version 01.10.01.

The portal and [public website](PUBLIC_SITE.md) share a release number and run
in separate Compose projects. The settings below apply to the game portal.
Reserve the apex hostname for the public website and keep the API under the
portal hostname.

Web files must remain beneath `WEB_ROOT`. Version 01.06.11 rejects escaping or
absolute symlinks, including indexes and SPA fallback pages. Safe relative links
continue to work. See [web file security and examples](WEB_FILE_SECURITY.md).

## Deployment profiles

The [root profile](../docker-compose.yml) and [bind profile](../deploy/docker-compose.bind.yml)
pull the game and PostgreSQL 16 images from GHCR. The database image includes
its startup and health scripts. Deployments need no repository checkout or
host script directory. Use the numbered tags after publication or pin each
image by its own verified digest.

Both local profiles use plaintext database transport for development and
publish loopback-only host ports. Use the [production overlay](#required-production-settings)
with an external TLS database for production.

## Image tags

One Git tag, `v01.10.01`, identifies the game, bundled database and public
website. In `ghcr.io/paulkakell/sovereign-conquest`, use `01.10.01` for the
game, `db-01.10.01` for PostgreSQL and `site-01.10.01` for the website.
The prefixes select images. All three use the number in [VERSION](../VERSION).

| Game tag | Database tag | Purpose |
|---|---|---|
| `01.10.01` | `db-01.10.01` | Matching release images |
| `main` | `db-main` | Moving images for the default branch |
| `sha-<first-12-commit-characters>` | `db-sha-<first-12-commit-characters>` | Initial images for that release commit |

The game publisher waits for CI, Build Validation, Database Startup and
Public site on the current main commit for a numbered release. The API tests cover a protected spawn and a successful
SCAN with the expected change in turns and XP. Database tests exercise
the bundled image with fresh and existing data.

The publisher checks each candidate against its registry manifest, promotes
it by digest, verifies its aliases and attests provenance. Candidate tags
append `-<run-id>-<attempt>` to the corresponding commit tag. Scheduled
refreshes update the moving tags. Retries preserve numbered and commit tags.
Before finalizing the release, the release script checks the game, database
and public site tests and published images for the same commit. Verify
the previous Git tag `v01.10.00` and retain the previous website image
`site-01.01.00` for rollback.

Scans include unfixed findings. The [image policy](../scripts/container-security-check.py)
rejects high and critical vulnerabilities and every CVE listed in the
[01.06.06 security review](SECURITY_REVIEW_01.06.06.md), regardless of severity.

## Compose image settings

| Setting | Default | Purpose |
|---|---|---|
| `SC_IMAGE` | `ghcr.io/paulkakell/sovereign-conquest:01.10.01` | Combined API and web image |
| `SC_DB_IMAGE` | `ghcr.io/paulkakell/sovereign-conquest:db-01.10.01` | Bundled PostgreSQL 16 image |
| `SC_PULL_POLICY` | `always` | Applies to both images. Use `missing` for cached releases or `never` for preloaded images |
| `WEB_PORT` | `3000` | Browser-facing host port |
| `API_PORT` | `8080` | Compatibility host port for direct API access |

Keep WEB_PORT and API_PORT distinct in the root profile. The tailored
`deploy/docker-compose.bind.yml` profile uses WEB_PORT only, defaulting to 5000,
and keeps the supplied conquest data path and networks. Because `.env.example` explicitly sets `WEB_PORT=3000`, loading that file overrides the bind-profile fallback. Set `WEB_PORT=5000` for the conquest installation. See
[Dockhand upgrade steps](DATABASE_STARTUP.md#upgrade-an-existing-dockhand-stack).

Both root-profile host ports reach port 8080 in the same combined container. The API remains available below `/api` on either port. Use free ports in 1-65535. Both are bound to `127.0.0.1`, so another computer cannot access them directly. A proxy on the Docker host can target `http://127.0.0.1:3000`; a container proxy on the tailored profile's `containers-external` network can target `http://api:8080` if that alias is unique on the shared network. Otherwise assign a stack-specific alias in an override and use it as the upstream. `127.0.0.1` inside a proxy container refers to the proxy itself.

```bash
# Standalone bind profile with the shared example copied to .env:
WEB_PORT=5000 docker compose --env-file .env -f deploy/docker-compose.bind.yml config --quiet
WEB_PORT=5000 docker compose --env-file .env -f deploy/docker-compose.bind.yml up -d
```

The tailored profile uses the existing `containers-external` network and
`/dockershare/containers/conquest/db` for PostgreSQL data. Confirm the source
directory and project name before updating. Preserve custom names and network
membership when adapting an existing stack. See [upgrade steps](#upgrading-to-011001).

The old standalone `web` service no longer exists. Operational commands should target the `api` service.

## Database startup settings

`POSTGRES_USER`, `POSTGRES_PASSWORD`, and `POSTGRES_DB` are required by Compose
and checked on every `db` startup, including existing volumes.
Missing databases/logins and mismatched passwords are
repaired before the database becomes healthy. Existing rows and ownership remain.
See [database startup](DATABASE_STARTUP.md) for examples, restrictions, failures,
and credential rollback.

The two base profiles use `DATABASE_URL=postgres://db:5432/?sslmode=disable` plus `PGUSER`,
`PGPASSWORD`, and `PGDATABASE` populated from the same Compose values. Passwords
are passed literally; no URL encoding is needed. Standalone deployments can
continue to supply their existing full `DATABASE_URL`.

## Secrets and account settings

The example deliberately leaves secrets blank. Fill the three required values
before `docker compose config --quiet` or startup. Generate a separate value for
each variable, for example by running `openssl rand -hex 32` for each. Do not
reuse the database password for session signing or administrator authentication.

| Setting | Example/default | Verified behavior |
|---|---|---|
| `POSTGRES_USER` | `sovereign` | Required; also passed to the API as `PGUSER` |
| `POSTGRES_PASSWORD` | Empty, required | Passed literally as `PGPASSWORD`; applied during database startup |
| `POSTGRES_DB` | `sovereign_conquest` | Required; also passed as `PGDATABASE`; cannot be `template0` or `template1` |
| `JWT_SECRET` | Empty, required | Use at least 32 random characters; rotating it invalidates signed sessions |
| `ADMIN_SECRET` | Empty, optional | Empty disables `/api/admin/soft_wipe`; when set, use at least 32 random characters; the endpoint also requires an authenticated administrator |
| `INITIAL_ADMIN_USERNAME` | `admin` | Bootstrap account name; changing it can create another administrator |
| `INITIAL_ADMIN_PASSWORD` | Empty, required | Use 16-72 random ASCII characters; bcrypt rejects values above 72 bytes; existing administrator passwords are not reset at startup |

Role and database names must be 1-63 bytes without tabs or newlines. The database
wrapper preserves existing privileges and ownership. A fresh official PostgreSQL
cluster grants its bootstrap `POSTGRES_USER` superuser privileges; this local
profile is not a separate least-privilege application-role deployment.

Single-quote `.env` values containing `$`, for example
`POSTGRES_PASSWORD='example-only-$-value'`. Escape a single quote inside that
quoted value with a backslash. No URL encoding is required. Compose's host shell
values override `.env`, so clear stale exported settings before verification.
Use `config --quiet`; full `config` output includes resolved secrets. Keep `.env`
private (`chmod 600 .env`); Git ignores it. Compose's required-value checks reject
missing/empty values. The API additionally enforces the following limits at
every normal startup, including `APP_ENV=development`, before connecting to the
database, changing the schema, creating an administrator, or starting jobs.

| Value | Startup requirement | Upper limit |
|---|---|---|
| `POSTGRES_PASSWORD` | Effective database password must be nonempty | No application-defined maximum |
| `JWT_SECRET` | At least 32 bytes after trimming surrounding whitespace | No application-defined maximum |
| `ADMIN_SECRET` | Empty disables season resets; otherwise at least 32 bytes after trimming | No application-defined maximum |
| `INITIAL_ADMIN_PASSWORD` | 16-72 bytes after trimming surrounding whitespace | 72 bytes, required by bcrypt |

ASCII characters each occupy one byte; Unicode characters may occupy several.
For example, 36 copies of `é` occupy 72 UTF-8 bytes; 37 exceed the password limit.
Generate four independent values with four separate runs of `openssl rand -hex 32`.
Each result is 64 ASCII characters and fits every limit. Database passwords are
used literally; bootstrap passwords are trimmed before hashing, as before.
Signing/reset keys retain their literal value but cannot use surrounding
whitespace to meet the minimum. Avoid surrounding whitespace in all secrets.

Compose supplies `POSTGRES_PASSWORD` to the API as `PGPASSWORD`. Validation uses
the database driver's resolved password, preserving its URL, environment,
service-file, and password-file precedence. Direct deployments can continue
supplying credentials in `DATABASE_URL` or through the driver's supported
sources. No known database, JWT, or bootstrap credential is supplied as a
configuration fallback when a secret is missing.

Invalid settings cause exit status 1 and one descriptive log entry listing every
detected secret failure. For example:

```text
configuration validation failed: JWT_SECRET: must contain at least 32 bytes after trimming surrounding whitespace (32 ASCII characters); INITIAL_ADMIN_PASSWORD: must contain 16-72 bytes after trimming surrounding whitespace (16-72 ASCII characters; bcrypt limit)
```

The log names variables and requirements; it never includes their supplied
values, hashes, or connection URLs. Invalid database syntax produces a fixed
`DATABASE_URL` diagnostic rather than a driver error that might contain secrets.
`docker compose logs api` shows these errors. Fix the named values and recreate
the API. Recreate both `db` and `api` after changing database credentials.
With `restart: unless-stopped`, invalid startup will repeat until corrected.
Compose itself rejects empty required settings before an API container is
created; those earlier errors appear in the Compose/deployment log.
The separate `healthcheck` command remains independent of startup configuration.

## Required production settings

The bundled local database uses plaintext transport for development.
For production, use a PostgreSQL 16 server with TLS enabled and a server
certificate valid for its DNS name. Create a dedicated application role
which owns the database objects, can create tables, indexes, triggers and
functions in the application schema, and has no superuser rights. Protect
browser traffic with a separate HTTPS reverse proxy.

Keep the existing application secrets and set `POSTGRES_USER`,
`POSTGRES_PASSWORD` and `POSTGRES_DB` to the remote credentials. Add the
following settings to your private environment file. Supply the URL without
a username, password, database name, query string or fragment. The host path
must be an existing PEM bundle readable by container UID 10001. Keep private
keys outside the application.

```dotenv
SC_DATABASE_URL=postgres://database.example.org:5432/
SC_DB_CA_FILE=/etc/sovereign-conquest/postgres-ca.pem
```

Use Docker Compose with `!reset` support. The override disables the local
database and removes the local dependency. It forces `APP_ENV=production`,
`SC_VERIFY_DB_IDENTITY=true` and `sslmode=verify-full`. The application reads
the read-only CA bundle from `PGSSLROOTCERT=/run/certs/postgres-ca.pem`.
A missing certificate, untrusted issuer, incorrect DNS name or plaintext
server prevents startup. The local database recovery script never changes
remote database credentials. A previously running local database may still
exist on the host. Keep its volume until recovery is verified. Moving to a
new database requires a separate backup and restore before first startup.

```bash
dc=(docker compose --env-file .env -f docker-compose.yml -f deploy/docker-compose.production.yml)
"${dc[@]}" config --quiet
"${dc[@]}" config --services  # expected service is api only
"${dc[@]}" pull api
"${dc[@]}" up -d --wait api
"${dc[@]}" exec api /app/sovereign-api healthcheck
```

For the bind profile, replace `-f docker-compose.yml` with
`-f deploy/docker-compose.bind.yml` in the same command and retain port 5000
and the existing project name. Use the same two files for every subsequent
maintenance command. Never print a rendered Compose environment in logs.

| Setting | Purpose | Production requirement |
|---|---|---|
| `DATABASE_URL` | PostgreSQL connection | The overlay enforces `verify-full`. Direct legacy configurations accept `require` or `verify-ca`, which provide weaker identity checks |
| `JWT_SECRET` | Signs user sessions | At least 32 characters from a cryptographic random source |
| `INITIAL_ADMIN_USERNAME` | Bootstrap administrator name | Set to the intended operator account |
| `INITIAL_ADMIN_PASSWORD` | Initial bootstrap value | 16-72 ASCII characters and unique to this deployment |
| `ADMIN_SECRET` | Enables HTTP season reset with administrator authentication | Optional; at least 32 characters when enabled |
| `HTTP_ADDR` | API bind address | Defaults to `:8080` |
| `WEB_ROOT` | Static web directory | Combined image uses `/app/web` |

Production validation rejects plaintext connections, repeated SSL mode parameters and plaintext fallback connections. Keep the production override enabled in every replica.

## Proxy configuration

`TRUST_PROXY_HEADERS=false` is the safe default in `.env.example`; both Compose profiles now pass its override to the API. The API removes incoming forwarding headers before they reach the router.

Set `TRUST_PROXY_HEADERS=true` only when every request reaches the API through a controlled reverse proxy that replaces `X-Real-IP` or `CF-Connecting-IP`. Do not enable it when clients can connect directly to the API port.

## Game and scheduler settings

| Setting | Default | Behavior |
|---|---:|---|
| `UNIVERSE_SEED` | `2002` | Signed 64-bit generation seed; does not regenerate an existing map |
| `UNIVERSE_SECTORS` | `200` | Initial map size; validation accepts 2-1000000; generation rounds 2-19 up to 20; existing maps are retained |
| `SEASON_MODE` | `casual` | `casual` permits authorized HTTP resets. `competitive` and unrecognized nonempty modes block the legacy reset endpoint. |
| `BASE_TURNS` | `100` | Integer from 100 through 720. Sets the base turn capacity for new pilots, resets and hulls. |
| `TURN_REGEN_SECONDS` | `120` | Seconds per regenerated turn; minimum 10; applied on player actions/reads |
| `PORT_TICK_SECONDS` | `60` | Port regeneration interval; `<=0` disables; positive values below 5 become 5 |
| `PLANET_TICK_SECONDS` | `60` | Planet production interval; `<=0` disables; positive values below 5 become 5 |
| `EVENT_TICK_SECONDS` | `60` | Event-generation interval; `<=0` disables; positive values below 10 become 10 |
| `PROTECTORATE_TICK_SECONDS` | `60` | Protectorate update interval; `<=0` disables; positive values below 10 become 10 |

Use whole seconds for intervals. An invalid `BASE_TURNS` blocks startup.
For a one-day storage trial, set `BASE_TURNS=720` and
`TURN_REGEN_SECONDS=120`. On startup, standard ship capacities are adjusted
once, preserving upgrades, custom administrator overrides and stored turns.
Increasing the cap gives existing players no free turns. If decreasing it
would discard stored turns, startup refuses the change. Restore the previous
base and let players spend their excess turns before retrying. Stop all API
workers before changing this setting and keep every replica in agreement.

Set `SEASON_MODE=competitive` to prevent a legacy reset. Full scored season
settlement is a later roadmap item. Set `ADMIN_SECRET` to empty if resets
should always be disabled.

Port, planet, event and Protectorate timers share PostgreSQL job deadlines.
Keep the same intervals on all replicas. The first check runs after one interval.
After downtime, a due job applies one update and resumes its cadence. It skips
older missed ticks. A change of interval is measured from the last processed
deadline. The job lock, game changes and deadline advance share a transaction.
An error leaves the interval eligible for retry.

For example, with `PORT_TICK_SECONDS=60`, a worker starting three seconds after
another will see its completed update and wait for the next minute. With
`PORT_TICK_SECONDS=0` on every worker, buyers and sellers stop regenerating.
Check enabled jobs after the first interval with this read-only query.

```sql
SELECT name, interval_seconds, next_due_at FROM scheduled_jobs ORDER BY name;
```

An authenticated administrator can use `GET /api/admin/jobs` to inspect
`enabled`, `interval_seconds`, `next_due_at`, `last_success_at`, `lag_seconds`,
`last_failure_at` and `consecutive_failures`. Alert on repeated failures or
persistent lag exceeding an enabled job's interval. The `job_runs` table
records committed deadlines and outcomes. Restrict database access to trusted
operators. A disabled job can retain an old row. Investigate repeated `scheduled task failed`
errors or stale deadlines for enabled jobs. The structured `task` field identifies
the job. Turn regeneration remains tied to player activity.

## Compose service settings

| Setting | Verified purpose and limits |
|---|---|
| `db.image` | The database image uses PostgreSQL 16 Alpine and supplies the startup scripts and default command |
| `db.volumes` | Preserve the root project's `db_data` volume or the tailored profile's data bind. Never mount over `/opt/sc-db` |
| `db.expose=5432` | Documents the database port; no host publication; services on its network can reach it |
| `db.healthcheck` | Authenticated `SELECT 1` through `check.sh`; 5-second interval, 3-second timeout, 20 retries, 60-second start period |
| `api.depends_on` | Initial startup waits for healthy PostgreSQL; does not restart API after a later database failure |
| `restart=unless-stopped` | Both services restart on process exit; an unhealthy status alone does not restart a container |
| `api.init=true` | Uses Docker's init process for child reaping and signal handling |
| `api.read_only`, `tmpfs` | Read-only application root with writable 32 MiB `/tmp`, mode 1777 |
| `security_opt`, `cap_drop` | API forbids new privileges and drops all capabilities; image runs as UID/GID 10001 |
| `networks.backend` | Root uses a project-scoped bridge shared by API and DB; it is not declared `internal: true`, so it does not block outbound traffic |
| Tailored networks | DB joins `conquest-internal`; API also joins existing `containers-external`; names and storage remain compatible |
| `volumes.db_data` | Retained across recreations; `docker compose down -v` deletes the root database volume |

A successful configuration render does not prove that host ports are free,
the data path is correct, an image is published, a database accepts connections, or a
proxy can reach the application. Validate runtime health after deployment.

## Health endpoints

- `GET /api/livez` confirms the process can serve HTTP.
- `GET /api/readyz` confirms the process can reach PostgreSQL.
- `GET /api/version` returns the current application version.

Use `/api/readyz` for load-balancer readiness. Use `/api/livez` for container liveness.

## Shell-free runtime and native health check

Both API Dockerfiles use a `scratch` final stage. Runtime files are limited to the
static Go executable, merged CA certificate bundle, timezone database, temporary
directory, and web assets where applicable. The application runs as `10001:10001`.
Compose keeps its read-only root, `/tmp` tmpfs, dropped capabilities, and
`no-new-privileges` setting.

```bash
docker compose exec api /app/sovereign-api healthcheck
```

The command probes `/api/livez` using `HTTP_ADDR` (default `:8080`). Wildcard
listeners map to loopback. For example, an API configured with `HTTP_ADDR=:9090`
checks port 9090 automatically. Only HTTP 200 succeeds. Proxies and redirects are
disabled, with a three-second deadline. It does not load database credentials or
initialize the application. Use a matching host port mapping if changing ports.

There is no `sh`, `wget`, `apk`, or BusyBox in the final image. Existing external
healthcheck overrides using `CMD-SHELL` must use the executable command above.
Use host-side diagnostics and `docker compose logs api` for troubleshooting.
Place custom `.crt` roots in `server/certs/` before building; the merged bundle is
copied to `/etc/ssl/certs/ca-certificates.crt`. Timezone files remain under
`/usr/share/zoneinfo`; for example, `TZ=America/Denver` remains supported.

## Manual source-build settings

Compose no longer consumes build arguments. Manual `docker build` operations continue to support the committed vendor tree and these settings:

| Setting | Purpose |
|---|---|
| `SC_USE_VENDOR` | Set to `1` to require vendored dependencies |
| `GOPROXY` | Go module proxy chain for intentional networked builds |
| `GOSUMDB` | Go checksum database setting |
| `GOPRIVATE` | Private module patterns |
| `GONOSUMDB` | Checksum exclusions for private modules |
| `SC_BUILD_DNS` | Optional build-time resolver override |

Vendored builds compile without network module downloads. Network builds
require checksum verification. Download or verification errors stop the
build. Use narrowly scoped private module patterns where necessary.
The builder no longer switches to public DNS or disables checksum validation
during a retry.

## Upgrading to 01.10.01

The shared release number requires no new environment variables or feature flags.
The database schema is unchanged since 01.09.00. For earlier versions,
review the [ordered migrations](MIGRATIONS.md), including planet title
normalization and economic opening balances. Rehearse with an isolated restore.

1. Close player access and stop all old API workers. Record the existing image
   digests, project name, networks, storage and private settings. Verify a
   backup of the current database.
2. Update the Compose file and any `SC_IMAGE` and `SC_DB_IMAGE` overrides.
   Remove script mounts or inline configs under `/opt/sc-db` and remove the
   old database entrypoint and command overrides. Keep the existing data
   mount, database identifiers and port assignments. See the
   [Dockhand instructions](DATABASE_STARTUP.md#upgrade-an-existing-dockhand-stack)
   if you manage the stack through its editor.
3. Pull and recreate the database and a single API worker. Use the commands
   below for the root profile. For the bind profile, add
   `--env-file .env -f deploy/docker-compose.bind.yml` after `docker compose`
   throughout. Keep the original project name. External database deployments
   must follow the [production instructions](#required-production-settings)
   instead, using both files and deploying only the API.

```bash
docker compose config --quiet
docker compose pull db api
docker compose up -d --wait db api
docker compose logs --tail=100 db api
docker compose exec api /app/sovereign-api healthcheck
```

Confirm `credentials_verified`, a healthy database and successful `/api/readyz`.
Check `/api/version`, sign-in, saved game data and scheduled updates. In the
[website project](PUBLIC_SITE.md#update-and-rollback), update any `SITE_IMAGE`
override to `ghcr.io/paulkakell/sovereign-conquest:site-01.10.01` or its
verified digest and redeploy. Confirm the guide and roadmap show the same
version as the portal before adding replicas and reopening access.

## Rollback

To return from 01.10.01 to 01.10.00, close player access and stop the API
workers. Restore the previous image digests or use this release pair in the
same Compose project. Keep the existing database, credentials and storage.

```dotenv
SC_IMAGE=ghcr.io/paulkakell/sovereign-conquest:01.10.00
SC_DB_IMAGE=ghcr.io/paulkakell/sovereign-conquest:db-01.10.00
```

Repeat the [portal deployment checks](#upgrading-to-011001) with the restored
settings. With external PostgreSQL, keep the TLS overlay and revert only
`SC_IMAGE`. Confirm `/api/version` returns `01.10.00` and check readiness and
saved progress. No database restore is needed for this version change.
In the [website project](PUBLIC_SITE.md#update-and-rollback), restore
`SITE_IMAGE=ghcr.io/paulkakell/sovereign-conquest:site-01.01.00` or its
saved digest. This last separately numbered site lists game 01.10.00
and site 01.01.00 in its footer. Verify both values and website health.

For 01.09.00, close player access, stop the updated workers and database,
and keep a copy of the current data. Restore the previous image references,
Compose file and matching settings. The older local profile needs its
[01.09.00 scripts](https://github.com/paulkakell/sovereign-conquest/tree/v01.09.00/docker/db)
mounted read-only at `/opt/sc-db`. Confirm the original data source before
starting a single PostgreSQL server and API worker. Keep the TLS overlay
for remote databases. Verify login, game state and readiness before reopening.

For rollback to 01.07.01, close ingress, stop every API replica and preserve
the upgraded database for audit and reconciliation. Restore the tested
pre-upgrade backup into a separate PostgreSQL instance or volume. Restore
the previous configuration, including its database and TLS settings, and
run the following previously validated image against the restored database.

```dotenv
SC_IMAGE=ghcr.io/paulkakell/sovereign-conquest@sha256:a3c28f544cdc65b4666940023e336664e9bdaf3df8418eb97f9088a98601b21b
```

Verify readiness, authentication, cargo, treasury, planet ownership and job
updates with one replica. Review transactions and moderation changes made
after the backup before reopening access. Never delete volumes or bypass a
migration checksum. The older binary cannot enforce the new ownership,
receipt and journal rules against an upgraded database.

Version 01.07.00 adds account moderation/session columns. Close public ingress before downgrading: 01.06.13 and older binaries do not enforce bans, suspensions or session revocation. Restore the recorded 01.06.13 image digest and prior configuration only under the maintenance procedure in [User Management](USER_MANAGEMENT.md#upgrade-and-rollback). Preserve database backups and moderation evidence; never delete volumes. Rotate JWT_SECRET and reconcile access restrictions before reopening an older release. Additive columns may remain, but older code ignores them.

## Verification commands

```bash
# Operator check, after setting real secrets locally; never paste rendered config.
docker compose config --quiet
docker compose ps
docker compose exec api /app/sovereign-api healthcheck

# Repository regressions use disposable synthetic values and need no daemon.
python3 -m unittest discover -s scripts -p 'test_compose_config.py' -v
```

The tests cover every `.env.example` key, required-value failures, image and
port overrides, shared literal credentials, storage, health checks, and container
hardening in both profiles, plus the production overlay with and without required TLS inputs. CI and image publication run these regressions.

Compose semantics were checked against the official
[service reference](https://docs.docker.com/reference/compose-file/services/),
[interpolation reference](https://docs.docker.com/reference/compose-file/interpolation/),
and [environment precedence guide](https://docs.docker.com/compose/how-tos/environment-variables/variable-interpolation/).
