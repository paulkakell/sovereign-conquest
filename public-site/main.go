// Command sovereign-site serves the standalone public website without any
// dependency on the game API, database, credentials or a writable filesystem.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path"
	"strings"
	"syscall"
	"time"

	"sovereignconquest"
)

var version = sovereignconquest.Version()

const policy = "default-src 'none'; base-uri 'none'; object-src 'none'; frame-ancestors 'none'; " +
	"form-action 'none'; script-src 'self'; script-src-attr 'none'; style-src 'self'; style-src-attr 'none'; " +
	"img-src 'self'; font-src 'self'; media-src 'self'; manifest-src 'self'; connect-src 'self'"

//go:embed static
var bundle embed.FS

type asset struct {
	body []byte
	mime string
	etag string
}

type site map[string]asset

var pages = map[string]string{
	"index.html": "/", "roadmap/index.html": "/roadmap/", "docs/index.html": "/docs/",
}

// A scratch image has no system MIME database. Only publish known asset types.
var media = map[string]string{
	".css": "text/css; charset=utf-8", ".js": "text/javascript; charset=utf-8",
	".json": "application/json", ".webmanifest": "application/manifest+json",
	".svg": "image/svg+xml", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".png": "image/png",
	".webp": "image/webp", ".avif": "image/avif", ".gif": "image/gif", ".ico": "image/x-icon",
	".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf",
	".mp4": "video/mp4", ".webm": "video/webm", ".pdf": "application/pdf",
}

// Build an exact path table once. Request paths never become filesystem paths.
func loadSite(files fs.FS) (site, error) {
	s := make(site)
	err := fs.WalkDir(files, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if strings.HasPrefix(entry.Name(), ".") || strings.ContainsAny(name, "\\%") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		route, mime := "/"+name, media[path.Ext(name)]
		if page, ok := pages[name]; ok {
			route, mime = page, "text/html; charset=utf-8"
		} else if name == "robots.txt" || name == "assets/inter-license.txt" || name == "assets/exo-2-license.txt" {
			mime = "text/plain; charset=utf-8"
		} else if name == "sitemap.xml" {
			mime = "application/xml; charset=utf-8"
		}
		if mime == "" {
			return nil
		}
		data, err := fs.ReadFile(files, name)
		if err != nil {
			return err
		}
		// Render once, before hashing, so a release change invalidates cached pages.
		if _, ok := pages[name]; ok {
			data = bytes.ReplaceAll(data, []byte("{{VERSION}}"), []byte(version))
		}
		s[route] = asset{body: data, mime: mime, etag: fmt.Sprintf(`"%x"`, sha256.Sum256(data))}
		return nil
	})
	if err != nil {
		return nil, err
	}
	for _, route := range pages {
		if len(s[route].body) == 0 {
			return nil, fmt.Errorf("missing page %s", route)
		}
	}
	return s, nil
}

func (s site) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Content-Security-Policy", policy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("X-Frame-Options", "DENY")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Permissions-Policy", "geolocation=(), camera=(), microphone=(), payment=()")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("X-Site-Version", version)
	h.Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if r.URL.RawPath != "" || r.URL.IsAbs() {
		http.NotFound(w, r)
		return
	}
	switch r.URL.Path {
	case "/healthz":
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("Content-Length", "3")
		if r.Method == http.MethodGet {
			_, _ = io.WriteString(w, "ok\n")
		}
		return
	case "/roadmap", "/docs":
		http.Redirect(w, r, r.URL.Path+"/", http.StatusPermanentRedirect)
		return
	}
	a, ok := s[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	h.Set("Cache-Control", "public, no-cache")
	h.Set("ETag", a.etag)
	h.Set("Content-Type", a.mime)
	http.ServeContent(w, r, r.URL.Path, time.Time{}, bytes.NewReader(a.body))
}

func healthcheck(transport http.RoundTripper) error {
	client := http.Client{Transport: transport, Timeout: 3 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Get("http://127.0.0.1:8080/healthz")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4))
	if err != nil || resp.StatusCode != http.StatusOK || string(body) != "ok\n" || resp.Header.Get("X-Site-Version") != version {
		return fmt.Errorf("unexpected response from local health endpoint")
	}
	return nil
}

func run() error {
	if len(os.Args) > 1 {
		if len(os.Args) == 2 && os.Args[1] == "healthcheck" {
			return healthcheck(&http.Transport{Proxy: nil})
		}
		return fmt.Errorf("usage: sovereign-site [healthcheck]")
	}
	files, err := fs.Sub(bundle, "static")
	if err != nil {
		return err
	}
	s, err := loadSite(files)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: ":8080", Handler: s, ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout: 10 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	failed := make(chan error, 1)
	go func() { failed <- srv.ListenAndServe() }()
	slog.Info("serving public website", "version", version, "address", srv.Addr)
	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
		timeout, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return srv.Shutdown(timeout)
	}
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("public website error", "error", err)
		os.Exit(1)
	}
}
