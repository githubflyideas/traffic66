package api

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/auth"
)

// One address that fails under many different names is refused after
// maxFailsIP failures, whichever name it tries next; another address is not.
func TestFailuresPerAddressAcrossNames(t *testing.T) {
	now := time.Now()
	f := &failLimiter{now: func() time.Time { return now }}
	for i := 0; i < maxFailsIP; i++ {
		if f.blocked("203.0.113.5", "name"+string(rune('a'+i%26))+string(rune('a'+i/26))) {
			t.Fatalf("refused after %d failures", i)
		}
		f.fail("203.0.113.5", "name"+string(rune('a'+i%26))+string(rune('a'+i/26)))
	}
	if !f.blocked("203.0.113.5", "a-name-never-tried") {
		t.Error("the address is not refused after its failures under many names")
	}
	if f.blocked("203.0.113.6", "a-name-never-tried") {
		t.Error("another address was refused")
	}
	now = now.Add(lockFor + time.Second)
	if f.blocked("203.0.113.5", "again") {
		t.Error("still refused after the lock ran out")
	}
}

// A crowd of sign-ins under names that do not exist cannot take more than
// the allowed share of the machine, and someone whose password is known to
// the program is still let in while it goes on.
func TestSignInFloodLeavesRoomForTheSignedIn(t *testing.T) {
	old := auth.HashWait
	auth.HashWait = 50 * time.Millisecond
	defer func() { auth.HashWait = old }()
	dir := t.TempDir()
	const pw = "an-admin-password"
	if err := auth.Set(dir, "admin", pw); err != nil {
		t.Fatal(err)
	}
	fc := auth.NewFileChecker(dir, nil)
	auth.SetHashSlots(2)
	defer auth.SetHashSlots(auth.DefaultHashSlots())
	s := &Server{Check: fc.Check, CheckGated: fc.CheckGated, Exists: fc.Exists, Accounts: fc, DataDir: dir, sessions: map[string]session{}}
	h := s.Handler()
	basic := func() *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/me", nil)
		r.SetBasicAuth("admin", pw)
		r.RemoteAddr = "198.51.100.1:1"
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := basic(); w.Code != 200 {
		t.Fatalf("the administrator: %d %s", w.Code, w.Body)
	}
	var wg sync.WaitGroup
	var busy, refused atomic.Int32
	for i := 0; i < 48; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			body := `{"user":"nobody` + strings.Repeat("x", i) + `","password":"x"}`
			r := httptest.NewRequest("POST", "/api/login", strings.NewReader(body))
			r.RemoteAddr = "192.0.2." + string(rune('1'+i%9)) + ":1" // several addresses, so the per-address counter does not decide
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			switch w.Code {
			case http.StatusServiceUnavailable:
				busy.Add(1)
			case http.StatusUnauthorized, http.StatusTooManyRequests:
				refused.Add(1)
			default:
				t.Errorf("flood request: %d", w.Code)
			}
		}(i)
	}
	time.Sleep(150 * time.Millisecond) // the flood is under way
	start := time.Now()
	w := basic()
	took := time.Since(start)
	wg.Wait()
	if w.Code != 200 || took > time.Second {
		t.Errorf("the administrator during the flood: %d in %v", w.Code, took)
	}
	if busy.Load() == 0 {
		t.Error("no request was told the program is busy: the gate did not limit anything")
	}
	t.Logf("%d answered busy, %d refused, administrator in %v", busy.Load(), refused.Load(), took)
}

