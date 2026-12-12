#!/usr/bin/env bash
# Promote only a scanned and tested local image. Database and API aliases
# share one package, but each has separate tags, inventories and evidence.
set -euo pipefail
case "${1:-}" in
  combined) prefix='' ;;
  database) prefix='db-' ;;
  *) echo 'Usage: publish-image.sh {database|combined}' >&2; exit 64 ;;
esac
inventory="container-security/$1-inventory.json"
evidence="container-security/${prefix}published"
candidate="$IMAGE:${prefix}sha-$SHORT_SHA-$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT"
validated_id="$(jq -er '.image_id' "$inventory")"
config_digest="$(jq -er '.config_digest' "$inventory")"
[[ "$config_digest" =~ ^sha256:[0-9a-f]{64}$ ]]
[[ "$(docker image inspect --format '{{.Id}}' "$candidate")" == "$validated_id" ]]
docker push "$candidate"
docker buildx imagetools inspect "$candidate" --format '{{json .Manifest}}' > "$evidence-descriptor.json"
digest="$(jq -er '.digest' "$evidence-descriptor.json")"
[[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]
docker buildx imagetools inspect "$IMAGE@$digest" --raw > "$evidence-manifest.json"
printf '%s  %s\n' "${digest#sha256:}" "$evidence-manifest.json" | sha256sum --check -
if ! jq --exit-status --arg expected "$config_digest" '
  .schemaVersion == 2 and (.layers | type == "array" and length > 0) and
  (.mediaType == "application/vnd.oci.image.manifest.v1+json" or
   .mediaType == "application/vnd.docker.distribution.manifest.v2+json") and
  .config.digest == $expected' "$evidence-manifest.json" >/dev/null; then
  printf 'Registry manifest does not match the validated image configuration.\n' >&2
  exit 1
fi
# Promote the verified single-platform manifest without wrapping it in an index.
# Only an explicit registry not-found result permits creating a new
# immutable alias. Network errors and malformed replies stop promotion.
existing_digest() {
  local ref="$IMAGE:$prefix$1" result
  if result="$(docker buildx imagetools inspect "$ref" --format '{{json .Manifest}}' 2>&1)"; then
    jq -er '.digest | select(test("^sha256:[0-9a-f]{64}$"))' <<< "$result"
  elif [[ "$result" != "ERROR: $ref: not found" ]]; then
    printf 'Could not verify existing registry reference %s.\n' "$ref" >&2
    return 1
  fi
}

tags=(main)
if [[ "$GITHUB_EVENT_NAME" != schedule ]]; then
  numbered="$(existing_digest "$VERSION")"
  source="$(existing_digest "sha-$SHORT_SHA")"
  if [[ -n "$numbered" ]]; then
    if [[ "$numbered" != "$source" ]]; then
      printf 'Numeric version is already reserved by a different source.\n' >&2
      exit 1
    fi
    printf 'Retaining release image %s at %s.\n' "$VERSION" "$numbered"
  elif [[ -n "$source" && "$source" != "$digest" ]]; then
    printf 'Source tag conflict. Refusing to move an immutable alias.\n' >&2
    exit 1
  elif [[ -n "$source" ]]; then
    tags=("$VERSION" main)
  else
    tags=("sha-$SHORT_SHA" "$VERSION" main)
  fi
fi
for tag in "${tags[@]}"; do
  tag="$prefix$tag"
  docker buildx imagetools create --prefer-index=false --tag "$IMAGE:$tag" "$IMAGE@$digest"
  alias_digest="$(docker buildx imagetools inspect "$IMAGE:$tag" --format '{{json .Manifest}}' | jq -er '.digest')"
  if [[ "$alias_digest" != "$digest" ]]; then
    printf 'Published tag %s does not match the verified manifest.\n' "$tag" >&2
    exit 1
  fi
done
echo "digest=$digest" >> "$GITHUB_OUTPUT"
printf '%s@%s\n' "$IMAGE" "$digest" > "$evidence-digest.txt"
