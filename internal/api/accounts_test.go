package api

import (
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/auth"
)

// A new installation signs in with the default password, must change it
// before anything else, and its admin manages the other users.
func TestAccounts(t *testing.T) {
	dir := t.TempDir()
	if err := auth.Set(dir, "admin", auth.DefaultPassword); err != nil {
		t.Fatal(err)
	}
	fc := auth.NewFileChecker(dir, nil)
	s := &Server{Check: fc.Check, Exists: fc.Exists, Accounts: fc, DataDir: dir, sessions: map[string]session{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("GET /api/loginhint", s.loginHint)
	for p, h := range map[string]http.HandlerFunc{"GET /api/me": s.me, "POST /api/password": s.changePassword, "GET /api/users": s.listUsers,
		"POST /api/users": s.putUser, "DELETE /api/users": s.deleteUser, "GET /api/overview": func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }} {
		mux.Handle(p, s.auth(h))
	}
	call := func(method, path, body, cookie string) (*httptest.ResponseRecorder, string) {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.1:1"
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		for _, c := range w.Result().Cookies() {
			if c.Name == cookieName {
				cookie = c.Value
			}
		}
		return w, cookie
	}
	if w, _ := call("GET", "/api/loginhint", "", ""); !strings.Contains(w.Body.String(), `"default":true`) {
		t.Fatalf("hint %s", w.Body)
	}
	w, ck := call("POST", "/api/login", `{"user":"admin","password":"traffic66"}`, "")
	if !strings.Contains(w.Body.String(), `"must_change":true`) {
		t.Fatalf("login %s", w.Body)
	}
	if w, _ := call("GET", "/api/overview", "", ck); w.Code != 403 {
		t.Fatalf("overview before change: %d", w.Code)
	}
	if w, _ := call("POST", "/api/password", `{"old":"traffic66","new":"short"}`, ck); w.Code != 400 {
		t.Fatalf("short password: %d", w.Code)
	}
	if w, _ := call("POST", "/api/password", `{"old":"traffic66","new":"s3cret-pass"}`, ck); w.Code != 200 {
		t.Fatalf("change: %d %s", w.Code, w.Body)
	}
	if w, _ := call("GET", "/api/overview", "", ck); w.Code != 200 {
		t.Fatalf("overview after change: %d", w.Code)
	}
	if w, _ := call("GET", "/api/loginhint", "", ""); !strings.Contains(w.Body.String(), `"default":false`) {
		t.Fatalf("hint after change %s", w.Body)
	}
	// admin adds alice; alice cannot manage users
	if w, _ := call("POST", "/api/users", `{"user":"alice","password":"alice-pass"}`, ck); w.Code != 200 {
		t.Fatalf("add alice: %d %s", w.Code, w.Body)
	}
	_, ack := call("POST", "/api/login", `{"user":"alice","password":"alice-pass"}`, "")
	if w, _ := call("GET", "/api/users", "", ack); w.Code != 403 {
		t.Fatalf("alice lists users: %d", w.Code)
	}
	if w, _ := call("GET", "/api/me", "", ack); !strings.Contains(w.Body.String(), `"admin":false`) {
		t.Fatalf("alice me %s", w.Body)
	}
	if w, _ := call("DELETE", "/api/users?user=admin", "", ck); w.Code != 400 {
		t.Fatalf("admin deletes self: %d", w.Code)
	}
	if w, _ := call("DELETE", "/api/users?user=alice", "", ck); w.Code != 200 {
		t.Fatalf("delete alice: %d", w.Code)
	}
	if w, _ := call("GET", "/api/me", "", ack); w.Code != 401 {
		t.Fatalf("deleted alice still signed in: %d", w.Code)
	}
	// -password: nothing to change here
	fixed := &Server{Accounts: auth.NewFileChecker(dir, map[string]string{"admin": "x"}), DataDir: dir}
	rw := httptest.NewRecorder()
	fixed.changePassword(rw, httptest.NewRequest("POST", "/api/password", strings.NewReader(`{}`)))
	if rw.Code != 409 {
		t.Fatalf("fixed: %d", rw.Code)
	}
}

// Wrong old passwords at a password change count as failed sign-ins: after
// a few, the change is refused for a while, the right password too.
func TestChangePasswordLimited(t *testing.T) {
	dir := t.TempDir()
	if err := auth.Set(dir, "admin", "first-pass-123"); err != nil {
		t.Fatal(err)
	}
	fc := auth.NewFileChecker(dir, nil)
	s := &Server{Check: fc.Check, Exists: fc.Exists, Accounts: fc, DataDir: dir, sessions: map[string]session{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.Handle("POST /api/password", s.auth(s.changePassword))
	call := func(path, body, cookie string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		r.RemoteAddr = "192.0.2.1:1"
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: cookieName, Value: cookie})
		}
		w := httptest.NewRecorder()
		mux.ServeHTTP(w, r)
		return w
	}
	w := call("/api/login", `{"user":"admin","password":"first-pass-123"}`, "")
	var ck string
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			ck = c.Value
		}
	}
	if ck == "" {
		t.Fatalf("login %d %s", w.Code, w.Body)
	}
	for i := 0; i < maxFails; i++ {
		if w := call("/api/password", `{"old":"wrong-guess-`+strconv.Itoa(i)+`","new":"another-pass-9"}`, ck); w.Code != 403 {
			t.Fatalf("guess %d: %d %s", i, w.Code, w.Body)
		}
	}
	if w := call("/api/password", `{"old":"first-pass-123","new":"another-pass-9"}`, ck); w.Code != 429 {
		t.Fatalf("after %d wrong guesses: %d %s", maxFails, w.Code, w.Body)
	}
}
