#!/usr/bin/env bash
set -Eeuo pipefail

required_variables=(
  SC_IMAGE
  SC_EXPECTED_VERSION
  SC_HOST_PORT
  SC_NAME_PREFIX
  SC_DB_PASSWORD
  SC_JWT_SECRET
  SC_INITIAL_ADMIN_PASSWORD
)

for variable in "${required_variables[@]}"; do
  if [[ -z "${!variable:-}" ]]; then
    printf 'Required environment variable is missing: %s\n' "$variable" >&2
    exit 64
  fi
done

python3 scripts/test-api-startup.py

run_id="${GITHUB_RUN_ID:-$$}"
suffix="${run_id: -6}"
prefix="$(printf '%s' "$SC_NAME_PREFIX" | tr -c '[:alnum:]_.-' '-')"
prefix="${prefix:0:10}"
network="scnet-${prefix}-${suffix}"
db="scdb-${prefix}-${suffix}"
app="scapp-${prefix}-${suffix}"
username="${prefix}${suffix}"
username="${username:0:28}"

show_diagnostics() {
  local exit_code="$1"
  if [[ "$exit_code" -ne 0 ]]; then
    printf '\nRelease smoke test failed with exit code %s.\n' "$exit_code" >&2
    printf '\nDocker containers:\n' >&2
    docker ps -a --filter "name=${prefix}-${suffix}" >&2 || true
    if docker inspect "$db" >/dev/null 2>&1; then
      printf '\nPostgreSQL state:\n' >&2
      docker inspect --format '{{json .State}}' "$db" >&2 || true
      printf '\nPostgreSQL logs:\n' >&2
      docker logs "$db" >&2 || true
    fi
    if docker inspect "$app" >/dev/null 2>&1; then
      printf '\nApplication state:\n' >&2
      docker inspect --format '{{json .State}}' "$app" >&2 || true
      printf '\nApplication logs:\n' >&2
      docker logs "$app" >&2 || true
    fi
  fi
}

cleanup() {
  local exit_code=$?
  show_diagnostics "$exit_code"
  docker rm -f "$app" "$db" >/dev/null 2>&1 || true
  docker network rm "$network" >/dev/null 2>&1 || true
  if [[ -n "${certs:-}" ]]; then rm -rf -- "$certs"; fi
  exit "$exit_code"
}
certs=""
trap cleanup EXIT

wait_for_database() {
  local health state
  for _ in $(seq 1 120); do
    state="$(docker inspect --format '{{.State.Status}}' "$db" 2>/dev/null || printf 'missing')"
    if [[ "$state" == "exited" || "$state" == "dead" || "$state" == "missing" ]]; then
      printf 'PostgreSQL container entered state: %s\n' "$state" >&2
      return 1
    fi
    health="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$db" 2>/dev/null || printf 'missing')"
    if [[ "$health" == "healthy" ]]; then
      return 0
    fi
    sleep 1
  done
  printf 'PostgreSQL did not become healthy within the validation window.\n' >&2
  return 1
}

wait_for_application() {
  local state health
  for _ in $(seq 1 120); do
    state="$(docker inspect --format '{{.State.Status}}' "$app" 2>/dev/null || printf 'missing')"
    if [[ "$state" == "exited" || "$state" == "dead" || "$state" == "missing" ]]; then
      printf 'Application container entered state: %s\n' "$state" >&2
      return 1
    fi
    health="$(docker inspect --format '{{if .State.Health}}{{.State.Health.Status}}{{else}}none{{end}}' "$app" 2>/dev/null || printf 'missing')"
    if [[ "$health" == "none" || "$health" == "unhealthy" ]]; then
      printf 'Application Docker healthcheck failed: %s\n' "$health" >&2
      return 1
    fi
    if [[ "$health" == "healthy" ]] && curl --fail --silent --show-error "http://127.0.0.1:${SC_HOST_PORT}/api/readyz" >/dev/null 2>&1; then
      return 0
    fi
    sleep 1
  done
  printf 'Application did not become Docker-healthy and ready within the validation window.\n' >&2
  return 1
}

# A native probe must fail when no API is listening, without shell utilities.
if docker run --rm --network none "$SC_IMAGE" /app/sovereign-api healthcheck; then
  printf 'Native healthcheck unexpectedly passed without a running API.\n' >&2
  exit 1
fi

docker network create "$network" >/dev/null

# Exercise the same hostname and CA checks used by the production overlay.
certs="$(mktemp -d)"
openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj '/CN=Smoke-CA' \
  -addext 'basicConstraints=critical,CA:TRUE' \
  -keyout "$certs/ca.key" -out "$certs/ca.pem" 2>/dev/null
openssl req -new -newkey rsa:2048 -nodes -subj "/CN=$db" \
  -keyout "$certs/server.key" -out "$certs/server.csr" 2>/dev/null
printf 'subjectAltName=DNS:%s\nextendedKeyUsage=serverAuth\n' "$db" > "$certs/extensions"
openssl x509 -req -in "$certs/server.csr" -CA "$certs/ca.pem" -CAkey "$certs/ca.key" \
  -CAcreateserial -days 1 -out "$certs/server.pem" -extfile "$certs/extensions"
