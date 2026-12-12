# Safe command retries and economic history

## Player help in 01.10.01

`GET /api/help` returns a `help` array of display strings. The browser’s **Help**
and the `HELP` command group examples by task. Treat the text as guidance.
Use structured command and state fields for automation.

The [public exercise](https://sovereignconquest.org/docs/#practice) uses fixed
sample data and makes no API calls. In the portal, the guide opens existing
panels. Reading steps never previews or sends a command. Choosing **Scan**
in Travel submits a real command immediately. Buying, selling and moving
go through the existing preview and confirmation flow.

## Submit and retry an action

Use `Authorization: Bearer <token>` and `Content-Type: application/json`.
Read the current player and season from `GET /api/state`. The server derives
the acting player from the session. A request specifying another player,
credits or a computed result is invalid.

For example, a pilot carrying ore at a buying port in season 4 can submit
this body to `POST /api/preview` to inspect the price and turn cost.

```json
{"type":"TRADE","action":"SELL","commodity":"ORE","quantity":3,"season_id":4}
```

Check `ok`, `message`, `turns`, `credits` and `risk`. Confirm via
`POST /api/command`, substituting the returned quote for the example value.

```json
{
  "type":"TRADE","action":"SELL","commodity":"ORE","quantity":3,
  "season_id":4,"request_id":"b14ac73d-2612-469b-bfe7-3af5f09acb88",
  "quote":"<quote from the preview>"
}
```

Use a fresh random UUID for every new action. A request ID accepts 1 to 96
ASCII letters, digits, hyphens or underscores. IDs are case-sensitive and
scoped to the pilot and season. A receipt identifies the normalized command
including its quote. The server trims surrounding whitespace in command text,
name, type, action and commodity and uppercases type, action and commodity.

If the connection breaks, retry the **same body** with the same ID. A completed
sale returns the original result, including its `event_id`, even if the market
has since moved. Refresh state after a delayed retry because the receipt describes
the original transaction. A definitive gameplay rejection may also be recorded.
Submit a new request ID after changing the order. A failed database transaction
leaves no completed receipt, economic entry or event for the action.

Access-controlled reads such as `INTEL LIST`, `MARKET`, `ROUTE`, planet
information and corporation directories always recompute with current permissions.
The receipt keeps their request hash and omits the private answer. These results
are also excluded from persistent gameplay logs. User-visible chat and activity
logs continue to work. See [corporations](CORPORATIONS.md) and
[intelligence](INTELLIGENCE.md) for examples.

### Conflict handling

| HTTP 409 error | Next step |
| --- | --- |
| `REQUEST_ID_CONFLICT` | A different command used this ID. Retrieve current state and use a new ID only for a new action. |
| `STALE_QUOTE` | Review a fresh preview before confirming the changed order. |
| `SEASON_CHANGED` | Discard the old order and reload the current season. |
| `RECEIPT_ACCESS_CHANGED` | Reload state. Changes to the account, role or corporation membership can block receipt access. The original action is never executed again by this retry. |

A command error includes a readable `message` and a stable `error` code.
Legacy clients can omit `request_id`, `season_id` or `quote` in
01.10.01. Omitting those fields forfeits duplicate protection, the season check
or price-change detection respectively. Server permissions and balance checks
always apply. Use all applicable fields for new clients. Commands accept one
JSON object and reject unknown fields or trailing data.

## Reconcile assets

The [ordered migration](MIGRATIONS.md) records existing nonzero holdings as
`OPENING` entries once. Later economic writes add signed deltas and resulting
balances to `economic_entries`. The journal covers player credits, cargo, hulls
and upgrades, corporate balances, port stocks, planet storage and citadel levels,
and deployed mines. Transfers between accounts record both sides. The NPC
market issues or consumes credits. Production, destruction, swaps and repairs
appear as `FAUCET` or `SINK` entries. Zero deltas create no rows.

Operators can run the following read-only checks in PostgreSQL. Both should
return zero rows. The first compares all holdings to their journal totals across
season transitions. The second verifies that transfers net to zero per event.
For large histories run these checks outside peak play.

```sql
SELECT * FROM economic_discrepancies LIMIT 100;

SELECT event_id, asset, SUM(delta)
FROM economic_entries WHERE entry_kind='TRANSFER'
GROUP BY event_id, asset HAVING SUM(delta) <> 0;
```

To review a particular action, replace 123 with its event ID.

```sql
SELECT e.id, e.season_id, e.actor_id, e.kind, e.object_type, e.object_id,
       e.created_at, l.account_type, l.account_id, l.asset, l.delta, l.balance
FROM domain_events AS e
LEFT JOIN economic_entries AS l ON l.event_id = e.id
WHERE e.id = 123 ORDER BY l.id;
```

Game events are private. Each successful mutation has a server-issued ID, actor,
season, object and structured payload. Receipts and events join on `event_id`.
Background production, administrative edits, reset changes and initial balances
can have journal entries without a player command event. Restrict these tables
and their backups to trusted operators. Receipts can include private historical
player state and game logs. Never publish raw receipts or paste them into issues.

Investigate discrepancies before changing balances. Preserve the journal,
receipts, events and migration history together in backups. Use the same
database when restarting workers. Do not truncate records or reuse request IDs
as a recovery procedure.
