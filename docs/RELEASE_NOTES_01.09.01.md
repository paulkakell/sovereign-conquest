# Sovereign Conquest 01.09.01

PostgreSQL can now start from the published images and Compose settings alone.
The database image includes `entrypoint.sh`, `check.sh` and `reconcile.sh`.
This fixes the restart loop reporting `/opt/sc-db/entrypoint.sh: No such file or directory`
when deploying through Dockhand or another stack editor without a repository checkout.

| Service | GHCR image |
| --- | --- |
| Game and API | `ghcr.io/paulkakell/sovereign-conquest:01.09.01` |
| Local PostgreSQL 16 | `ghcr.io/paulkakell/sovereign-conquest:db-01.09.01` |

The database image rebuilds the upstream `gosu` 1.20 helper with Go 1.27.5.
It checks access to all three scripts as the PostgreSQL user during the build.

The patch adds no schema migration or gameplay changes. The separate public
website stays on 01.00.00 and may still link to the 01.09.00 game package
until its next release. Production deployments using external
PostgreSQL should keep the TLS overlay and update only the API.

## Upgrade the bundled database

1. Close player access, stop API workers and verify a PostgreSQL backup. Record the current project name, data mount, images and private settings. Keep the existing volume or bind at `/var/lib/postgresql/data`.
2. Update both services in the existing stack. Use the [root Compose file](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.01/docker-compose.yml) for named volumes or the [bind example](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.01/deploy/docker-compose.bind.yml) for the conquest data directory. Preserve custom networks, ports and database identifiers. Check `SC_IMAGE` and `SC_DB_IMAGE` for overrides.
3. **Remove old mounts and inline configs targeting `/opt/sc-db` or its files.** They hide the packaged scripts. Remove custom database entrypoint and command overrides from the previous profile. Keep the health check. If the website uses port 3001, choose an unused game port such as `WEB_PORT=5000`.
4. Pull both images and redeploy. Check for `credentials_verified` and a healthy database. Confirm `/api/readyz` succeeds, `/api/version` reports `01.09.01` and existing players can see their saved progress before reopening the game.

For rollback to 01.09.00, stop the updated stack, retain the data, and restore
the previous image references, settings and Compose file together with its
matching host scripts. Never run two servers on the same data directory.
For older releases, follow the [migration and recovery guide](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.01/docs/MIGRATIONS.md).

[Dockhand upgrade steps](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.01/docs/DATABASE_STARTUP.md#upgrade-an-existing-dockhand-stack) · [Configuration and production TLS](https://github.com/paulkakell/sovereign-conquest/blob/v01.09.01/docs/CONFIGURATION.md)
