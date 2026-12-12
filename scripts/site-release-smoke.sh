#!/usr/bin/env bash
set -euo pipefail

image="${1:?Specify the site image}"
[[ "$(docker inspect --format '{{.Config.User}}' "$image")" == '10001:10001' ]]
container="$(docker run --detach --read-only --cap-drop ALL --security-opt no-new-privileges \
  --publish 127.0.0.1::8080 "$image")"
trap 'docker rm -f "$container" >/dev/null' EXIT
url="http://$(docker port "$container" 8080/tcp)"
[[ "$url" =~ ^http://127\.0\.0\.1:[0-9]+$ ]]
[[ "$(curl --retry 12 --retry-connrefused --retry-delay 1 --max-time 5 -fsS "$url/healthz")" == ok ]]
docker exec "$container" /app/sovereign-site healthcheck
version="$(cat VERSION)"
headers="$(curl --max-time 5 -fsSI "$url/" | tr -d '\r')"
grep -Fxiq "X-Site-Version: $version" <<< "$headers"
grep -Fiq "Content-Security-Policy: default-src 'none'" <<< "$headers"
[[ "$(curl --max-time 5 -sS -o /dev/null -w '%{http_code}' "$url/api/version")" == 404 ]]
for page in / /docs/ /roadmap/; do
  html="$(curl --max-time 5 -fsS "$url$page")"
  grep -Fq "Release $version</a>" <<< "$html"
  grep -iq '<title' <<< "$html"
  grep -iq 'Sovereign Conquest' <<< "$html"
done
