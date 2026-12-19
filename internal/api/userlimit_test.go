package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/auth"
	"github.com/githubflyideas/traffic66/internal/license"
)

// Unregistered 3 local accounts, Standard 10, Enterprise and MSP any
// number. Accounts beyond the limit keep working; only adding is refused.
func TestUserLimit(t *testing.T) {
	add := func(s *Server, name string, reset bool) (int, map[string]any) {
		body := fmt.Sprintf(`{"user":%q,"password":"s3cret-pass","reset":%v}`, name, reset)
		r := httptest.NewRequest("POST", "/api/users", strings.NewReader(body))
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, "admin"))
		w := httptest.NewRecorder()
		s.putUser(w, r)
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	withAccounts := func(s *Server) *Server {
		dir := t.TempDir()
		if err := auth.Set(dir, "admin", "s3cret-pass"); err != nil {
			t.Fatal(err)
		}
		fc := auth.NewFileChecker(dir, nil)
		s.Accounts, s.DataDir = fc, dir
		return s
	}
	fill := func(s *Server, want int) {
		t.Helper()
		for i := 1; i < want; i++ {
			if c, out := add(s, fmt.Sprintf("u%d", i), false); c != 200 {
				t.Fatalf("account %d refused: %d %v", i+1, c, out)
			}
		}
		c, out := add(s, "one-more", false)
		if c != 403 || out["code"] != "account_limit" || out["limit"] != float64(want) {
			t.Fatalf("account %d: %d %v", want+1, c, out)
		}
		// changing a password is not adding an account
		if c, _ := add(s, "u1", true); c != 200 {
			t.Fatalf("reset at the limit: %d", c)
		}
	}

	c, _ := signed(t, t.TempDir(), license.File{})
	fill(withAccounts(&Server{License: c}), license.UnregisteredUsers)
	fill(withAccounts(registeredAs(t, license.TierStandard)), license.StandardUsers)

	for _, tier := range []string{license.TierEnterprise, license.TierMSP} {
		s := withAccounts(registeredAs(t, tier, license.FeatPages))
		for i := 0; i < 15; i++ {
			if c, out := add(s, fmt.Sprintf("u%d", i), false); c != 200 {
				t.Fatalf("%s account %d: %d %v", tier, i, c, out)
			}
		}
		if s.userLimit() != 0 {
			t.Errorf("%s has a limit", tier)
		}
	}

	// an installation already over the limit keeps its accounts
	s := withAccounts(registeredAs(t, license.TierEnterprise, license.FeatPages))
	for i := 0; i < 5; i++ {
		add(s, fmt.Sprintf("u%d", i), false)
	}
	c2, _ := signed(t, t.TempDir(), license.File{})
	s.License = c2
	if n := len(s.Accounts.Users()); n != 6 {
		t.Fatalf("%d accounts", n)
	}
	if c, _ := add(s, "u0", true); c != 200 {
		t.Error("an account over the limit cannot change its password")
	}
	if c, _ := add(s, "new", false); c != 403 {
		t.Error("added beyond the limit")
	}
}