// Behind one shared address (a NAT, an office), one client guessing under
// many names locks the address, but not an account that signed in from it
// before; that account's own failures still lock it, and a locked account
// is refused whatever the password, so the lock limits guessing.
func TestSharedAddressGuessingDoesNotLockOutTheAdmin(t *testing.T) {
	dir := t.TempDir()
	const pw = "an-admin-password"
	if err := auth.Set(dir, "admin", pw); err != nil {
		t.Fatal(err)
	}
	if err := auth.Set(dir, "other", "other-password"); err != nil {
		t.Fatal(err)
	}
	fc := auth.NewFileChecker(dir, nil)
	s := &Server{Check: fc.Check, CheckGated: fc.CheckGated, Exists: fc.Exists, Accounts: fc, DataDir: dir, sessions: map[string]session{}}
	h := s.Handler()
	const shared = "203.0.113.7:1"
	login := func(user, pass string) int {
		r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"user":"`+user+`","password":"`+pass+`"}`))
		r.RemoteAddr = shared
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	basic := func(user, pass string) int {
		r := httptest.NewRequest("GET", "/api/me", nil)
		r.SetBasicAuth(user, pass)
		r.RemoteAddr = shared
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if c := login("admin", pw); c != 200 {
		t.Fatalf("admin sign-in: %d", c)
	}
	for i := 0; i < maxFailsIP; i++ {
		s.fails.fail("203.0.113.7", "guess"+strings.Repeat("x", i))
	}
	if c := login("other", "other-password"); c != http.StatusTooManyRequests {
		t.Errorf("an account never signed in from the address: %d, want 429", c)
	}
	if c := login("admin", pw); c != 200 {
		t.Errorf("admin, signed in from here before, after the address was locked: %d", c)
	}
	if c := basic("admin", pw); c != 200 {
		t.Errorf("admin over Basic auth after the address was locked: %d", c)
	}
	for i := 0; i < maxFails; i++ {
		if c := basic("admin", "a-guess"); c != http.StatusUnauthorized {
			t.Fatalf("guess %d at the admin: %d, want 401", i, c)
		}
	}
	if c := basic("admin", pw); c != http.StatusTooManyRequests {
		t.Errorf("the admin after %d wrong guesses: %d, want 429 even with the right password", maxFails, c)
	}
}

// The accounts remembered as signed in from an address are bounded.
func TestRememberedSignInsAreBounded(t *testing.T) {
	now := time.Now()
	f := &failLimiter{now: func() time.Time { return now }}
	for i := 0; i < maxGood+50; i++ {
		f.ok("198.51.100.1", "u"+strings.Repeat("x", i%7)+string(rune('A'+i%50))+string(rune(i)))
		now = now.Add(time.Millisecond)
	}
	if len(f.good) > maxGood {
		t.Fatalf("%d remembered, cap %d", len(f.good), maxGood)
	}
	now = now.Add(goodFor + time.Hour)
	f.ok("198.51.100.2", "fresh")
	for i := 0; i < maxFailsIP; i++ {
		f.fail("198.51.100.1", "g"+string(rune(i)))
	}
	if !f.blocked("198.51.100.1", "u"+string(rune('A'))+string(rune(0))) {
		t.Error("a sign-in remembered past goodFor still passes the address lock")
	}
}

// The accounts remembered as signed in from an address are kept in a file,
// so a restart does not forget them.
func TestRememberedSignInsSurviveARestart(t *testing.T) {
	now := time.Now()
	file := filepath.Join(t.TempDir(), "signins.json")
	f := &failLimiter{now: func() time.Time { return now }}
	f.keep(file)
	f.ok("198.51.100.1", "admin")
	for i := 0; i < maxFailsIP; i++ {
		f.fail("198.51.100.1", "g"+string(rune('a'+i)))
	}
	if f.blocked("198.51.100.1", "admin") {
		t.Fatal("a remembered account is locked by the address lock")
	}
	g := &failLimiter{now: func() time.Time { return now }}
	g.keep(file)
	for i := 0; i < maxFailsIP; i++ {
		g.fail("198.51.100.1", "g"+string(rune('a'+i)))
	}
	if g.blocked("198.51.100.1", "admin") {
		t.Error("after a restart the remembered account is locked by the address lock")
	}
	if !g.blocked("198.51.100.1", "someone") {
		t.Error("an account never remembered passes the address lock")
	}
	h := &failLimiter{now: func() time.Time { return now.Add(goodFor + time.Hour) }}
	h.keep(file)
	if len(h.good) != 0 {
		t.Errorf("%d accounts remembered past goodFor", len(h.good))
	}
}

// An error from checking what the caller sent is the caller's mistake and
// its sentence goes back; a system or network failure is the server's own
// and its text stays in the log.
func TestFailInputKeepsSystemErrorsOut(t *testing.T) {
	check := func(err error, status int, leak string) {
		t.Helper()
		w := httptest.NewRecorder()
		failInput(w, err)
		if w.Code != status {
			t.Errorf("%v: status %d, want %d", err, w.Code, status)
		}
		if leak != "" && strings.Contains(w.Body.String(), leak) {
			t.Errorf("%v: the answer names %q: %s", err, leak, w.Body.String())
		}
	}
	check(fmt.Errorf("line 3: not an address"), 400, "")
	check(fmt.Errorf("read list: %w", &os.SyscallError{Syscall: "open /var/lib/t66/x", Err: syscall.EACCES}), 500, "/var/lib")
	check(fmt.Errorf("fetch: %w", &net.OpError{Op: "dial", Net: "tcp", Err: errors.New("connect to 10.1.2.3:443 refused")}), 500, "10.1.2.3")
}
