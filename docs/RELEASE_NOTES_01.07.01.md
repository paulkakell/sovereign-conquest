# Sovereign Conquest 01.07.01

## Security and publishing

The old builder compiled Go 1.27.1 into the API. Four high-severity standard
library findings blocked image publication. Both builders now use Go 1.27.5.
CI and CodeQL use the same verified version. The release updates chi, JWT,
pgx and x/crypto and keeps the existing scanner thresholds.

The publisher verifies the local image ID before push, compares the remote
configuration with the saved configuration, and promotes the verified manifest
by digest. The image includes the API and web client.

```bash
docker pull ghcr.io/paulkakell/sovereign-conquest:01.07.01
```

## Gameplay fixes

- Full buying ports consume stock again. Selling ports replenish up to capacity.
- Free commands, including corporation chat, membership and banking, give zero XP. Existing XP and ranks remain intact.
- Corporation chat writes one entry per current member. A delivery failure rolls back the message. Commands check required writes and commit before reporting success.
- PostgreSQL coordinates port, planet, event and Protectorate jobs. Staggered workers cannot apply the same scheduled update twice. After downtime, each due job runs once.

## Upgrade and recovery

No API, CLI or configuration fields changed. Back up PostgreSQL, update any
existing `SC_IMAGE` override and stop all old API workers. Start one new worker
to create the additive `scheduled_jobs` table. Check `/api/readyz`, `/api/version`,
login and game state before adding workers with identical tick settings.
No universe reset is required.

For emergency recovery, stop the new workers and run one 01.07.00 instance
with the previous configuration. Keep the table and volumes. The old image
retains the four high-severity findings. See the
[upgrade and rollback guide](https://github.com/paulkakell/sovereign-conquest/blob/v01.07.01/docs/CONFIGURATION.md#upgrading-to-010701)
and [validation record](https://github.com/paulkakell/sovereign-conquest/blob/v01.07.01/docs/VALIDATION_01.07.01.md).
