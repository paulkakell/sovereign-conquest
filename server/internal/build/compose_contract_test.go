package build

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"

	"sovereignconquest/internal/config"
)

func releaseVersion(t *testing.T, root string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "VERSION"))
	if err != nil {
		t.Fatal(err)
	}
	version := strings.TrimSpace(string(data))
	if !regexp.MustCompile(`^[0-9]{2}\.[0-9]{2}\.[0-9]{2}$`).MatchString(version) {
		t.Fatalf("invalid VERSION %q", version)
	}
	if config.Version != version {
		t.Fatalf("API version %q differs from VERSION %q", config.Version, version)
	}
	return version
}

func TestComposeUsesMatchingGHCRImages(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	const repo = "ghcr.io/paulkakell/sovereign-conquest:"
	version := releaseVersion(t, root)
	image := repo + version
	dbImage := repo + "db-" + version
	imageDefault := `image: "${SC_IMAGE:-` + image + `}"`
	dbImageDefault := `image: "${SC_DB_IMAGE:-` + dbImage + `}"`

	composeBytes, err := os.ReadFile(filepath.Join(root, "docker-compose.yml"))
	if err != nil {
		t.Fatalf("read docker-compose.yml: %v", err)
	}
	envBytes, err := os.ReadFile(filepath.Join(root, ".env.example"))
	if err != nil {
		t.Fatalf("read .env.example: %v", err)
	}
	bind, err := os.ReadFile(filepath.Join(root, "deploy", "docker-compose.bind.yml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, required := range []string{imageDefault, dbImageDefault} {
		if !strings.Contains(string(bind), required) {
			t.Fatalf("docker-compose.bind.yml missing %q", required)
		}
	}

	compose := string(composeBytes)
	envExample := string(envBytes)

	for _, required := range []string{
		imageDefault,
		dbImageDefault,
		`pull_policy: "${SC_PULL_POLICY:-always}"`,
		`WEB_ROOT: "/app/web"`,
		`127.0.0.1:${WEB_PORT:-3000}:8080`,
		`127.0.0.1:${API_PORT:-8080}:8080`,
		"read_only: true",
		"no-new-privileges:true",
		"cap_drop:",
	} {
		if !strings.Contains(compose, required) {
			t.Fatalf("docker-compose.yml missing %q", required)
		}
	}

	for _, forbidden := range []string{
		"\n    build:\n",
		"\n  web:\n",
		"context: ./server",
		"context: ./web",
	} {
		if strings.Contains(compose, forbidden) {
			t.Fatalf("docker-compose.yml still contains build-era contract %q", forbidden)
		}
	}

	for _, required := range []string{
		"SC_IMAGE=" + image,
		"SC_DB_IMAGE=" + dbImage,
		"SC_PULL_POLICY=always",
		"WEB_PORT=3000",
		"API_PORT=8080",
	} {
		if !strings.Contains(envExample, required) {
			t.Fatalf(".env.example missing %q", required)
		}
	}
}
