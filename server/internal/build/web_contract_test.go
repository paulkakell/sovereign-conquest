package build

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCompatibilityAssetsAreShipped(t *testing.T) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", "..", ".."))
	version := releaseVersion(t, root)

	index, err := os.ReadFile(filepath.Join(root, "web", "static", "index.html"))
	if err != nil {
		t.Fatalf("read index.html: %v", err)
	}
	bugPage, err := os.ReadFile(filepath.Join(root, "web", "static", "bug.html"))
	if err != nil {
		t.Fatalf("read bug.html: %v", err)
	}
	compat, err := os.ReadFile(filepath.Join(root, "web", "static", "compat-010601.js"))
	if err != nil {
		t.Fatalf("read compatibility script: %v", err)
	}

	shell := string(index)
	bug := string(bugPage)
	client := string(compat)
	for _, required := range []string{
		`/compat-010601.js?v=` + version + `"`,
		`/app.js?v=` + version + `"`,
		`/admin-users.js?v=` + version + `"`,
		`/style.css?v=` + version + `"`,
		"/bug.html",
		`<small>v<span id="ver">` + version + `</span>`,
	} {
		if !strings.Contains(shell, required) {
			t.Fatalf("index.html missing %q", required)
		}
	}
	for _, required := range []string{
		"correctedCommandPayload",
		"normalizePayload",
		"showPasswordChange",
	} {
		if !strings.Contains(client, required) {
			t.Fatalf("compatibility script missing %q", required)
		}
	}
	for _, required := range []string{
		`/bug.js?v=` + version + `"`,
		`/style.css?v=` + version + `"`,
		`id="bugVersion">v` + version + `</div>`,
	} {
		if !strings.Contains(bug, required) {
			t.Fatalf("bug.html missing %q", required)
		}
	}
	for _, stale := range []string{"v01.06.02", "v01.06.01", "v01.06.00", "v01.05.09", "v01.04.00"} {
		if strings.Contains(shell, stale) || strings.Contains(bug, stale) {
			t.Fatalf("active web pages contain stale version badge %q", stale)
		}
	}
	if strings.Contains(shell, "/static/app.js") || strings.Contains(shell, "/static/style.css") {
		t.Fatal("obsolete static asset prefix remains")
	}
}
