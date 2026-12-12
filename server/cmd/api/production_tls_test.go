package main

import (
	"crypto/tls"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Exercise the effective driver TLS configuration with a local certificate.
// The image smoke tests cover PostgreSQL's SSLRequest and database protocol.
func TestDriverTLSRequiresMatchingHostAndRoot(t *testing.T) {
	fixture := httptest.NewTLSServer(http.NotFoundHandler())
	defer fixture.Close()
	path := filepath.Join(t.TempDir(), "server.pem")
	if err := os.WriteFile(path, pem.EncodeToMemory(&pem.Block{
		Type: "CERTIFICATE", Bytes: fixture.Certificate().Raw,
	}), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := validStartupConfig(t)
	t.Setenv("PGPASSWORD", "fixture")
	t.Setenv("APP_ENV", "production")
	t.Setenv("SC_VERIFY_DB_IDENTITY", "true")
	for _, tc := range []struct {
		name, host, ca string
		wantSuccess    bool
	}{
		{"matching CA and host", "127.0.0.1", path, true},
		{"wrong host", "wrong.example.invalid", path, false},
		{"untrusted CA", "127.0.0.1", "system", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("PGSSLROOTCERT", tc.ca)
			cfg.DatabaseURL = "postgres://" + tc.host + ":5432/?sslmode=verify-full"
			if err := validateRuntimeConfiguration(cfg); err != nil {
				t.Fatal(err)
			}
			parsed, err := pgxpool.ParseConfig(cfg.DatabaseURL)
			if err != nil {
				t.Fatal(err)
			}
			dialer := tls.Dialer{Config: parsed.ConnConfig.TLSConfig}
			conn, err := dialer.DialContext(t.Context(), "tcp", strings.TrimPrefix(fixture.URL, "https://"))
			if err == nil {
				_ = conn.Close()
			}
			if (err == nil) != tc.wantSuccess {
				t.Fatalf("TLS validation success=%t, want %t", err == nil, tc.wantSuccess)
			}
		})
	}
}
