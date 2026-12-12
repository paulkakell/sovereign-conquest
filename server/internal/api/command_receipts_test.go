package api

import (
	"bytes"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCommandReceiptAuthorization(t *testing.T) {
	f := newAdminFixture(t)
	const endpoint = "/api/command"
	token := f.token("pilot")
	scan := map[string]any{"type": "SCAN", "request_id": "key"}
	f.expect(401, "POST", endpoint, "", scan)
	for _, field := range []string{"player_id", "actor_id", "user_id", "event_id", "is_admin", "credits"} {
		f.expect(400, "POST", endpoint, token, map[string]any{"type": "SCAN", "request_id": "key", field: "admin-player"})
	}
	for _, id := range []string{"bad key", strings.Repeat("x", 97), "\n", "\x00"} {
		f.expect(400, "POST", endpoint, token, map[string]any{"type": "SCAN", "request_id": id})
	}
	r := httptest.NewRequest("POST", endpoint, strings.NewReader(`{"type":"SCAN"}{"type":"MOVE"}`))
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, r)
	if w.Code != 400 {
		t.Fatal("accepted trailing request")
	}
	first := f.expect(200, "POST", endpoint, token, scan)
	replay := f.expect(200, "POST", endpoint, token, scan)
	if !bytes.Equal(first.Body.Bytes(), replay.Body.Bytes()) {
		t.Fatal("response changed on retry")
	}
	f.expect(409, "POST", endpoint, token, map[string]any{"type": "HELP", "request_id": "key"})
	f.expect(409, "POST", endpoint, token, map[string]any{"type": "SCAN", "season_id": 9})
	f.expect(409, "POST", endpoint, token, map[string]any{"type": "MOVE", "to": 2, "quote": "expired"})
	f.moderate("pilot", "ban", nil)
	f.expect(403, "POST", endpoint, token, scan)
	var turns int
	if err := f.pool.QueryRow(t.Context(), "SELECT turns FROM players WHERE id='pilot-player'").Scan(&turns); err != nil || turns != 49 {
		t.Fatal("invalid turn count", turns, err)
	}
}
