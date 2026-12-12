# Scouting, trade routes and ship capabilities

Your chart is personal. You can share selected scans with your corporation. Sharing a report does not reveal the sector to a pilot who has never discovered it.

## Scanning and sharing

1. Enter a sector and run `SCAN`. A regular pilot spends one turn and earns 10 XP. The scan records the time, season, source pilot, observed mines or invasion, and port prices and quantities if a port exists.
2. Run `INTEL LIST` to see the latest authorized report for each of your 30 most recently observed sectors. The list includes times in UTC. A report older than an hour is labeled stale. A legacy report with unverified hazards provides no assurance of a safe passage.
3. Run `INTEL SHARE 42` to share your own observation of sector 42. A member who has discovered 42 can use this report in `INTEL`, `MARKET` and `ROUTE`. Members cannot forward somebody else's scan. Sharing, reading and revoking cost no turns and give no XP.
4. A later `SCAN` updates your private copy. Use `INTEL SHARE 42` again to replace the corporation's copy. Sharing preserves the original scan time, even if you share the report repeatedly.
5. Run `INTEL REVOKE 42` to withdraw your shared copy. Your own observation stays available.

Membership, discovery and season are checked at read time. Leaving a corporation ends access to its reports and withdraws the departing pilot's shares. Rejoining does not republish previous shares. A pilot can remember or save information seen before access ended. A season reset clears observations and shared copies.

## Comparing trades

Run `MARKET ORE` for stocked sellers, buyers with remaining demand and the price difference. Port modes describe the port's action. You buy at a SELL port and sell at a BUY port. The Market report flips to your perspective. Its `BUY @` names your supplier and `SELL @` names your customer.

For your [first trade](PLAYER_GUIDE.md#your-first-trading-run), record the path before buying. The planner looks for new purchases. With full cargo, find buyers in **Market** or **View scans**. The port’s **Qty** is stock on hand. **Wanted** is how many more units a buyer can take.

Run `ROUTE ORE` for up to three profitable options. Both commands also accept `ORGANICS`, `EQUIPMENT` or no commodity to consider all three. Each route includes a charted path, the buying and selling sectors, scan sources and ages, quantity, travel and trade turns, estimated gross profit, observed threats and unscanned or unverified entries.

For example, at 10 credits a unit, 45 credits buy four units. If only two cargo slots are free, the route offers at most two. A buyer with space for one unit further limits the order to one.

The planner considers up to 64 low-price suppliers and 128 high bids per commodity. It compares shortest paths and detours avoiding observed threats. It budgets one turn per move plus two trades. Each observed mine sector reserves up to 250 credits for repairs, or 125 for an Interceptor. Each observed invasion reserves 600. Reserves reduce the estimated return used to rank trips and limit what you can afford. They do not remove credits from your account. Older quotes rank lower. Unknown hazards and market changes can alter the actual return. Check the trade preview before committing.

## Shipyard

Use `SHIPYARD` in a Protectorate sector to check prices and installed upgrades. Preview the consequences of switching hulls before confirming. Changing hulls removes installed upgrades, and excess cargo prevents a switch. The shipyard returns 70% of the base price when selling a paid hull.

| Hull | Cargo | Turn capacity above base | Capability |
| --- | ---: | ---: | --- |
| SCOUT | 30 | 0 | A scan also refreshes up to eight previously discovered outgoing neighbors, in sector order. |
| TRADER | 60 | 10 | Carries twice the starter cargo. |
| FREIGHTER | 90 | 10 | Carries three times the starter cargo. |
| INTERCEPTOR | 40 | 40 | Cuts mine repair costs in half. |

Examples include `SHIPYARD BUY TRADER`, `SHIPYARD UPGRADE CARGO`, `SHIPYARD UPGRADE TURNS` and `SHIPYARD SELL`. Each cargo upgrade adds five holds, up to 20 upgrades. Each turn upgrade adds ten turns of capacity, up to ten upgrades.

## Command API

Send one JSON object at a time to authenticated `POST /api/command`. Substitute the current season and assign a fresh request ID to each new action. Keep the same ID and body for retries of that action.

```json
{"type":"INTEL","action":"SHARE","to":42,"season_id":1,"request_id":"scout-42-1"}
```

```json
{"type":"INTEL","action":"LIST"}
```

```json
{"type":"INTEL","action":"REVOKE","to":42,"season_id":1,"request_id":"withdraw-42-1"}
```

```json
{"type":"ROUTE","commodity":"ORE"}
```

Use `type` of `MARKET` for price comparisons. The response uses `ok`, `message` and, for a rejected action, `error`. `NO_SCAN` requires your own current-season scan. `NOT_SHARED` means there was no matching share of yours to remove. `NOT_IN_CORP` requires membership.

## Operator settings

`BASE_TURNS` defaults to 100. Set the same integer between 100 and 720 on all workers. To try one day of storage, use the following values.

```dotenv
BASE_TURNS=720
TURN_REGEN_SECONDS=120
```

Stop all workers before changing rules. Start one worker, check readiness, then start the others with identical settings. Startup records the base and revision in `turn_rules`. Each standard ship's maximum is adjusted once per rule change. A Freighter with two turn upgrades moves from 130 to 750. This preserves current turns, upgrades and balances. Nonstandard administrator overrides remain unchanged. Newly registered and reset players start with the configured base.

Decreasing the base fails and rolls back if the new limits would erase banked turns. Restore the prior setting, allow pilots to spend excess turns, then retry. Check the active rule before reverting to an older executable that assumes 100 turns.

```sql
SELECT base_turns, revision, changed_at FROM turn_rules;
```
