package api

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/auth"
)

// The API tokens live in tokens.json in the data directory, next to the
// password file. The server keeps them in memory and re-reads the file
// when it changes, so a token made with `traffic66 gen-token` on the
// command line works without a restart — and one revoked there stops.

func (s *Server) tokenFile() string { return filepath.Join(s.DataDir, auth.TokensFileName) }

// loadTokensLocked refreshes the in-memory list when the file changed.
// The caller holds tokMu.
func (s *Server) loadTokensLocked() []auth.Token {
	stamp := ""
	if fi, err := os.Stat(s.tokenFile()); err == nil {
		stamp = fmt.Sprint(fi.ModTime().UnixNano(), fi.Size())
	}
	if !s.tokLoaded || stamp != s.tokStamp {
		toks, err := auth.LoadTokens(s.DataDir)
		if err != nil {
			s.audit("token file unreadable: %v", err)
			toks = nil
		}
		s.toks, s.tokStamp, s.tokLoaded = toks, stamp, true
	}
	return s.toks
}

func (s *Server) tokens() []auth.Token {
	s.tokMu.Lock()
	defer s.tokMu.Unlock()
	return s.loadTokensLocked()
}

// tokenAuth finds the token a secret belongs to and notes the use. It
// answers "" for a token that may be used, else the refusal's code: a
// token whose user no longer exists, or that was never made, is
// token_invalid; one past its expiry is token_expired.
func (s *Server) tokenAuth(secret string) (auth.Token, string) {
	for _, t := range s.tokens() {
		if !t.Matches(secret) {
			continue
		}
		if s.Exists != nil && !s.Exists(t.User) {
			return auth.Token{}, "token_invalid"
		}
		if t.Expired(time.Now()) {
			return auth.Token{}, "token_expired"
		}
		if time.Since(t.LastUsed) > time.Minute {
			s.tokMu.Lock()
			for i, cur := range s.loadTokensLocked() {
				if cur.ID == t.ID {
					s.toks[i].LastUsed = time.Now().UTC()
				}
			}
			auth.SaveTokens(s.DataDir, s.toks)
			s.tokMu.Unlock()
		}
		return t, ""
	}
	return auth.Token{}, "token_invalid"
}

// tokenView is a token as the account page shows it: everything but the
// hash.
type tokenView struct {
	ID       string    `json:"id"`
	Name     string    `json:"name"`
	User     string    `json:"user"`
	Scope    string    `json:"scope"`
	Created  time.Time `json:"created"`
	LastUsed time.Time `json:"last_used,omitempty"`
	Expires  time.Time `json:"expires_at,omitzero"`
}

func viewOf(t auth.Token) tokenView {
	return tokenView{ID: t.ID, Name: t.Name, User: t.User, Scope: t.Scope, Created: t.Created, LastUsed: t.LastUsed, Expires: t.Expires}
}

// maxTokenDays is the longest expiry a token can be given, ten years.
const maxTokenDays = 3650

