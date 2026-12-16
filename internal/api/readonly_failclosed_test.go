package api

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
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

// While the role file cannot be read, no account change rewrites it
// (that would drop every role in it), and an ordinary account is never
// taken for a read-only one by the read-only management calls.
func TestReadonlyManagementLeavesAnUnreadableFile(t *testing.T) {
	s, h, pw := apiRulesServer(t)
	admin := apiLogin(t, h, pw)
	if w := apiCall(h, "POST", "/api/users", `{"user":"alice","password":"alice-long-password"}`, admin, ""); w.Code != 200 {
		t.Fatalf("ordinary account: %d %s", w.Code, w.Body)
	}
	if w := apiCall(h, "DELETE", "/api/readonly?user=alice", "", admin, ""); w.Code != http.StatusNotFound {
		t.Fatalf("deleting an ordinary account as read-only: %d, want 404", w.Code)
	}
	if w := apiCall(h, "POST", "/api/readonly", `{"user":"shop","password":"a-long-enough-password","kind":"vip","object":"203.0.113.10"}`, admin, ""); w.Code != 200 {
		t.Fatalf("create: %d %s", w.Code, w.Body)
	}
	file := filepath.Join(s.DataDir, readonlyFileName)
	broken := []byte("{not json")
	os.WriteFile(file, broken, 0o600)
	os.Chtimes(file, timeNowPlus(), timeNowPlus())
	for _, c := range []struct{ m, p, body string }{
		{"POST", "/api/readonly", `{"user":"shop2","password":"a-long-enough-password","kind":"vip","object":"203.0.113.10"}`},
		{"POST", "/api/readonly/update", `{"user":"shop","kind":"vip","object":"203.0.113.10","disabled":true}`},
		{"POST", "/api/readonly/password", `{"user":"alice","password":"another-long-password"}`},
		{"DELETE", "/api/readonly?user=alice", ""},
		{"DELETE", "/api/readonly?user=shop", ""},
	} {
		if w := apiCall(h, c.m, c.p, c.body, admin, ""); w.Code != http.StatusConflict {
			t.Errorf("%s %s with the file unreadable: %d %s, want 409", c.m, c.p, w.Code, w.Body)
		}
		if b, _ := os.ReadFile(file); string(b) != string(broken) {
			t.Fatalf("%s %s rewrote the unreadable role file: %q", c.m, c.p, b)
		}
	}
	if w := apiCall(h, "GET", "/api/users", "", admin, ""); !strings.Contains(w.Body.String(), "alice") {
		t.Errorf("the ordinary account went: %s", w.Body)
	}
}