chmod 644 "$certs/ca.pem" "$certs/server.pem"

docker run --detach \
  --name "$db" \
  --network "$network" \
  --entrypoint bash \
  --volume "$(pwd)/docker/db:/opt/sc-db:ro" \
  --health-cmd='bash /opt/sc-db/check.sh' \
  --health-interval=1s \
  --health-timeout=3s \
  --health-start-period=1s \
  --health-retries=90 \
  --env POSTGRES_USER=sovereign \
  --env "POSTGRES_PASSWORD=$SC_DB_PASSWORD" \
  --env POSTGRES_DB=sovereign_conquest \
  --volume "$certs/server.key:/tmp/sc-server.key:ro" \
  --volume "$certs/server.pem:/tmp/sc-server.pem:ro" \
  postgres:16-alpine -ec '
    cp /tmp/sc-server.key /tmp/server.key
    chmod 600 /tmp/server.key
    chown postgres:postgres /tmp/server.key
    exec bash /opt/sc-db/entrypoint.sh postgres -c ssl=on -c ssl_cert_file=/tmp/sc-server.pem -c ssl_key_file=/tmp/server.key
  ' >/dev/null

wait_for_database

database_url="postgres://${db}:5432/?sslmode=verify-full"

docker run --detach \
  --name "$app" \
  --network "$network" \
  --read-only \
  --tmpfs /tmp:rw,size=32m,mode=1777 \
  --cap-drop ALL \
  --security-opt no-new-privileges \
  --health-interval=1s \
  --health-timeout=5s \
  --health-start-period=1s \
  --health-retries=90 \
  --publish "127.0.0.1:${SC_HOST_PORT}:8080" \
  --volume "$certs/ca.pem:/run/certs/postgres-ca.pem:ro" \
  --env PGSSLROOTCERT=/run/certs/postgres-ca.pem \
  --env SC_VERIFY_DB_IDENTITY=true \
  --env APP_ENV=production \
  --env "DATABASE_URL=$database_url" \
  --env PGUSER=sovereign \
  --env "PGPASSWORD=$SC_DB_PASSWORD" \
  --env PGDATABASE=sovereign_conquest \
  --env "JWT_SECRET=$SC_JWT_SECRET" \
  --env "ADMIN_SECRET=${SC_ADMIN_SECRET:-}" \
  --env INITIAL_ADMIN_USERNAME=admin \
  --env "INITIAL_ADMIN_PASSWORD=$SC_INITIAL_ADMIN_PASSWORD" \
  --env UNIVERSE_SECTORS=40 \
  --env PORT_TICK_SECONDS=0 \
  --env PLANET_TICK_SECONDS=0 \
  --env EVENT_TICK_SECONDS=0 \
  --env PROTECTORATE_TICK_SECONDS=0 \
  "$SC_IMAGE" >/dev/null

wait_for_application
[[ "$(docker inspect --format '{{.Config.User}}' "$app")" == '10001:10001' ]]
docker exec "$app" /app/sovereign-api healthcheck

base_url="http://127.0.0.1:${SC_HOST_PORT}"
curl --fail --silent --show-error "$base_url/api/readyz" | jq --exit-status '.ok == true' >/dev/null
curl --fail --silent --show-error "$base_url/api/livez" | jq --exit-status --arg version "$SC_EXPECTED_VERSION" '.ok == true and .version == $version' >/dev/null
curl --fail --silent --show-error "$base_url/api/version" | jq --exit-status --arg version "$SC_EXPECTED_VERSION" '.version == $version' >/dev/null
if [[ "${SC_EXPECT_WEB:-true}" == "true" ]]; then
  curl --fail --silent --show-error "$base_url/" | grep --fixed-strings "$SC_EXPECTED_VERSION" >/dev/null
fi

registration="$(curl --fail --silent --show-error \
  --header 'Content-Type: application/json' \
  --data "{\"username\":\"$username\",\"password\":\"Development-Only-Player-Password-2026!\"}" \
  "$base_url/api/register")"
token="$(jq --exit-status --raw-output '.token' <<<"$registration")"

curl --fail --silent --show-error \
  --header "Authorization: Bearer $token" \
  "$base_url/api/state" | jq --exit-status '.state.turns == 100 and .state.xp == 0 and .sector.is_protectorate == true' >/dev/null

curl --fail --silent --show-error \
  --header "Authorization: Bearer $token" \
  --header 'Content-Type: application/json' \
  --data '{"type":"SCAN"}' \
  "$base_url/api/command" | jq --exit-status '.ok == true and .state.turns == 99 and .state.xp == 10 and .sector.id == .state.sector_id' >/dev/null

SC_SMOKE_BASE_URL="$base_url" python3 scripts/test-api-passwords.py

printf 'Smoke test passed for %s on port %s.\n' "$SC_IMAGE" "$SC_HOST_PORT"
