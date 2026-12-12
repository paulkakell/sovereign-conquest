package build

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestVersionedPlayerAssetsAreShipped(t *testing.T) {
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
	shell := string(index)
	bug := string(bugPage)
	for _, required := range []string{
		`/api.js?v=` + version + `"`,
		`/commands.js?v=` + version + `"`,
		`/flight.js?v=` + version + `"`,
		`id="commandReview"`, `id="starChart"`, `id="transferName"`,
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
	for _, asset := range []string{"api.js", "commands.js", "flight.js", "app.js", "admin-users.js", "bug.js"} {
		contents, err := os.ReadFile(filepath.Join(root, "web", "static", asset))
		if err != nil {
			t.Fatalf("read player script %s: %v", asset, err)
		}
		for _, forbidden := range []string{"Storage.prototype", "window.fetch =", "correctedCommandPayload"} {
			if strings.Contains(string(contents), forbidden) {
				t.Fatalf("%s reintroduced a global compatibility hook %q", asset, forbidden)
			}
		}
	}
	for _, required := range []string{
		`/api.js?v=` + version + `"`,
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
