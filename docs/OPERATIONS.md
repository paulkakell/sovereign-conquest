# Operations and API checks for 01.10.01

Use the [deployment settings](CONFIGURATION.md) for installation and the
[player guide](PLAYER_GUIDE.md) for the browser controls. Run write checks on
a disposable pilot universe. Previewing a command leaves the game unchanged.
Submitting it can spend credits, cargo or turns.

## Check the running service

Probe each replica through its intended network path. `GET /api/livez`
checks the HTTP process. `GET /api/readyz` also pings PostgreSQL with a
two-second timeout and returns HTTP 503 when unavailable. Check
`GET /api/version` against the expected release and verify the running image
digest separately. A healthy readiness probe does not establish that jobs
are advancing.

After updating the portal, open the pilot guide with a test account. Check
that the walkthrough loads, then return to the flight controls and compare
the pilot's credits, cargo and location with the starting values. Reading
the instructions should leave all three unchanged. Check the
[public documentation](PUBLIC_SITE.md#verify-and-troubleshoot) separately.
Compare the website's `X-Site-Version` response header, the guide footer and
the roadmap's current release with the portal's `/api/version`. All should
read `01.10.01`. If they differ, check each running image and any cached
pages at the reverse proxy.

The remaining examples use HTTPS and a current bearer session. Replace the
placeholders at request time. Keep tokens out of URLs, shell history, logs
and alerts. Finish any required password change before testing. The map,
preview and administrator job responses use `Cache-Control: private, no-store`.

## Read a pilot's map

```http
GET /api/map HTTP/1.1
Authorization: Bearer <pilot token>
```

A pilot who knows just their starting sector might receive the following.

```json
{
  "ok": true,
  "current_sector": 1,
  "sectors": [
    {"id": 1, "name": "Home", "is_protectorate": true, "warps": [], "has_port": true, "has_planet": false}
  ]
}
```

The map includes the pilot's current sector and personal discoveries. Each
outbound warp points to another known sector, possibly on a different page.
An empty list can mean all exits are unexplored. The regular endpoint keeps
this scope even for administrators. It excludes other pilots, cargo, planet
inventories and hidden destinations. [Shared intelligence](INTELLIGENCE.md)
and [corporation membership](CORPORATIONS.md) do not expand discovery.

Pages contain up to 500 sectors ordered by ascending ID. If the response
contains `"next_after": 735`, fetch `GET /api/map?after=735` with the same
session. This cursor excludes sector 735. Continue until `next_after` is
absent. Restart from the first page after a season change or new discoveries.
Use the returned cursor even when IDs have gaps. Duplicate, negative or
invalid cursors and extra parameters such as `player_id` return HTTP 400.

## Preview and confirm a move

With an available warp to sector 2 and the season ID from `GET /api/state`,
request a preview.

```http
POST /api/preview HTTP/1.1
Authorization: Bearer <pilot token>
Content-Type: application/json

{"type":"MOVE","to":2,"season_id":4}
```

Review `ok`, `message`, the turn cost in `turns`, the signed credit change in
`credits` and the known `risk`. A preview cannot reserve a price or guarantee
safe passage. On HTTP 400, read the rejection before changing the order.
After confirmation, send the same order with its returned quote and a new
request ID.

```http
POST /api/command HTTP/1.1
Authorization: Bearer <pilot token>
Content-Type: application/json

{"type":"MOVE","to":2,"season_id":4,"quote":"<returned quote>","request_id":"4e26e71e-0526-4de9-b71e-f6ad9853edda"}
```

Verify `ok` and `state.sector_id`. Reuse that exact body if the response is
lost. If the server returns HTTP 409 with `STALE_QUOTE`, preview again and
obtain a new confirmation. See [command receipts and trade examples](COMMANDS.md)
for season changes, authorization changes and retry rules.

## Monitor scheduled jobs

```http
GET /api/admin/jobs HTTP/1.1
Authorization: Bearer <administrator token>
```

Use an active administrator session. This read requires no reset secret.
A missing session returns HTTP 401 and a regular pilot receives HTTP 403.
Expect `ok: true` and four objects in `jobs`. The following is one example
element after a successful run.

```json
{
  "name": "port_regeneration",
  "enabled": true,
  "interval_seconds": 60,
  "next_due_at": "2026-12-12T02:01:00Z",
  "last_success_at": "2026-12-12T02:00:00Z",
  "lag_seconds": 0,
  "consecutive_failures": 0
}
```

| Job | Configuration | Minimum enabled interval |
| --- | --- | ---: |
| `port_regeneration` | `PORT_TICK_SECONDS` | 5 seconds |
| `planet_production` | `PLANET_TICK_SECONDS` | 5 seconds |
| `event_generation` | `EVENT_TICK_SECONDS` | 10 seconds |
| `protectorate_patrol` | `PROTECTORATE_TICK_SECONDS` | 10 seconds |

Nonpositive settings disable a job. The response combines effective intervals
from the serving replica with database-wide deadlines and outcomes. Compare
settings across replicas. A job starts checking after its first interval.
A worker recovering from downtime applies one due update and skips the
remaining backlog. Turn regeneration occurs through player activity.

### Suggested external alerts

Configure these starting thresholds in your monitoring service. The API
reports status and does not send notifications. Poll at least twice per
shortest enabled interval where practical. Exclude intentionally disabled
jobs from lag checks. Report unexpected changes to `enabled` separately.

| Signal | Suggested response |
| --- | --- |
| Two consecutive unsuccessful readiness probes | Remove the affected replica from service and check connectivity, credentials and TLS. |
| No `last_success_at` after two enabled intervals | Check startup logs and configuration. A missing deadline can still report zero lag. |
| Two consecutive failures or `lag_seconds` above one full interval on two polls | Alert the operator. Inspect the structured `scheduled task failed` entries for that `task` and check database lock waits. |
| Missing job, repeated HTTP errors or monitoring authentication failure | Flag telemetry loss. Refresh credentials or restore monitoring before assuming jobs are healthy. |

A successful run clears the failure count. The optional `last_failure_at`
can remain after recovery. Confirm that `last_success_at` advances again.
A database outage can also prevent failure counters from updating. Test alert
delivery and recovery on a staging instance using a simulated failed probe.

Each successful job prunes its own `job_runs` deadlines older than seven
days. Disabled jobs can retain older rows. Export aggregate metrics for
longer trends. Restrict raw run records, random seeds and economic history
to trusted operators. Do not apply the job retention window to receipts,
audit evidence or journals.

## Reconciliation and recovery

Run these read-only checks before and after upgrades and after restoring a
backup. Expect zero discrepancies. Compare each enabled job's latest run with
its configured interval after startup.

```sql
SELECT count(*) AS mismatches FROM economic_discrepancies;
SELECT name, max(completed_at) AS latest_run
FROM job_runs GROUP BY name ORDER BY name;
```

If balances differ, preserve the database and inspect the
[transfer and event queries](COMMANDS.md#reconcile-assets) before adjusting
anything. Never delete receipts to resolve a conflict or manually replay a
production tick.

Before migration or reset, close player access and stop all API workers.
Record the image digest, configuration, backup timestamp and recovery point.
Back up the complete database, including journal, receipt, migration and
audit tables. Encrypt and restrict backups. Rehearse a restore in a separate
empty database using the [backup and restore procedure](MIGRATIONS.md).
Verify sign-in, protected spawn, balances, titles, job progress and alert
delivery before reopening access. For a downgrade, follow the
[rollback procedure](CONFIGURATION.md#rollback). Returning to game 01.10.00
and website 01.01.00 keeps the current database.