// sessionOnly refuses token management to a caller using an API token,
// whatever its scope: a read token may not list the tokens, and a write
// token may not make or revoke them — a leaked token could otherwise
// mint copies of itself that outlive its revocation. Tokens are managed
// by a person, signed in.
func sessionOnly(w http.ResponseWriter, r *http.Request) bool {
	if viaToken(r) {
		writeErr(w, http.StatusForbidden, "session_required", nil)
		return false
	}
	return true
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) {
	if !sessionOnly(w, r) {
		return
	}
	var out []tokenView
	for _, t := range s.tokens() {
		out = append(out, viewOf(t))
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": out})
}

// createToken makes a token for a user (the caller, unless an
// administrator names another) and shows its secret — this once.
func (s *Server) createToken(w http.ResponseWriter, r *http.Request) {
	if !sessionOnly(w, r) {
		return
	}
	var in struct {
		Name, Scope, User string
		// the expiry: a time (RFC 3339), or a number of days from now
		ExpiresAt string `json:"expires_at"`
		ExpiresIn int    `json:"expires_in_days"`
	}
	if err := decodeJSON(w, r, 4096, &in, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 64 {
		writeErr(w, http.StatusBadRequest, "bad_name", nil)
		return
	}
	if in.Scope == "" {
		in.Scope = "read"
	}
	user := in.User
	if user == "" {
		user = userOf(r)
	}
	if s.Accounts != nil && !s.hasUser(user) {
		writeErr(w, http.StatusNotFound, "user_not_found", nil)
		return
	}
	tok, secret, err := auth.NewToken(user, in.Name, in.Scope)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_scope", nil)
		return
	}
	exp, err := tokenExpiry(in.ExpiresAt, in.ExpiresIn, time.Now())
	if err != nil {
		fail(w, err)
		return
	}
	tok.Expires = exp
	s.tokMu.Lock()
	s.toks = append(s.loadTokensLocked(), tok)
	err = auth.SaveTokens(s.DataDir, s.toks)
	s.tokMu.Unlock()
	if err != nil {
		fail(w, err)
		return
	}
	s.audit("token created name=%q user=%s scope=%s by=%s", tok.Name, tok.User, tok.Scope, userOf(r))
	writeJSON(w, http.StatusOK, map[string]any{"token": secret, "entry": viewOf(tok)})
}

// tokenExpiry reads the expiry asked for: an RFC 3339 time, or a number
// of days from now (not both); none is a token without expiry.
func tokenExpiry(at string, days int, now time.Time) (time.Time, error) {
	switch {
	case at != "" && days != 0:
		return time.Time{}, bad("give expires_at or expires_in_days, not both")
	case days < 0 || days > maxTokenDays:
		return time.Time{}, badf("expires_in_days must be 1 to %d", maxTokenDays)
	case days > 0:
		return now.UTC().AddDate(0, 0, days).Truncate(time.Second), nil
	case at == "":
		return time.Time{}, nil
	}
	t, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return time.Time{}, bad("expires_at must be an RFC 3339 time, such as 2027-01-31T00:00:00Z")
	}
	if !t.After(now) {
		return time.Time{}, bad("expires_at is in the past")
	}
	if t.After(now.AddDate(0, 0, maxTokenDays)) {
		return time.Time{}, badf("expires_at is more than %d days away", maxTokenDays)
	}
	return t.UTC(), nil
}

// deleteToken revokes a token by id.
func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) {
	if !sessionOnly(w, r) {
		return
	}
	id := r.URL.Query().Get("id")
	s.tokMu.Lock()
	var kept []auth.Token
	var gone *auth.Token
	for i, t := range s.loadTokensLocked() {
		if t.ID == id {
			gone = &s.toks[i]
			continue
		}
		kept = append(kept, t)
	}
	if gone == nil {
		s.tokMu.Unlock()
		writeErr(w, http.StatusNotFound, "token_not_found", nil)
		return
	}
	s.toks = kept
	err := auth.SaveTokens(s.DataDir, s.toks)
	s.tokMu.Unlock()
	if err != nil {
		fail(w, err)
		return
	}
	s.audit("token revoked name=%q user=%s by=%s", gone.Name, gone.User, userOf(r))
	writeJSON(w, http.StatusOK, map[string]string{})
}

// dropTokensOf deletes every API token of a user. A token belongs to an
// account, not to a name: without this, the next account made under the
// same name would be what the old token opens.
func (s *Server) dropTokensOf(user string) {
	s.tokMu.Lock()
	defer s.tokMu.Unlock()
	var keep []auth.Token
	n := 0
	for _, t := range s.loadTokensLocked() {
		if t.User == user {
			n++
			continue
		}
		keep = append(keep, t)
	}
	if n == 0 {
		return
	}
	if err := auth.SaveTokens(s.DataDir, keep); err != nil {
		// the account is gone either way, and a token whose user does not
		// exist opens nothing until a new account takes the name; say so
		s.audit("tokens of deleted user %s could not be removed: %v", user, err)
		return
	}
	s.toks, s.tokLoaded = keep, true
	s.audit("tokens of deleted user %s removed (%d)", user, n)
}
