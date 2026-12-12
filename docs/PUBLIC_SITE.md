# Public website and game portal

The public website and the game run in **separate Compose projects**. The website
links to the portal. Players sign in only on the portal. Website updates leave
the game, its database and its player sessions running. Both services use **01.10.01**.
Check [What’s new](https://sovereignconquest.org/docs/#release) for the
player instructions in this release. See the
[current game configuration](CONFIGURATION.md) for matching game and database tags.

| HTTPS host | Package | Image version | Host proxy target |
| --- | --- | --- | --- |
| [sovereignconquest.org](https://sovereignconquest.org/) | [Website on GHCR](https://github.com/users/paulkakell/packages/container/package/sovereign-conquest-site) | `01.10.01` | `http://127.0.0.1:3001` |
| [portal.sovereignconquest.org](https://portal.sovereignconquest.org/) | [Game on GHCR](https://github.com/users/paulkakell/packages/container/package/sovereign-conquest) | `01.10.01` | `http://127.0.0.1:3000` or `http://127.0.0.1:5000` for the tailored profile |

These loopback targets apply to a reverse proxy running on the Docker host.
For a proxy in a container, use [the network setup below](#npmplus-on-docker).
Both application containers listen on port 8080 internally.

## Deploy the website

The [public site mirror](https://github.com/users/paulkakell/packages/container/package/sovereign-conquest?tag=site-01.10.01) is the default website source. Its distinct `site-` tag points to the same manifest as `ghcr.io/paulkakell/sovereign-conquest-site:01.10.01`. The dedicated package may require GitHub access. The release workflow checks anonymous access to the mirror and verifies the digest before the shared release is finalized. Pulling either image does not restart a service.

```bash
docker pull ghcr.io/paulkakell/sovereign-conquest:site-01.10.01
```

From the repository root, run these Bash commands. The website requires only
[its Compose file](../public-site/compose.yml). It needs no database, secrets,
application volumes or game configuration. Keep the portal's existing project
name, database and environment file separate.

```bash
site=(docker compose -p sovereign-conquest-site --env-file /dev/null -f public-site/compose.yml)
"${site[@]}" config --quiet
"${site[@]}" pull site
"${site[@]}" up -d --wait site
"${site[@]}" ps
"${site[@]}" exec site /app/sovereign-site healthcheck
curl -fsS http://127.0.0.1:3001/healthz
```

The container runs as `10001:10001` with a read-only filesystem, dropped Linux
capabilities, no privilege escalation and bounded logs. Its image includes the
native health check. Use the host for shell commands.

| Website variable | Default | Example use |
| --- | --- | --- |
| `SITE_PORT` | `3001` | `export SITE_PORT=3101` if 3001 is occupied. Adjust the host proxy and checks accordingly. |
| `SITE_IMAGE` | `ghcr.io/paulkakell/sovereign-conquest:site-01.10.01` | Pin a verified digest or use `ghcr.io/paulkakell/sovereign-conquest-site:01.10.01` with package access. |

The site has no database connection or runtime calls to the portal.

```mermaid
flowchart TD
  A["HTTPS reverse proxy"] -->|sovereignconquest.org| B["Public site on port 8080"]
  A -->|portal.sovereignconquest.org| C["Game client and API on port 8080"]
  C --> D["PostgreSQL 16"]
```

Export overrides before running Compose. For a persistent installation put
them in a site-only environment file outside the source tree and replace
`--env-file /dev/null` with its path in all commands. The game continues to use
`SC_IMAGE`, `SC_DB_IMAGE` (bundled database only) and `WEB_PORT`. For example, set `WEB_PORT=5000` in the tailored
game profile. See [game deployment and production database TLS](CONFIGURATION.md#required-production-settings)
before starting or upgrading the portal.

## Route the two hosts

1. Point DNS for the apex domain and the portal subdomain at the reverse proxy. Publish IPv6 records only if both routes work over IPv6.
2. Create one proxy host per row in the table. Set the upstream scheme to HTTP on the private path, preserve the incoming host and request path, and forward each host's entire path space to its own service. Keep the portal's `/api/` paths on the portal.
3. Install a trusted certificate covering both names or one certificate for each. Verify both HTTPS endpoints, then enable HTTP-to-HTTPS redirects. Expose only the reverse proxy's web ports to the Internet. Keep PostgreSQL private.
4. Leave cross-origin API access disabled. Do not forward portal credentials to the public site, enable parent-domain session cookies or pass tokens in links. Disable proxy caching on the portal's API and authenticated responses. Keep `TRUST_PROXY_HEADERS=false` unless all direct access is restricted and the proxy replaces untrusted forwarding headers.

If the game previously occupied the apex domain, confirm portal login and
existing player data first. A new origin has separate browser storage. Existing
players sign in again with their current accounts. Check bookmarks and any
proxy or CDN rules that previously sent all traffic to the game.

### NPMplus on Docker

Inside NPMplus, `127.0.0.1` refers to the proxy container. If NPMplus already
uses the trusted `containers-external` network from the tailored game profile,
add this website-only overlay. Save it outside the checkout, for example at
`/dockershare/containers/conquest-site/proxy.yml`.

```yaml
services:
  site:
    networks:
      proxy:
        aliases:
          - sovereign-conquest-public
networks:
  proxy:
    external: true
    name: containers-external
```

```bash
docker network inspect containers-external --format '{{.Name}}'
site=(docker compose -p sovereign-conquest-site --env-file /dev/null -f public-site/compose.yml -f /dockershare/containers/conquest-site/proxy.yml)
"${site[@]}" config --quiet
"${site[@]}" up -d --wait site
```

Use the same two website files for subsequent updates and rollback. In
NPMplus, route the apex host to `sovereign-conquest-public` on port `8080`.
Route the portal to the game API's unique network name on port `8080`. Use
`api` only when that alias belongs exclusively to the game on this network.
Keep the database off the shared network. If other containers on the network
are untrusted, create a dedicated proxy network for each upstream instead.

## Verify and troubleshoot

```bash
curl -fsS https://sovereignconquest.org/healthz
curl -fsSI https://sovereignconquest.org/ | grep -i '^x-site-version:'
curl -fsS -o /dev/null https://sovereignconquest.org/docs/
curl -fsS -o /dev/null https://sovereignconquest.org/roadmap/
curl -fsS https://sovereignconquest.org/ | grep -F 'https://portal.sovereignconquest.org'
curl -fsS https://portal.sovereignconquest.org/api/readyz
curl -fsS https://portal.sovereignconquest.org/api/version
curl -sS -o /dev/null -w '%{http_code}\n' https://sovereignconquest.org/api/version
"${site[@]}" logs --tail=50 site
```

The site should report `X-Site-Version: 01.10.01` and the portal should report
`01.10.01` for this release. The last HTTP request should return 404. If it returns game JSON, remove any shared API
location on the apex proxy. For a 502, check the upstream name and port from
the proxy's own network. Open the play link in a browser, check the hostname
before entering credentials and verify the current player's saved progress.
Verify that the public walkthrough opens without signing in and that
its section links reach the intended instructions on both desktop and
mobile. Monitor website health and portal readiness separately.

## Build and release

The [website workflow](../.github/workflows/public-site.yml) uses the repository
root as its Docker build context. The [allowlist](../public-site/Dockerfile.dockerignore)
limits inputs to the site, its Go module and the shared version files. The server
embeds [VERSION](../VERSION) and fills in the release number before computing
page ETags. No version lookup crosses the network. Run these commands from the
repository root to try a local build on an unused loopback port.

```bash
docker build --pull -f public-site/Dockerfile -t sovereign-conquest-site:local .
docker run --rm --read-only --cap-drop ALL --security-opt no-new-privileges:true \
  -p 127.0.0.1:3101:8080 sovereign-conquest-site:local
```

In a second shell, check `curl -fsS http://127.0.0.1:3101/healthz`. Stop the test
with Ctrl+C.

### Prepare each release

1. Advance the root `VERSION` in `xx.xx.xx` format. Match the API version, portal badges, asset URLs and game, database and website Compose defaults to it. A site-only fix uses the next patch number.
2. Update the [public guide](../public-site/static/docs/index.html) under **What’s new**. For a feature, show where to find it, what to do and how to recognize success. For a maintenance patch, explain the impact on existing players. Keep the detailed instructions, examples and in-game Help consistent.
3. Update **Available now** on the [public roadmap](../public-site/static/roadmap/index.html) and the [development roadmap](ROADMAP.md). Keep future work separate. Use `{{VERSION}}` for the current number on public pages. Only planned milestones have literal version targets.
4. Add one `docs/RELEASE_NOTES_xx.xx.xx.md` covering all images, update the changelog and run `BASE_SHA=$(git rev-parse origin/main) node scripts/site-release-check.cjs` from the feature branch. The checks compare the current guide and milestone with the base commit. Changing only numbers, links or formatting fails validation.
5. After a merge, check the five workflows on the same main commit. CI, Build Validation and Database Startup must succeed before website promotion. The game publisher waits for those checks and the website. The finalizer verifies both publishers and creates one Git tag and GitHub release, such as `v01.10.01`. Scheduled image refreshes do not create releases.

Deploy both Compose projects using the numbered images after publication.
Existing image pins remain in effect until you update them. The dedicated
site package retains its moving `main` and immutable `sha-<first 12 commit characters>`
tags. Historical website tags remain available for rollback.

## Update and rollback

Before replacing a healthy website, save its immutable image reference and
the current website configuration. Check that the recorded digest matches
the approved website package.

```bash
running_id=$(docker inspect --format '{{.Image}}' "$("${site[@]}" ps -q site)")
docker image inspect --format '{{range .RepoDigests}}{{println .}}{{end}}' "$running_id"
```

For an update, set `SITE_IMAGE` to the approved release reference, then run
`"${site[@]}" pull site` and `"${site[@]}" up -d --wait site`. Keep the
previous digest available until the new version passes both local and public
checks. To restore the website paired with game 01.10.00, use the saved digest
for the last independently numbered website image,
`ghcr.io/paulkakell/sovereign-conquest:site-01.01.00`. Place the 64-character
digest, without the `sha256:` prefix, in `PREVIOUS_SITE_SHA256`.

```bash
export SITE_IMAGE="ghcr.io/paulkakell/sovereign-conquest@sha256:${PREVIOUS_SITE_SHA256:?Set the previous website mirror digest}"
"${site[@]}" pull site
"${site[@]}" up -d --wait site
"${site[@]}" exec site /app/sovereign-site healthcheck
```

Persist the restored image reference in the site-only environment file
if applicable. For a first deployment without a previous image, revert
the apex proxy route and stop the website with `"${site[@]}" stop site`.
The portal and database have their own [rollback procedure](CONFIGURATION.md#rollback).
