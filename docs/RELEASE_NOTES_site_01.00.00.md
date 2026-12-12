# Sovereign Conquest website 01.00.00

This first website release adds an illustrated introduction, a roadmap and a pilot guide at [sovereignconquest.org](https://sovereignconquest.org/). Play links point to [portal.sovereignconquest.org](https://portal.sovereignconquest.org/). The game remains on [01.09.00](https://github.com/paulkakell/sovereign-conquest/releases/tag/v01.09.00).

## Containers

| Service | GHCR package | Public pull command |
| --- | --- | --- |
| Website | [Dedicated package](https://github.com/users/paulkakell/packages/container/package/sovereign-conquest-site) and [public mirror](https://github.com/users/paulkakell/packages/container/package/sovereign-conquest?tag=site-01.00.00) | `docker pull ghcr.io/paulkakell/sovereign-conquest:site-01.00.00` |
| Game | [Game package](https://github.com/users/paulkakell/packages/container/package/sovereign-conquest?tag=01.09.00) | `docker pull ghcr.io/paulkakell/sovereign-conquest:01.09.00` |

The mirror is verified against `ghcr.io/paulkakell/sovereign-conquest-site:01.00.00`. The dedicated package may require GitHub permissions. Site credentials, database access and migrations are unnecessary.

## Installation

Use the [website Compose file](https://github.com/paulkakell/sovereign-conquest/blob/site-v01.00.00/public-site/compose.yml) and [proxy guide](https://github.com/paulkakell/sovereign-conquest/blob/site-v01.00.00/docs/PUBLIC_SITE.md). Publishing the package leaves DNS and proxy routes unchanged. If the game previously ran at the apex domain, verify the portal first. Players will sign in again on the new origin.

The website serves local artwork and fonts, runs as UID 10001 and supports a read-only filesystem. Check `/healthz` and the `X-Site-Version` response header. To undo the first installation, restore the prior apex proxy route and stop only the site service. Leave game storage intact.

## Checks and commit notes

Browser checks covered all three pages at widths from 320 to 1,440 pixels, mobile navigation, internal links, both clipboard commands and isolation from third-party resources. Server tests cover route restrictions, content types, cache validators, security headers and health checks. The site workflow compares the tested image configuration with the published manifest.

```text
Publish the independent Sovereign Conquest website 01.00.00

Add an illustrated homepage, roadmap, guides and links to the game and GitHub.
Provide an isolated, non-root site container and a verified public GHCR mirror.
Document DNS, proxy routing, health checks and rollback for both services.
```

[Website source](https://github.com/paulkakell/sovereign-conquest/commit/f4aca2bce7e04f9c12678140d2a286d257404988) · [Release workflow and tests](https://github.com/paulkakell/sovereign-conquest/commit/cf8969c58e2db414a20258dfe84e6d7ce859ef4f)
