package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/githubflyideas/traffic66/internal/auth"
)

// fakeDir is a directory for the hooks: name → password, and an answer.
type fakeDir struct {
	mu    sync.Mutex
	pw    map[string]string
	role  map[string]DirResult
	asked []string
	down  bool
}

func (d *fakeDir) login(_ *Server, _ *http.Request, user, pw string) (string, DirResult) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.asked = append(d.asked, user)
	if d.down {
		return "", DirUnavailable
	}
	name := strings.ToLower(strings.TrimSuffix(user, "@corp.example"))
	if want, ok := d.pw[name]; !ok || want != pw {
		return "", DirRefused
	}
	return name, d.role[name]
}

func (d *fakeDir) recheck(_ *Server, user string) DirResult {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.down {
		return DirUnavailable
	}
	return d.role[user]
}

func withDir(t *testing.T, d *fakeDir) {
	ol, or := extLogin, extRecheck
	extLogin, extRecheck = d.login, d.recheck
	t.Cleanup(func() { extLogin, extRecheck = ol, or })
}

// A directory account signs in, is told it is one, changes nothing in the
// password file, loses its session when the directory takes it away, and
// can never stand in for a local account of the same name.
func TestDirectorySignIn(t *testing.T) {
	dir := t.TempDir()
	if err := auth.Set(dir, "admin", "admin-pass-123"); err != nil {
		t.Fatal(err)
	}
	fc := auth.NewFileChecker(dir, nil)
	s := &Server{Check: fc.Check, Exists: fc.Exists, Accounts: fc, DataDir: dir, sessions: map[string]session{}}
	d := &fakeDir{
		pw:   map[string]string{"alice": "alice-pw", "bob": "bob-pw", "admin": "dir-admin-pw"},
		role: map[string]DirResult{"alice": DirMember, "bob": DirAdmin, "admin": DirAdmin},
	}
	withDir(t, d)
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.Handle("GET /api/me", s.auth(s.me))
	mux.Handle("POST /api/password", s.auth(s.changePassword))
	mux.Handle("GET /api/users", s.auth(s.listUsers))
	mux.Handle("POST /api/settings", s.auth(s.adminOnly(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) })))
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

	w, ack := call("POST", "/api/login", `{"user":"alice","password":"alice-pw"}`, "")
	if w.Code != 200 || strings.Contains(w.Body.String(), `"must_change":true`) {
		t.Fatalf("alice login %d %s", w.Code, w.Body)
	}
	if w, _ := call("GET", "/api/me", "", ack); !strings.Contains(w.Body.String(), `"ldap":true`) || !strings.Contains(w.Body.String(), `"admin":false`) || !strings.Contains(w.Body.String(), `"fixed":true`) {
		t.Fatalf("alice me %s", w.Body)
	}
	if w, _ := call("POST", "/api/settings", "", ack); w.Code != 403 {
		t.Fatalf("member changes settings: %d", w.Code)
	}
	if w, _ := call("POST", "/api/password", `{"old":"alice-pw","new":"another-pass-1"}`, ack); w.Code != 409 || !strings.Contains(w.Body.String(), "directory_account") {
		t.Fatalf("directory password change: %d %s", w.Code, w.Body)
	}
	if fc.Exists("alice") {
		t.Fatal("a directory account was written to the password file")
	}

	// a directory administrator changes the installation, but the local
	// accounts stay the local administrator's
	_, bck := call("POST", "/api/login", `{"user":"bob","password":"bob-pw"}`, "")
	if w, _ := call("POST", "/api/settings", "", bck); w.Code != 200 {
		t.Fatalf("directory admin changes settings: %d", w.Code)
	}
	if w, _ := call("GET", "/api/users", "", bck); w.Code != 403 {
		t.Fatalf("directory admin manages local accounts: %d", w.Code)
	}

	// the local name wins, and the directory is not even asked
	d.asked = nil
	if w, _ := call("POST", "/api/login", `{"user":"admin","password":"dir-admin-pw"}`, ""); w.Code != 401 {
		t.Fatalf("directory 'admin' signed in over the local one: %d", w.Code)
	}
	if len(d.asked) != 0 {
		t.Fatalf("directory asked about a local name: %v", d.asked)
	}
	// nor about an empty password
	if w, _ := call("POST", "/api/login", `{"user":"carol","password":""}`, ""); w.Code != 401 || len(d.asked) != 0 {
		t.Fatalf("empty password: %d asked %v", w.Code, d.asked)
	}
	if w, _ := call("POST", "/api/login", `{"user":"alice","password":"wrong"}`, ""); w.Code != 401 {
		t.Fatalf("wrong directory password: %d", w.Code)
	}

	// the directory unreachable: a clear answer at sign-in, and the
	// sessions that exist carry on
	d.down = true
	if w, _ := call("POST", "/api/login", `{"user":"alice","password":"alice-pw"}`, ""); w.Code != 503 || !strings.Contains(w.Body.String(), "directory_unavailable") {
		t.Fatalf("directory down at login: %d %s", w.Code, w.Body)
	}
	if w, _ := call("GET", "/api/me", "", ack); w.Code != 200 {
		t.Fatalf("session ended while the directory was down: %d", w.Code)
	}
	d.down = false

	// promoted and demoted while signed in
	d.role["alice"] = DirAdmin
	if w, _ := call("POST", "/api/settings", "", ack); w.Code != 200 {
		t.Fatalf("promoted alice: %d", w.Code)
	}
	d.role["alice"] = DirRefused
	if w, _ := call("GET", "/api/me", "", ack); w.Code != 401 {
		t.Fatalf("removed from the directory, still signed in: %d", w.Code)
	}

	// the directory's own name for the person is the session's name, and
	// a local account under that name is not reachable this way
	d.role["alice"] = DirMember
	w, a2 := call("POST", "/api/login", `{"user":"ALICE@corp.example","password":"alice-pw"}`, "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"user":"alice"`) {
		t.Fatalf("alias login %d %s", w.Code, w.Body)
	}
	if w, _ := call("GET", "/api/me", "", a2); !strings.Contains(w.Body.String(), `"user":"alice"`) {
		t.Fatalf("alias me %s", w.Body)
	}
	if w, _ := call("POST", "/api/login", `{"user":"Admin","password":"dir-admin-pw"}`, ""); w.Code != 401 {
		t.Fatalf("directory alias of the local admin signed in: %d %s", w.Code, w.Body)
	}

	// a local account made later with a directory user's name ends that
	// directory session rather than inheriting it
	if err := auth.Set(dir, "bob", "local-bob-pass"); err != nil {
		t.Fatal(err)
	}
	if w, _ := call("GET", "/api/me", "", bck); w.Code != 401 {
		t.Fatalf("directory bob kept a session after a local bob was made: %d", w.Code)
	}
}

// Without the directory part built nothing changes: an unknown name is
// simply a failed sign-in.
func TestNoDirectory(t *testing.T) {
	if extLogin != nil {
		t.Skip("built with a directory")
	}
	s := &Server{Users: map[string]string{"admin": "pw-12345678"}, sessions: map[string]session{}}
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"user":"alice","password":"x"}`))
	r.RemoteAddr = "192.0.2.1:1"
	w := httptest.NewRecorder()
	s.login(w, r)
	if w.Code != 401 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
