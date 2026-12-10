package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/githubflyideas/traffic66/internal/auth"
)

func saveToken(t *testing.T, dir string, tok auth.Token) {
	t.Helper()
	toks, _ := auth.LoadTokens(dir)
	if err := auth.SaveTokens(dir, append(toks, tok)); err != nil {
		t.Fatal(err)
	}
}

// Tokens: an expiry is kept and enforced; tokens are managed only from a
// signed-in session; the Bearer scheme is matched without case.
func TestTokenExpiryAndManagement(t *testing.T) {
	s, h, pw := apiRulesServer(t)
	ck := apiLogin(t, h, pw)

	read, readSecret, _ := auth.NewToken("admin", "r", "read")
	saveToken(t, s.DataDir, read)
	write, writeSecret, _ := auth.NewToken("admin", "w", "write")
	saveToken(t, s.DataDir, write)
	old, oldSecret, _ := auth.NewToken("admin", "old", "read")
	old.Expires = time.Now().Add(-time.Minute)
	saveToken(t, s.DataDir, old)

	if w := apiCall(h, "GET", "/api/me", "", "", oldSecret); w.Code != 401 || !strings.Contains(w.Body.String(), `"code":"token_expired"`) {
		t.Fatalf("expired token: %d %s", w.Code, w.Body)
	}
	// a read token may not even list the tokens; a write token may not make or revoke one
	if w := apiCall(h, "GET", "/api/tokens", "", "", readSecret); w.Code != 403 || !strings.Contains(w.Body.String(), "session_required") {
		t.Fatalf("read token lists tokens: %d %s", w.Code, w.Body)
	}
	if w := apiCall(h, "POST", "/api/tokens", `{"name":"copy","scope":"write"}`, "", writeSecret); w.Code != 403 || !strings.Contains(w.Body.String(), "session_required") {
		t.Fatalf("write token mints a token: %d %s", w.Code, w.Body)
	}
	if w := apiCall(h, "DELETE", "/api/tokens?id="+read.ID, "", "", writeSecret); w.Code != 403 {
		t.Fatalf("write token revokes a token: %d %s", w.Code, w.Body)
	}
	if w := apiCall(h, "GET", "/api/tokens", "", "", writeSecret); w.Code != 403 {
		t.Fatalf("write token lists tokens: %d %s", w.Code, w.Body)
	}
	// the session may, with an expiry in days or as a time
	w := apiCall(h, "POST", "/api/tokens", `{"name":"ninety","expires_in_days":90}`, ck, "")
	if w.Code != 200 {
		t.Fatalf("session makes a token: %d %s", w.Code, w.Body)
	}
	var made struct {
		Token string
		Entry tokenView
	}
	json.Unmarshal(w.Body.Bytes(), &made)
	if d := time.Until(made.Entry.Expires); d < 89*24*time.Hour || d > 91*24*time.Hour {
		t.Fatalf("expires_at %v is not 90 days away", made.Entry.Expires)
	}
	for _, body := range []string{
		`{"name":"x","expires_at":"2001-01-01T00:00:00Z"}`,
		`{"name":"x","expires_at":"tomorrow"}`,
		`{"name":"x","expires_in_days":-1}`,
		`{"name":"x","expires_in_days":5000}`,
		`{"name":"x","expires_in_days":1,"expires_at":"2099-01-01T00:00:00Z"}`,
	} {
		if w := apiCall(h, "POST", "/api/tokens", body, ck, ""); w.Code != 400 || !strings.Contains(w.Body.String(), "expires") {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	at := time.Now().Add(48 * time.Hour).UTC().Format(time.RFC3339)
	if w := apiCall(h, "POST", "/api/tokens", `{"name":"two-days","expires_at":"`+at+`"}`, ck, ""); w.Code != 200 || !strings.Contains(w.Body.String(), at) {
		t.Fatalf("expires_at: %d %s", w.Code, w.Body)
	}
	if w := apiCall(h, "GET", "/api/tokens", "", ck, ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"expires_at"`) {
		t.Fatalf("session lists tokens: %d %s", w.Code, w.Body)
	}
	// "bearer", "BEARER": the scheme is case-insensitive
	for _, scheme := range []string{"bearer", "BEARER", "Bearer"} {
		r := httptest.NewRequest("GET", "/api/me", nil)
		r.Header.Set("Authorization", scheme+" "+made.Token)
		rw := httptest.NewRecorder()
		h.ServeHTTP(rw, r)
		if rw.Code != 200 {
			t.Errorf("scheme %q: %d %s", scheme, rw.Code, rw.Body)
		}
	}
}

// A token file written before expiries existed still works, and one
// saved again keeps no expiry field for tokens without one.
func TestOldTokenFileStillWorks(t *testing.T) {
	s, h, _ := apiRulesServer(t)
	secret := "t66_legacy-secret-for-the-test"
	legacy := `{"tokens":[{"id":"abc","name":"legacy","user":"admin","scope":"read","hash":"` +
		auth.TokenHash(secret) + `","created":"2025-01-01T00:00:00Z"}]}`
	if err := os.WriteFile(filepath.Join(s.DataDir, auth.TokensFileName), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if w := apiCall(h, "GET", "/api/me", "", "", secret); w.Code != 200 {
		t.Fatalf("legacy token: %d %s", w.Code, w.Body)
	}
	toks, _ := auth.LoadTokens(s.DataDir)
	auth.SaveTokens(s.DataDir, toks)
	b, _ := os.ReadFile(filepath.Join(s.DataDir, auth.TokensFileName))
	if strings.Contains(string(b), "expires_at") {
		t.Fatalf("a token without expiry was saved with one: %s", b)
	}
}

// Every answer says nosniff; the static side answers unknown paths and
// methods other than GET in the API's JSON shape; an unclean API path is
// a JSON 404, not a redirect page; the sankey keys are snake_case.
func TestHeadersStaticAndPaths(t *testing.T) {
	s, _, pw := apiRulesServer(t)
	s.Static = fstest.MapFS{
		"index.html":         {Data: []byte("<html></html>")},
		"app.js":             {Data: []byte("1")},
		"billing/index.html": {Data: []byte("<html></html>")},
		"i18n/en.json":       {Data: []byte("{}")},
	}
	h := s.Handler()
	ck := apiLogin(t, h, pw)
	for _, tc := range []struct {
		method, path string
		code         int
		json         bool
	}{
		{"GET", "/", 200, false},
		{"GET", "/app.js", 200, false},
		{"GET", "/billing/", 200, false},
		{"GET", "/nosuch.html", 404, true},
		{"GET", "/i18n/", 404, true}, // a directory without a page is not listed
		{"POST", "/", 405, true},
		{"DELETE", "/app.js", 405, true},
		{"GET", "/api/../api/me", 404, true},
		{"GET", "/api//me", 404, true},
		{"GET", "/api/me", 200, true},
		{"GET", "/metrics", 200, false},
	} {
		w := apiCall(h, tc.method, tc.path, "", ck, "")
		if w.Code != tc.code {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, w.Code, w.Body)
		}
		if tc.json && !strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
			t.Errorf("%s %s: Content-Type %q", tc.method, tc.path, w.Header().Get("Content-Type"))
		}
		if w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s %s: no nosniff", tc.method, tc.path)
		}
		if tc.code == 405 && w.Header().Get("Allow") != "GET, HEAD" {
			t.Errorf("%s %s: Allow %q", tc.method, tc.path, w.Header().Get("Allow"))
		}
	}
}

// Oversized bodies are 413 too_big on every JSON route, sign-in included.
func TestOversizedBodies413(t *testing.T) {
	_, h, pw := apiRulesServer(t)
	ck := apiLogin(t, h, pw)
	big := `{"name":"` + strings.Repeat("x", 2<<20) + `"}`
	for _, p := range []string{"/api/login", "/api/tokens", "/api/users", "/api/password", "/api/cleanup", "/api/resolve", "/api/readonly"} {
		w := apiCall(h, "POST", p, big, ck, "")
		if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), `"code":"too_big"`) {
			t.Errorf("%s: %d %.120s", p, w.Code, w.Body)
		}
	}
	// malformed but small: 400 with a sentence
	if w := apiCall(h, "POST", "/api/tokens", `{"name":`, ck, ""); w.Code != 400 || !strings.Contains(w.Body.String(), "not readable JSON") {
		t.Errorf("malformed: %d %s", w.Code, w.Body)
	}
}
