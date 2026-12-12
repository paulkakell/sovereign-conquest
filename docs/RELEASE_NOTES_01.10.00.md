# Sovereign Conquest 01.10.00

New pilots can open **Your first trade** above Travel and follow seven steps
from their first scan to a profitable delivery. Use **Open Travel** or the
corresponding panel button to find the right control. Reading the guide spends
nothing. Actions taken with the flight controls or terminal affect the real game.

- **Port** pairs each BUY or SELL label with the action you can take. A buyer
  shows inventory and remaining demand separately. **Trade** uses the same values.
- **Help** starts with the first flight and groups commands by purpose.
  The [player manual](https://github.com/paulkakell/sovereign-conquest/blob/v01.10.00/docs/PLAYER_GUIDE.md)
  explains profit, experience, standings, exploration, production and shared property.
- The [practice flight](https://sovereignconquest.org/docs/#practice) ships separately
  in website 01.01.00. Its sample sectors and prices can differ from your universe.

## Compatibility and verification

This is an additive client and documentation release. There are no balance,
schema, dependency, credential or environment changes. The help array contains
new display text. Its type, endpoint, authorization rules and command payloads
are unchanged. The guide only reads data already visible to the pilot and resets
on sign-out or reload. The website receives no game data.

Use the [upgrade guide](https://github.com/paulkakell/sovereign-conquest/blob/v01.10.00/docs/CONFIGURATION.md#upgrading-to-011000).
After publication use the matching GHCR pair, preserving existing data and settings.

| Service | Image |
| --- | --- |
| Game and API | `ghcr.io/paulkakell/sovereign-conquest:01.10.00` |
| Bundled PostgreSQL | `ghcr.io/paulkakell/sovereign-conquest:db-01.10.00` |

Check readiness, version, existing pilot progress and the seven guide steps.
On a test pilot, compare **Port** and **Trade** for the same commodity.
Check the purchase preview and cancel. The balance and hold should stay unchanged.
The existing server logs, job health checks and economic journal still cover game actions.

## Rollback

Return to [01.09.01](https://github.com/paulkakell/sovereign-conquest/releases/tag/v01.09.01)
and its matching `db-01.09.01` image using the recorded digests. Keep the same
PostgreSQL storage. For external PostgreSQL, retain the TLS profile and revert
only the game. Check readiness, version and a saved pilot before reopening.
No data restore is needed for this rollback.

## Commit notes

```text
Guide pilots from a first scan through a profitable sale.
Explain port demand, add contextual instructions and group Help by task.
Expand the player manual and cover free navigation and sign-out in tests.
```
