# Sovereign Conquest 01.09.00

This cumulative release includes the planned 01.07.02 repairs, 01.08.00 engine changes and 01.09.00 player and corporation features. [Pull request #51](https://github.com/paulkakell/sovereign-conquest/pull/51) completes the first eight [roadmap items](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/ROADMAP.md#implementation-tracker).

## For players

- Use **My map**, **Travel**, **Trade**, **Planet** and **Shipyard** on desktop or mobile. Review costs and known risks before confirming. A changed price requires a new quote.
- Scan ports, compare trade routes and share selected observations with your corporation. Withdraw a share without losing your own observation. Shared reports preserve their original scan times.
- Choose a ship for your playing style. Compare the effect on cargo, turn capacity and resale value before switching.
- Recruit members and assign roles. A new colony belongs to its founder. To give it to your corporation, visit the planet and use `PLANET TRANSFER North Star CONFIRM` with the exact corporation name. **The gift is permanent and includes the citadel and stored goods.**

See the [player guide](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/PLAYER_GUIDE.md), [intelligence and ships](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/INTELLIGENCE.md) and [corporation permissions](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/CORPORATIONS.md).

## For operators and client developers

- Use `ghcr.io/paulkakell/sovereign-conquest:01.09.00` or pin its verified digest. A GitHub release does not restart your server.
- Close access, stop older workers and test a database backup before upgrading. Start one worker first. Startup checks migrations and opens the economic journal. Planets previously assigned to both a player and a corporation become corporate, with the former player recorded as founder. Review the mapping before reopening.
- The default remains 100 base turns. For a day of storage at one turn every 120 seconds, set `BASE_TURNS=720` on all workers. Existing balances do not receive a free refill.
- Existing commands remain available. Send a request ID, season and applicable quote with new clients for retry, reset and price protection. Unknown fields and trailing JSON now fail validation. Protected reads recheck access. Competitive mode blocks the legacy reset.
- The production Compose override verifies the remote PostgreSQL server and its CA. The bundled local database profile remains intended for development. Builds enforce module verification. The optional standalone web server runs without root privileges.
- Review job lag and failures in `GET /api/admin/jobs`. Check `economic_discrepancies` after migration. Report discrepancies before making manual account changes.

[Configuration](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/CONFIGURATION.md) · [Migrations](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/MIGRATIONS.md) · [Command API](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/COMMANDS.md) · [Operations](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/OPERATIONS.md) · [Validation](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/VALIDATION_01.09.00.md)

## Rollback

Close ingress, stop all workers and preserve the upgraded database. Restore the pre-upgrade dump into a separate volume with the previous configuration and [01.07.01 image](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.00/docs/CONFIGURATION.md#rollback). Reconcile activity since the backup before reopening. An image-only downgrade cannot preserve the new ownership and accounting rules.
