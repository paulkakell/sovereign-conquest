package build

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGHCRPublishWorkflowBuildsAndValidatesReleaseImage(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}

	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	workflowPath := filepath.Join(repoRoot, ".github", "workflows", "publish-ghcr.yml")
	bs, err := os.ReadFile(workflowPath)
	if err != nil {
		t.Fatalf("read .github/workflows/publish-ghcr.yml: %v", err)
	}

	workflow := string(bs)
	publishBytes, err := os.ReadFile(filepath.Join(repoRoot, "scripts", "publish-image.sh"))
	if err != nil {
		t.Fatal(err)
	}
	publisher := string(publishBytes)
	for _, want := range []string{
		"name: Publish GHCR Image",
		"workflow_dispatch:",
		"branches: [main]",
		"if: github.ref == 'refs/heads/main'",
		"version=\"$(tr -d '\\r\\n' < VERSION)\"",
		"image=\"ghcr.io/${GITHUB_REPOSITORY,,}\"",
		"actions/checkout@v5",
		"docker/setup-buildx-action@v4",
		"docker/login-action@v3",
		"docker/build-push-action@v6",
		"context: .",
		"file: ./Dockerfile",
		"${{ steps.release.outputs.candidate }}",
		"actions/attest-build-provenance@v4",
		"aquasecurity/trivy-action@v0.36.0",
		"bash scripts/release-smoke.sh",
		"SC_IMAGE=sovereign-conquest-api:release-validation SC_EXPECT_WEB=false",
		"python3 scripts/container-security-check.py inventory",
		"python3 scripts/container-security-check.py vulnerabilities",
		"severity: UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL",
		"ignore-unfixed: false",
		"TRIVY_IGNOREFILE: /dev/null",
		"load: true",
		"pull: true",
		"trivy convert --format cyclonedx",
		"actions/upload-artifact@v4",
		"file: ./docker/db/Dockerfile",
		"tags: ${{ steps.release.outputs.db_candidate }}",
		"db_candidate=$image:db-sha-$short_sha-$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT",
		"database-sbom.cdx.json container-security/database-trivy.json",
	} {
		if !strings.Contains(workflow, want) {
			t.Fatalf("GHCR publish workflow missing %q", want)
		}
	}

	for _, forbidden := range []string{"push: true", "ignore-unfixed: true", "continue-on-error: true", "docker push --quiet", "docker tag \"$candidate\""} {
		if strings.Contains(workflow, forbidden) || strings.Contains(publisher, forbidden) {
			t.Fatalf("publish workflow permits unsafe pre-validation behavior: %q", forbidden)
		}
	}

	// Publication must consume the validated image instead of rebuilding after checks.
	remaining := workflow
	for _, step := range []string{
		"python3 scripts/go_builder.py",
		"- name: Build database release candidate",
		"- name: Validate database recovery before publishing candidates",
		"SC_DB_IMAGE: ${{ steps.release.outputs.db_candidate }}",
		"python3 scripts/test-db-startup.py",
		"- name: Build combined release candidate",
		"- name: Build standalone API release candidate",
		"- name: Verify both API runtime inventories",
		`database-inventory "${{ steps.release.outputs.db_candidate }}" > container-security/database-inventory.json`,
		`inventory "$CANDIDATE_IMAGE" > container-security/combined-inventory.json`,
		"- name: Scan database release candidate",
		"image-ref: ${{ steps.release.outputs.db_candidate }}",
		"output: container-security/database-trivy.json",
		"- name: Scan combined release candidate",
		"image-ref: ${{ steps.release.outputs.candidate }}",
		"output: container-security/combined-trivy.json",
		"- name: Scan standalone API release candidate",
		"- name: Export SBOMs and enforce container vulnerability policy",
		"database-vulnerabilities container-security/database-trivy.json",
		"vulnerabilities container-security/combined-trivy.json",
		"- name: Smoke-test both release candidates",
		"SC_DB_IMAGE: ${{ steps.release.outputs.db_candidate }}",
		"SC_IMAGE: ${{ steps.release.outputs.candidate }}",
		"await waitForChecks({ github, context, core, requireSite: true });",
		"- name: Log in to GHCR after validation",
		"- name: Push validated database image",
		"bash scripts/publish-image.sh database",
		"- name: Push validated release image",
		"bash scripts/publish-image.sh combined",
		"- name: Attest validated database provenance",
		"subject-digest: ${{ steps.push_db.outputs.digest }}",
		"- name: Attest validated image provenance",
		"subject-digest: ${{ steps.push.outputs.digest }}",
	} {
		_, rest, found := strings.Cut(remaining, step)
		if !found {
			t.Fatalf("publish workflow step missing or out of order: %q", step)
		}
		remaining = rest
	}
	// Both promotions use the same verification code, with distinct tag and evidence prefixes.
	remaining = publisher
	for _, command := range []string{
		`combined) prefix=''`,
		`database) prefix='db-'`,
		`inventory="container-security/$1-inventory.json"`,
		`evidence="container-security/${prefix}published"`,
		`candidate="$IMAGE:${prefix}sha-$SHORT_SHA-$GITHUB_RUN_ID-$GITHUB_RUN_ATTEMPT"`,
		`validated_id="$(jq -er '.image_id' "$inventory")"`,
		`config_digest="$(jq -er '.config_digest' "$inventory")"`,
		`[[ "$(docker image inspect --format '{{.Id}}' "$candidate")" == "$validated_id" ]]`,
		`docker push "$candidate"`,
		`docker buildx imagetools inspect "$candidate" --format '{{json .Manifest}}'`,
		`digest="$(jq -er '.digest' "$evidence-descriptor.json")"`,
		"docker buildx imagetools inspect \"$IMAGE@$digest\" --raw",
		"sha256sum --check -",
		".config.digest == $expected",
		`local ref="$IMAGE:$prefix$1"`,
		`if [[ "$GITHUB_EVENT_NAME" != schedule ]]`,
		`numbered="$(existing_digest "$VERSION")"`,
		`for tag in "${tags[@]}"`,
		`tag="$prefix$tag"`,
		"docker buildx imagetools create --prefer-index=false --tag \"$IMAGE:$tag\" \"$IMAGE@$digest\"",
		"docker buildx imagetools inspect \"$IMAGE:$tag\"",
		"if [[ \"$alias_digest\" != \"$digest\" ]]",
		"echo \"digest=$digest\" >> \"$GITHUB_OUTPUT\"",
	} {
		_, rest, found := strings.Cut(remaining, command)
		if !found {
			t.Fatalf("release aliases must follow registry verification; missing or out of order: %q", command)
		}
		remaining = rest
	}

	legacyPath := filepath.Join(repoRoot, ".github", "workflows", "docker-image.yml")
	if _, err := os.Stat(legacyPath); !os.IsNotExist(err) {
		t.Fatalf("legacy workflow should be absent; stat error=%v", err)
	}
}
