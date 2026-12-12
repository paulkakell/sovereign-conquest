package main

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"testing/fstest"
)

func fixtures() fstest.MapFS {
	return fstest.MapFS{
		"index.html":               {Data: []byte("welcome")},
		"docs/index.html":          {Data: []byte("manual")},
		"roadmap/index.html":       {Data: []byte("plans")},
		"assets/site.css":          {Data: []byte("body{}")},
		"assets/site.js":           {Data: []byte("void 0")},
		"assets/map.webp":          {Data: []byte("image")},
		"assets/font.woff2":        {Data: []byte("font")},
		"assets/inter-license.txt": {Data: []byte("Inter license")},
		"assets/exo-2-license.txt": {Data: []byte("Exo 2 license")},
		"assets/private.txt":       {Data: []byte("hidden")},
		"robots.txt":               {Data: []byte("robots")},
		"sitemap.xml":              {Data: []byte("<urlset/>")},
		"private.env":              {Data: []byte("hidden")},
		".secret/report.json":      {Data: []byte("hidden")},
		"assets/.private.js":       {Data: []byte("hidden")},
		"assets/link.css":          {Mode: fs.ModeSymlink, Data: []byte("site.css")},
		"link":                     {Mode: fs.ModeSymlink, Data: []byte("assets")},
	}
}

func fixtureSite(t testing.TB) site {
	t.Helper()
	s, err := loadSite(fixtures())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func serve(s site, method, target string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest(method, target, nil))
	return w
}

func TestMissingPagePreventsStartup(t *testing.T) {
	for _, name := range []string{"index.html", "docs/index.html", "roadmap/index.html"} {
		f := fixtures()
		delete(f, name)
		if _, err := loadSite(f); err == nil {
			t.Fatalf("accepted missing %s", name)
		}
	}
}

func TestPublicPagesAndAssets(t *testing.T) {
	s := fixtureSite(t)
	if !regexp.MustCompile(`^[0-9]{2}\.[0-9]{2}\.[0-9]{2}$`).MatchString(version) {
		t.Fatal("invalid release version")
	}
	for _, tc := range []struct{ url, body, mime string }{
		{"/", "welcome", "text/html"}, {"/docs/", "manual", "text/html"}, {"/roadmap/", "plans", "text/html"},
		{"/assets/site.css?v=42", "body{}", "text/css"}, {"/assets/site.js", "void 0", "text/javascript"},
		{"/assets/map.webp", "image", "image/webp"}, {"/assets/font.woff2", "font", "font/woff2"},
		{"/assets/inter-license.txt", "Inter license", "text/plain"},
		{"/assets/exo-2-license.txt", "Exo 2 license", "text/plain"},
		{"/robots.txt", "robots", "text/plain"}, {"/sitemap.xml", "<urlset/>", "application/xml"},
		{"/healthz", "ok\n", "text/plain"},
	} {
		w := serve(s, "GET", tc.url)
		if w.Code != 200 || w.Body.String() != tc.body || !strings.HasPrefix(w.Header().Get("Content-Type"), tc.mime) || w.Header().Get("X-Site-Version") != version {
			t.Errorf("%s returned %d %q %v", tc.url, w.Code, w.Body.String(), w.Header())
		}
		head := serve(s, "HEAD", tc.url)
		if head.Code != 200 || head.Body.Len() != 0 || head.Header().Get("Content-Length") == "" {
			t.Errorf("bad HEAD %s", tc.url)
		}
	}
	for _, target := range []string{"/docs", "/roadmap"} {
		w := serve(s, "GET", target)
		if w.Code != 308 || w.Header().Get("Location") != target+"/" {
			t.Errorf("bad redirect for %s", target)
		}
	}
}

