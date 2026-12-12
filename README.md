# Sovereign Conquest

Sovereign Conquest is a turn-based browser game built around an authoritative Go command engine, PostgreSQL state, and a single-page web client. This source version is **v01.10.01**.

## New pilot? Start here

[Practice your first delivery](https://sovereignconquest.org/docs/#practice) without signing in.
In the portal, expand **Your first trade** above **Travel**. It opens the relevant
controls and leaves each order to you. The [player guide](docs/PLAYER_GUIDE.md)
covers the first run, ship choices, colony income, teamwork and recovery.

Scan your starting port, fly empty and scan another port. Once **Intel → Trade
routes** finds a buyer, write down the path. Buy a few units at the supplier,
deliver them and check the change in credits. A port marked **SELL** supplies
you. A port marked **BUY** is your customer.

## Website and game

| Service | Address | Docker image on GitHub Container Registry |
| --- | --- | --- |
| Public website | [sovereignconquest.org](https://sovereignconquest.org/) | [sovereign-conquest-site:01.10.01](https://github.com/users/paulkakell/packages/container/package/sovereign-conquest-site) and [anonymous mirror](https://github.com/users/paulkakell/packages/container/package/sovereign-conquest?tag=site-01.10.01) |
| Game portal | [portal.sovereignconquest.org](https://portal.sovereignconquest.org/) | [sovereign-conquest:01.10.01](https://github.com/users/paulkakell/packages/container/package/sovereign-conquest?tag=01.10.01) |

The [website](public-site/) serves the introduction, [public roadmap](https://sovereignconquest.org/roadmap/) and [documentation](https://sovereignconquest.org/docs/) from a separate container. The game, bundled database and site use one [version](VERSION), one Git tag and one set of release notes. The site holds no player sessions or game credentials. The portal serves the game client and API.

Use the [website Compose file](public-site/compose.yml) with the [deployment and reverse proxy guide](docs/PUBLIC_SITE.md). For a local preview on port 3001, run the following from the repository root.

```bash
docker compose --env-file /dev/null -f public-site/compose.yml up -d --wait
curl -fsS http://127.0.0.1:3001/healthz
```

## Current release

**01.10.01 gives the game and public site the same version number.**
Open [What’s new](https://sovereignconquest.org/docs/#release) for player instructions
and compare the footer with the version on the sign-in screen. Each release
updates the public guide and [roadmap](docs/ROADMAP.md). Freight jobs and
the first expedition are planned for 01.11.00. This patch preserves the
first-trade walkthrough, game rules and database schema from 01.10.00.

The PostgreSQL image includes its startup and health scripts. When upgrading an
existing stack, keep the database storage and remove any old script mount
at `/opt/sc-db`. Follow the [Dockhand instructions](docs/DATABASE_STARTUP.md#upgrade-an-existing-dockhand-stack)
before redeploying.

**Upgrading an existing game requires a tested PostgreSQL backup.** When upgrading from before 01.09.00, a planet
with both owner fields populated becomes corporate, with its original player
recorded as founder. New colonies belong to the individual. Stop old workers
before migration. For rollback, restore the pre-upgrade database too.

- [Player guide](docs/PLAYER_GUIDE.md), [corporations and planet transfers](docs/CORPORATIONS.md) and [intelligence and ships](docs/INTELLIGENCE.md)
- [Configuration and production TLS](docs/CONFIGURATION.md), [database startup](docs/DATABASE_STARTUP.md), [migrations and reset procedures](docs/MIGRATIONS.md) and [operator checks](docs/OPERATIONS.md)
- [Command API and ledger](docs/COMMANDS.md), [User Management](docs/USER_MANAGEMENT.md), [password API](docs/API_PASSWORDS.md) and [web file security](docs/WEB_FILE_SECURITY.md)
- [01.10.01 release notes](docs/RELEASE_NOTES_01.10.01.md) and [release checklist](docs/PUBLIC_SITE.md#build-and-release)

## Community and support

- [Report a bug, request a feature, or correct documentation](https://github.com/paulkakell/sovereign-conquest/issues/new/choose).
- [Ask questions, discuss ideas, or share your work](https://github.com/paulkakell/sovereign-conquest/discussions).
- [Report a vulnerability privately](SECURITY.md).
- [Sponsorship configuration and community guidance](docs/COMMUNITY.md).

The issue chooser separates actionable reports from help and discussion. Existing
Discussions categories have forms for announcements, questions, ideas, general
conversation, and community projects. The funding recipient is `paulkakell`;
receiving sponsorships requires an active GitHub Sponsors profile.

## Roadmap

The [implementation tracker](docs/ROADMAP.md#implementation-tracker) records
delivery through SC-I08. The next milestone covers freight contracts, escrow
and the first expedition. Proposed future versions are planning targets.

## GHCR images

The game and its bundled PostgreSQL 16 service use two tags in the same package.
The third image serves the independent website.

```bash
docker pull ghcr.io/paulkakell/sovereign-conquest:01.10.01
docker pull ghcr.io/paulkakell/sovereign-conquest:db-01.10.01
docker pull ghcr.io/paulkakell/sovereign-conquest:site-01.10.01
```

Use the numbered tags after publication or pin verified digests with `SC_IMAGE`
and `SC_DB_IMAGE`. Keep the previous image references and a tested database
backup for [recovery](docs/CONFIGURATION.md#rollback). The production TLS
overlay uses an external PostgreSQL server and needs only the game image.

## Architecture

- Combined Go API and bundled web client image
- PostgreSQL authoritative state
- Transactional command engine
- Server-managed turn, port, planet, event, and Protectorate jobs
- Per-player discovery, market intelligence, planets, corporations, mines, seasons, messaging, and events

Every state-changing game action is validated on the server and applied through database transactions. Client-provided outcomes are never authoritative.

```mermaid
flowchart TD
    Practice[Public practice flight] --> Example[Local example only]
    Guide[In-game guide] -->|Open panel| Controls
    Terminal --> Parse[Command builder]
    Controls --> Parse
    Parse -->|Reviewed orders| Preview[Preview costs and known risks]
    Parse -->|Immediate actions such as SCAN| Auth
    Preview --> Confirm[Confirm command with receipt ID]
    Confirm --> Auth[Check session and player]
    Auth --> Action[Lock, recheck quote and apply action]
    Action --> Commit[Commit state, event, journal and receipt]
    Commit --> DB[(PostgreSQL)]
    Jobs[Four scheduled jobs] --> Due[Lock and check deadline]
    Due --> DB
    Map[Personal map] --> Discover[Filter by authenticated discoveries]
    Discover --> DB
```

## Command pane

The Command pane sits below the topbar's Logout button and above Status.
Enter a command such as `SCAN`, `MOVE 2`, or `TRADE BUY ORE 10`, then press
Enter or click **Send**. The heading, input, button, feedback and **Help** share
the pane's left edge. Expand **Help** to view command syntax. The input fits
small screens, and long feedback/help text wraps inside the pane.

## Existing database password failures

The packaged startup script checks the configured login and database before
the API starts. See [credential recovery](docs/DATABASE_STARTUP.md) before
changing the database name, role or password. Keep the existing data volume.

## Docker Compose deployment

For a **new** local installation, save [docker-compose.yml](docker-compose.yml)
and [.env.example](.env.example) in the same directory. Compose pulls both
images from GHCR. Existing installations should follow the
[upgrade procedure](docs/CONFIGURATION.md#upgrading-to-011001) instead.

```bash
cp .env.example .env
chmod 600 .env
# Fill POSTGRES_PASSWORD, JWT_SECRET, and INITIAL_ADMIN_PASSWORD.
# Set ADMIN_SECRET too if you need the HTTP season-reset endpoint.
docker compose config --quiet
docker compose pull
docker compose up -d --wait
```

Use the released image tag only after publication. See the [configuration guide](docs/CONFIGURATION.md) for all settings, secret generation, proxy access, production TLS, and the bind-profile port override.

Open `http://localhost:3000` on the Docker host. The same combined application is also available on `http://localhost:8080`, preserving the prior direct API port. PostgreSQL remains on the internal Compose network.

For a running installation, follow the [migration procedure](docs/MIGRATIONS.md).
The [production overlay](docs/CONFIGURATION.md#required-production-settings) uses
an external PostgreSQL host and verified CA. Set `BASE_TURNS=720` only if you
want to trial a full day of turn storage. The default remains 100.

The former standalone `web` service has been removed. Use `docker compose logs api` for the combined service. `docker compose build` is no longer part of the Compose deployment path.

## Manual source build

A local source build remains available outside Compose:

```bash
docker build -t sovereign-conquest:01.10.01 .
docker build -t sovereign-conquest:db-01.10.01 ./docker/db
docker build -f public-site/Dockerfile -t sovereign-conquest:site-01.10.01 .
```

The combined image serves the API and web UI on port 8080. Production mode rejects weak secrets and database connections without transport verification.

## Branch policy

`main` is the only long-lived branch. Feature, release, and automated dependency branches are reviewed, merged when appropriate, and removed after disposition. Release history remains in `CHANGELOG.md` and the versioned files under `docs/`.

## Health and observability

Administrators can check `GET /api/admin/jobs` for missed deadlines and
consecutive failures. Monitor growth of receipts and journal entries and
reconcile balances using the [operator guide](docs/OPERATIONS.md).

- `GET /api/livez`: process liveness and version
- `GET /api/readyz`: database readiness
- structured request logs include method, path, status, response size, and duration; client network addresses are not persisted

The runtime contains the static Go API, certificates, timezone data, and bundled web
assets. It has no shell or package manager. To check liveness manually:

```bash
docker compose exec api /app/sovereign-api healthcheck
docker compose logs --tail=100 api
```

The native probe follows `HTTP_ADDR`, bypasses HTTP proxies, rejects redirects,
and exits within three seconds. Custom runtime scripts that call `sh`, `wget`,
or `apk` must be replaced with host-side tooling. Application APIs and database
formats remain compatible.

## Commands

```text
HELP
SCAN
MOVE <sector>
TRADE <BUY|SELL> <ORE|ORGANICS|EQUIPMENT> <quantity>
PLANET INFO
PLANET COLONIZE [name]
PLANET LOAD <commodity> <quantity>
PLANET UNLOAD <commodity> <quantity>
PLANET UPGRADE CITADEL
INTEL LIST
INTEL SHARE <sector>
INTEL REVOKE <sector>
PLANET TRANSFER <corporation> CONFIRM
CORP INFO
CORP ROSTER [page]
CORP INVITES [page]
CORP PENDING [page]
CORP POLICY <OPEN|APPLICATION|INVITE>
CORP APPLY <name>
CORP CANCEL <name>
CORP INVITE <username>
CORP ACCEPT <username>
CORP REJECT <username>
CORP REVOKE <username>
CORP KICK <username>
CORP ROLE <username> <MEMBER|OFFICER|LEADER>
CORP CREATE <name>
CORP JOIN <name>
CORP LEAVE
CORP SAY <message>
CORP DEPOSIT <credits>
CORP WITHDRAW <credits>
MINE INFO
MINE DEPLOY <quantity>
MINE SWEEP
SHIPYARD
SHIPYARD BUY <SCOUT|TRADER|FREIGHTER|INTERCEPTOR>
SHIPYARD SELL
SHIPYARD UPGRADE <CARGO|TURNS>
MARKET [commodity]
ROUTE [commodity]
EVENTS
RANKINGS
SEASON
```

### Trading, chat and XP

A port's `BUY` label means it buys from you. For example, take ore to a buyer
and run `TRADE SELL ORE 1`. If its storage is full, the next enabled port tick
consumes stock and makes room again. A `SELL` port restocks for your next
`TRADE BUY ORE 1`. Each order uses the unit quote at the start of the trade
for every unit, including any event modifier.

Authenticated clients send JSON to `POST /api/command` with
`Authorization: Bearer <token>`. Examples for a player already in a corporation
or carrying ore at a buyer follow.

| Command | JSON request | Successful result |
| --- | --- | --- |
| `TRADE SELL ORE 1` | `{"type":"TRADE","action":"SELL","commodity":"ORE","quantity":1}` | Sell one unit and gain 15 XP |
| `CORP SAY Meet at port` | `{"type":"CORP","action":"SAY","text":"Meet at port"}` | One CORP log per current member, including the sender |
| `CORP INFO` | `{"type":"CORP","action":"INFO"}` | Read the corporation summary for zero turns and zero XP |

Members can retrieve recent entries through `GET /api/state`. A failed delivery
rolls back the message and logs together. Check the response's `ok` field
before treating a command as successful.

Successful scans and moves earn 10 XP. Planet colonization earns 120, citadel
upgrades 60, and loading or unloading 12. Mine deployment earns 25 and sweeping
earns 20. Paid ship purchases earn 30, sales 10 and upgrades 12. Information,
corporation actions, free starter ship selection and rejected actions earn zero.
Existing XP and ranks are retained.

## User Management

Sign in as an administrator and finish any required password change. Click
**User Management**, search for an account, then click **Edit**. Edit the account,
player, ship or cargo fields and click **Save changes**. Under **Account access**,
enter a reason and choose **Suspend user**, **Ban user**, or **Restore access**.
Suspensions optionally end at a specified local date/time. Bans require manual
restoration. Existing sessions are revoked when access or credentials change.

IDs and audit timestamps are read-only. Passwords are reset without displaying
hashes. Administrators cannot suspend, ban or demote themselves. Account changes
are validated and audited in one transaction. See the [field reference,
examples, security behavior and rollback guide](docs/USER_MANAGEMENT.md).

## Administrator season reset

Only use `POST /api/admin/soft_wipe` for a backed-up casual game with
`ADMIN_SECRET` configured. It requires an administrator session and the
`X-Admin-Secret` header. Resetting now clears hull upgrades, XP and planets.
Read the [full impact and recovery instructions](docs/MIGRATIONS.md).

## Validation

```bash
# Use Go 1.27.5 and set SC_TEST_DATABASE_URL to a disposable PostgreSQL 16 database.
python3 scripts/go_builder.py
node --test scripts/*.test.cjs
# Install Playwright 1.58 and set SC_CHROME to Chromium or Chrome.
python3 scripts/test-player-browser.py
cd server
go mod verify
go test -count=1 ./...
go test -race -count=1 ./...
go vet ./...
go install golang.org/x/vuln/cmd/govulncheck@v1.7.0
"$(go env GOPATH)/bin/govulncheck" ./...
cd ..
python3 -m unittest discover -s scripts -p 'test_*.py' -v
docker build --pull -t sovereign-conquest:validation .
docker build --pull -t sovereign-conquest:db-validation ./docker/db
SC_DB_IMAGE=sovereign-conquest:db-validation python3 scripts/test-db-startup.py
docker build --pull -t sovereign-conquest-api:validation ./server
docker build --pull -t sovereign-conquest-web:validation ./web
```

Deployment details, rollback guidance, security findings, and test cases are under `docs/`.
