package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A read-only account stays read-only when its role file cannot be read:
// the account is refused, never treated as an ordinary one, and the
// administrator is not locked out by it.
func TestReadonlyRoleFailsClosed(t *testing.T) {
	s, h, pw := apiRulesServer(t)
	admin := apiLogin(t, h, pw)
	const roPw = "a-long-enough-password"
	if w := apiCall(h, "POST", "/api/readonly", `{"user":"shop","password":"`+roPw+`","kind":"vip","object":"203.0.113.10"}`, admin, ""); w.Code != 200 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	w := apiCall(h, "POST", "/api/login", `{"user":"shop","password":"`+roPw+`"}`, "", "")
	if w.Code != 200 {
		t.Fatalf("login: %d %s", w.Code, w.Body)
	}
	var ro string
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			ro = c.Value
		}
	}
	if w := apiCall(h, "GET", "/api/manual", "", ro, ""); w.Code != http.StatusForbidden {
		t.Fatalf("read-only account on an ordinary page: %d, want 403", w.Code)
	}
	for name, content := range map[string][]byte{"unreadable JSON": []byte("{not json"), "empty file": nil} {
		if err := os.WriteFile(filepath.Join(s.DataDir, readonlyFileName), content, 0o600); err != nil {
			t.Fatal(err)
		}
		os.Chtimes(filepath.Join(s.DataDir, readonlyFileName), timeNowPlus(), timeNowPlus()) // a changed stamp
		if w := apiCall(h, "GET", "/api/manual", "", ro, ""); w.Code != http.StatusForbidden {
			t.Errorf("%s: read-only account on an ordinary page: %d %s, want 403", name, w.Code, w.Body)
		}
		if w := apiCall(h, "GET", "/api/manual", "", admin, ""); w.Code != 200 {
			t.Errorf("%s: the administrator got %d", name, w.Code)
		}
	}
}

func timeNowPlus() time.Time { return time.Now().Add(time.Hour) }
