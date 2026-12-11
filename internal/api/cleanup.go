package api

import (
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

// cleanupDays are the ages offered for deleting old data.
var cleanupDays = []int{120, 90, 60, 30, 7}

// getCleanup shows what each cleanup would remove.
func (s *Server) getCleanup(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	type opt struct {
		Days int `json:"days"` // 0: all
		store.PurgeSize
	}
	var opts []opt
	for _, d := range cleanupDays {
		opts = append(opts, opt{d, s.Store.PurgeSizeBefore(now.AddDate(0, 0, -d))})
	}
	all := s.Store.PurgeSizeBefore(time.Time{})
	opts = append(opts, opt{0, all})
	u := s.Store.Usage()
	// the database file shrinks too: count its share by records
	for i := range opts {
		if all.Rows > 0 {
			opts[i].Bytes = max(opts[i].Bytes, u.DiskBytes*opts[i].Rows/all.Rows)
		}
	}
	exps, _ := s.Store.StoredExporters()
	writeJSON(w, http.StatusOK, map[string]any{"options": opts, "disk_bytes": u.DiskBytes, "oldest": u.Oldest, "exporters": exps})
}

// cleanupBody is what the cleanup calls take. Nothing is deleted without
// confirm; deleting everything also needs all, and the browser's sign-in:
// an API token is for programs, and a program that should empty the
// installation is not something to allow by a typo in a days field.
type cleanupBody struct {
	Days    *int `json:"days"`
	Confirm bool `json:"confirm"`
	All     bool `json:"all"`
}

// checkCleanup checks a cleanup request: it answers and returns false when
// the request may not go ahead. before is zero for all data.
func checkCleanup(w http.ResponseWriter, r *http.Request, in cleanupBody) (before time.Time, ok bool) {
	if in.Days == nil {
		fail(w, bad("days missing"))
		return
	}
	if *in.Days < 0 {
		fail(w, bad("days must be 0 or more"))
		return
	}
	if !in.Confirm {
		fail(w, bad("confirm=true required"))
		return
	}
	if *in.Days == 0 {
		if !in.All {
			fail(w, bad("days 0 deletes everything: all=true required"))
			return
		}
		if viaToken(r) {
			writeErr(w, http.StatusForbidden, "session_required", nil)
			return
		}
		return time.Time{}, true
	}
	return time.Now().AddDate(0, 0, -*in.Days), true
}

// postCleanup deletes the flow data older than the given days (0 with all:
// all of it). The billing summaries and cost samples are not part of it.
func (s *Server) postCleanup(w http.ResponseWriter, r *http.Request) {
	var in cleanupBody
	if err := decodeJSON(w, r, 1024, &in, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	before, ok := checkCleanup(w, r, in)
	if !ok {
		return
	}
	if s.Pipe != nil {
		s.Pipe.Forget(before)
	}
	disk := s.Store.Usage().DiskBytes
	done, err := s.Store.PurgeBefore(before)
	if err != nil {
		fail(w, err)
		return
	}
	// what was freed on disk, including files rewritten without old records
	done.Bytes = max(0, disk-s.Store.Usage().DiskBytes)
	s.audit("cleanup by %s: flow data %s deleted, %d records", cleanupWho(r), cleanupWhat(before), done.Rows)
	writeJSON(w, http.StatusOK, done)
}

// postPurgeBilling deletes the billing summaries and the upstream cost
// samples older than the given days (0 with all: every one). It is a call
// of its own: the figures are the only copy once the flow records are gone.
func (s *Server) postPurgeBilling(w http.ResponseWriter, r *http.Request) {
	var in cleanupBody
	if err := decodeJSON(w, r, 1024, &in, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	before, ok := checkCleanup(w, r, in)
	if !ok {
		return
	}
	if viaToken(r) {
		writeErr(w, http.StatusForbidden, "session_required", nil)
		return
	}
	n, err := s.Store.PurgeBilling(before)
	if err != nil {
		fail(w, err)
		return
	}
	s.audit("cleanup by %s: billing data %s deleted, %d rows", cleanupWho(r), cleanupWhat(before), n)
	writeJSON(w, http.StatusOK, map[string]any{"rows": n})
}

func cleanupWho(r *http.Request) string {
	if u := userOf(r); u != "" {
		return u
	}
	return "this machine"
}

func cleanupWhat(before time.Time) string {
	if before.IsZero() {
		return "all"
	}
	return "before " + before.UTC().Format("2006-01-02")
}

// allowed reports whether a registered-only feature may be used, and
// answers the request when it may not. An installation with no licence
// checker at all (the offline sandbox) is treated as unregistered: the
// answer is never more permissive than a missing licence.
//
// The registered build's features call it (-tags=pro); this build has
// none that do.
//
//lint:ignore U1000 used by the registered build
func (s *Server) allowed(w http.ResponseWriter, feature string) bool {
	if s.License != nil && s.License.State().Allowed(feature) {
		return true
	}
	writeErr(w, http.StatusForbidden, "not_registered", map[string]any{"feature": feature})
	return false
}

// postPurgeExporter deletes all flow records of one device, for a device
// whose data should not be there (forged or broken exports). It asks for
// the device's address and an explicit confirmation.
func (s *Server) postPurgeExporter(w http.ResponseWriter, r *http.Request) {
	typ, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if typ != "application/json" {
		writeErr(w, http.StatusBadRequest, "bad_request", map[string]any{"message": "application/json required"})
		return
	}
	var in struct {
		Exporter string `json:"exporter"`
		Confirm  bool   `json:"confirm"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&in); err != nil || !in.Confirm {
		writeErr(w, http.StatusBadRequest, "bad_request", map[string]any{"message": "exporter and confirm=true required"})
		return
	}
	a, err := netip.ParseAddr(strings.TrimSpace(in.Exporter))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_exporter", nil)
		return
	}
	disk := s.Store.Usage().DiskBytes
	var done store.PurgeSize
	if s.Pipe != nil {
		done, err = s.Pipe.PurgeExporter(a.Unmap().String())
	} else {
		done, err = s.Store.PurgeExporter(a.Unmap().String())
	}
	if err != nil {
		fail(w, err)
		return
	}
	done.Bytes = max(0, disk-s.Store.Usage().DiskBytes)
	s.audit("cleanup by %s: %d flow records of device %s deleted", cleanupWho(r), done.Rows, a.Unmap())
	writeJSON(w, http.StatusOK, done)
}
