#!/bin/sh
# Build helper for the sovereign-api Docker image.
#
# This script exists so the Dockerfile can stay small enough that build UIs
# (Portainer/remote builders) don't truncate the actionable Go error output.

set -eu

log() {
  # Log to stderr so it remains visible even when stdout is buffered.
  printf '%s\n' "$*" >&2
}

sanitize_dns_list() {
  # Accept space-separated or comma-separated lists.
  # Also tolerate surrounding quotes that some .env parsers include.
  # Example accepted inputs:
  #   1.1.1.1 8.8.8.8
  #   "1.1.1.1 8.8.8.8"
  #   1.1.1.1,8.8.8.8
  printf '%s' "${1:-}" | tr ',' ' ' | tr -d '"' | tr -d "'"
}

apply_build_dns() {
  dns_list="$(sanitize_dns_list "${1:-}")"
  if [ -z "${dns_list}" ]; then
    return 0
  fi

  log "Overriding build-time DNS: ${dns_list}"
  # Some builder sandboxes mount /etc/resolv.conf read-only. Treat this as best-effort.
  if ! ( : > /etc/resolv.conf ) 2>/dev/null; then
    log "WARN: /etc/resolv.conf is not writable in this build environment; skipping SC_BUILD_DNS override."
    return 0
  fi
  for ns in ${dns_list}; do
    # Only write tokens that look like IPv4/IPv6 literals.
    case "${ns}" in
      *.*|*:*)
        echo "nameserver ${ns}" >> /etc/resolv.conf 2>/dev/null || true
        ;;
    esac
  done
  log "Build-time DNS (/etc/resolv.conf):"
  cat /etc/resolv.conf >&2 || true
}

# Optional: override build-time DNS inside the build container.
if [ -n "${SC_BUILD_DNS:-}" ]; then
  apply_build_dns "${SC_BUILD_DNS}"
fi

use_vendor=0
if [ "${SC_USE_VENDOR:-0}" = "1" ] || [ -f vendor/modules.txt ]; then
  use_vendor=1
fi

if [ "${use_vendor}" = "1" ] && [ ! -f vendor/modules.txt ]; then
  log "ERROR: Vendored build requested but vendor/modules.txt is missing."
  log "Run 'cd ./server && go mod vendor' (with network) and rebuild."
  exit 1
fi

log "USE_VENDOR=${use_vendor}"

if [ "$use_vendor" = "1" ]; then
  modflag="-mod=vendor"
else
  # Never weaken the caller's verification policy after a network failure.
  # Keep proxy URLs, module credentials and raw network errors out of CI logs.
  if [ "${GOSUMDB:-}" = off ]; then
    log "ERROR: Network builds require checksum verification. Use scoped GOPRIVATE/GONOSUMDB for private modules."
    exit 1
  fi
  if ! go mod download 2>/dev/null || ! go mod verify >/dev/null 2>&1; then
    log "ERROR: Could not download and verify Go modules. Check DNS, proxy and checksum connectivity, or restore the vendor tree."
    exit 1
  fi
  modflag="-mod=readonly"
fi

mkdir -p /out
log "Building sovereign-api (${modflag})..."
if ! CGO_ENABLED=0 GOOS=linux GOPROXY=off go build "${modflag}" -trimpath -buildvcs=false -o /out/sovereign-api ./cmd/api; then
  log "ERROR: API compilation failed. Check source and verified dependencies."
  exit 1
fi
