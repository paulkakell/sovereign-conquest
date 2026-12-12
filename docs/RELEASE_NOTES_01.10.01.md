# Sovereign Conquest 01.10.01

The game, public website and bundled database now share one release number.
This fixes the mismatch players saw after [the first-trade update](https://github.com/paulkakell/sovereign-conquest/pull/56)
(`0d78898`). Your ship, cargo, credits and progress carry over.

## For pilots

- Select **What’s new** on the homepage for [instructions for this release](https://sovereignconquest.org/docs/#release). If your server shows an older number, use its in-game Help.
- Practice a trade or pick up an existing cargo run. The [roadmap](https://sovereignconquest.org/roadmap/) lists freight jobs and the first expedition as planned for 01.11.00. This patch leaves trade rules unchanged.

## For operators

Use the same number for all three images, preserving the existing Compose projects, environment files and data volumes.

```bash
docker pull ghcr.io/paulkakell/sovereign-conquest:01.10.01
docker pull ghcr.io/paulkakell/sovereign-conquest:db-01.10.01
docker pull ghcr.io/paulkakell/sovereign-conquest:site-01.10.01
```

The dedicated `ghcr.io/paulkakell/sovereign-conquest-site:01.10.01` package serves the same website image as the public mirror. Check any `SC_IMAGE`, `SC_DB_IMAGE` and `SITE_IMAGE` overrides. Follow the [game upgrade](https://github.com/paulkakell/sovereign-conquest/blob/v01.10.01/docs/CONFIGURATION.md#upgrading-to-011001) and [website upgrade](https://github.com/paulkakell/sovereign-conquest/blob/v01.10.01/docs/PUBLIC_SITE.md#update-and-rollback) steps. Verify that the portal’s `/api/version`, website’s `X-Site-Version` header and page footer all show 01.10.01.

**Build and release automation changes.** Use `docker build -f public-site/Dockerfile .` at the repository root. Read the root `VERSION` and follow Git tag `v01.10.01`. The separate website version file, Git tags and release notes are retired for new builds. The website keeps its existing image names. Publication requires matching validation and both publishers on the same main commit.

**Compatibility and rollback.** No new dependencies, API fields, schema changes or credentials. To roll back, use the prior game and database images `01.10.00` and `db-01.10.00` with website `site-01.01.00`. Keep the database volume. Historical tags remain unchanged.

## Commit notes

```text
01.10.01 Unify the game and public site release
Embed the root version in the website and publish one tag and set of notes.
Require updated player instructions and a current roadmap for each release.
Keep separate deployments and preserve the previous images for rollback.
```
