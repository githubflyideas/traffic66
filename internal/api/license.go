package api

import (
	"net/http"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/license"
)

// putLicense installs a licence from the settings page, as an alternative
// to putting license.json into the data directory by hand.
//
// Nothing is written until the licence has been checked the same way the
// checker checks it at startup: a file that is unsigned, signed by a key
// this release does not accept, issued for another installation, or
// expired is refused with the reason, rather than written and discovered
// to be useless at the next reload.
func (s *Server) putLicense(w http.ResponseWriter, r *http.Request) {
	if s.License == nil {
		refuse(w, "licence_unavailable", "no licence state on this installation")
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(w, r, 1<<16, &in, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	f, err := license.Parse([]byte(in.Text))
	if err != nil {
		refuse(w, "licence_unreadable", err.Error())
		return
	}
	now := time.Now()
	if st := license.Check(s.License.Ring, f, s.License.Install, now); st.Kind != license.KindLicensed {
		refuse(w, refusal(st), st.Reason)
		return
	}
	if err := license.Save(s.License.Path, f); err != nil {
		fail(w, err)
		return
	}
	// Take effect now rather than at the next few-hourly check: somebody is
	// watching the page they just installed it on.
	writeJSON(w, http.StatusOK, map[string]any{"license": s.License.Check(now).Public()})
}

// refuse answers a licence that cannot be installed with a code the page
// says in the reader's language, and the checker's own sentence beside it
// for support.
func refuse(w http.ResponseWriter, code, detail string) {
	writeErr(w, http.StatusBadRequest, code, map[string]any{"detail": detail})
}

// refusal names why the checker turned a licence down.
func refusal(st license.State) string {
	if st.Kind == license.KindExpired {
		return "licence_expired"
	}
	for _, c := range []struct {
		err  error
		code string
	}{
		{license.ErrNoSignature, "licence_unsigned"},
		{license.ErrSignature, "licence_bad_signature"},
		{license.ErrBadKey, "licence_bad_signature"},
		{license.ErrBadField, "licence_bad_signature"},
		{license.ErrUnknownKey, "licence_unknown_key"},
		{license.ErrKeyDisabled, "licence_key_disabled"},
		{license.ErrNotAllowed, "licence_not_issued"},
		{license.ErrNoKeys, "licence_no_keys"},
	} {
		if strings.HasPrefix(st.Reason, c.err.Error()) {
			return c.code
		}
	}
	if strings.Contains(st.Reason, "another installation") {
		return "licence_other_install"
	}
	return "licence_invalid"
}