func TestNoListingsEscapesOrSymlinks(t *testing.T) {
	s := fixtureSite(t)
	for _, target := range []string{
		"/assets", "/assets/", "/assets/../", "/docs//", "//roadmap/", "/docs/%2e%2e/",
		"/docs%2f", "/docs%5c", "/%2e%2e/etc/passwd", "/%252e%252e/index.html", "/.secret/report.json",
		"/private.env", "/assets/private.txt", "/assets/.private.js", "/assets/link.css", "/link/site.css", "/.git/config",
		"/main.go", "/api/state", "/debug/pprof/", "/healthz/", "/assets/site.css%00", "http://example.invalid/docs/",
	} {
		w := serve(s, "GET", target)
		if w.Code != 404 || w.Header().Get("Location") != "" || strings.Contains(w.Body.String(), "hidden") {
			t.Errorf("unexpected response to %s: %d", target, w.Code)
		}
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS", "TRACE"} {
		w := serve(s, method, "/docs/")
		if w.Code != 405 || w.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("method %s returned %d", method, w.Code)
		}
	}
}

func TestPolicyAndRevalidation(t *testing.T) {
	s := fixtureSite(t)
	for _, target := range []string{"/", "/docs", "/private", "/healthz", "/assets/site.js"} {
		h := serve(s, "GET", target).Header()
		csp := h.Get("Content-Security-Policy")
		for _, rule := range []string{"default-src 'none'", "base-uri 'none'", "frame-ancestors 'none'", "script-src 'self'", "style-src 'self'", "form-action 'none'"} {
			if !strings.Contains(csp, rule) {
				t.Errorf("missing %s on %s", rule, target)
			}
		}
		if strings.ContainsAny(csp, "*:") || strings.Contains(csp, "unsafe-") || h.Get("X-Content-Type-Options") != "nosniff" ||
			h.Get("Referrer-Policy") != "no-referrer" || h.Get("X-Frame-Options") != "DENY" || h.Get("Access-Control-Allow-Origin") != "" {
			t.Errorf("unsafe headers for %s: %v", target, h)
		}
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("If-None-Match", serve(s, "GET", "/").Header().Get("ETag"))
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	if w.Code != 304 || w.Body.Len() != 0 {
		t.Fatal("cache validation failed")
	}
}

type probe func(*http.Request) (*http.Response, error)

func (p probe) RoundTrip(r *http.Request) (*http.Response, error) { return p(r) }

func TestNativeProbe(t *testing.T) {
	for _, tc := range []struct {
		status        int
		body, release string
		healthy       bool
	}{
		{200, "ok\n", version, true}, {200, "ok\nextra", version, false}, {200, "wrong", version, false},
		{200, "ok\n", "old", false}, {503, "ok\n", version, false}, {302, "ok\n", version, false},
	} {
		calls := 0
		err := healthcheck(probe(func(r *http.Request) (*http.Response, error) {
			calls++
			if r.URL.String() != "http://127.0.0.1:8080/healthz" || r.Method != "GET" {
				t.Fatal("incorrect probe target")
			}
			return &http.Response{StatusCode: tc.status, Header: http.Header{"Location": {"http://example.invalid/"}, "X-Site-Version": {tc.release}},
				Body: io.NopCloser(strings.NewReader(tc.body))}, nil
		}))
		if (err == nil) != tc.healthy || calls != 1 {
			t.Errorf("probe for %v returned %v (%d calls)", tc, err, calls)
		}
	}
}

func BenchmarkPublicPage(b *testing.B) {
	s := fixtureSite(b)
	req := httptest.NewRequest("GET", "/docs/", nil)
	b.ReportAllocs()
	for b.Loop() {
		s.ServeHTTP(httptest.NewRecorder(), req)
	}
}

func TestEmbeddedRelease(t *testing.T) {
	files, err := fs.Sub(bundle, "static")
	if err != nil {
		t.Fatal(err)
	}
	s, err := loadSite(files)
	if err != nil {
		t.Fatal(err)
	}
	for _, route := range pages {
		w := serve(s, "GET", route)
		body := w.Body.String()
		link := "/releases/tag/v" + version + `">Release ` + version + "</a>"
		if w.Header().Get("X-Site-Version") != version || strings.Count(body, link) != 1 ||
			strings.Contains(body, "{{VERSION}}") || strings.Contains(body, "/releases/tag/site-v") {
			t.Errorf("inconsistent release on %s", route)
		}
	}
}
