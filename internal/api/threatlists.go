package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/enrich"
)

// Threat lists are uploaded from the settings or dropped into
// <data>/threats by hand: one address, network or AS number per line, or
// a CSV export. Each is kept as <data>/threats/<name>.txt, with what the
// page records about it (when it was uploaded, a note, an expiry) beside
// it in <name>.meta.json, and is in use at once, without a restart.
// Trusted addresses, which no list matches, are kept in <data>/trusted.txt.
//
// Nothing is fetched from anywhere: every list is uploaded by the operator.

var threatName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,39}$`)

const (
	maxThreatList = 32 << 20
	maxTrusted    = 1 << 20
	maxNote       = 200
)

func (s *Server) threatDir() string { return filepath.Join(s.DataDir, "threats") }

func trustedPath(dataDir string) string { return filepath.Join(dataDir, "trusted.txt") }

// threatMeta is what is recorded about one list besides its entries.
type threatMeta struct {
	Uploaded time.Time `json:"uploaded,omitzero"`
	Note     string    `json:"note,omitempty"`
	Expires  time.Time `json:"expires,omitzero"`
	File     string    `json:"file,omitempty"`
}

func metaPath(dir, name string) string { return filepath.Join(dir, name+".meta.json") }

func readMeta(dir, name string) threatMeta {
	var m threatMeta
	if b, err := os.ReadFile(metaPath(dir, name)); err == nil {
		_ = json.Unmarshal(b, &m)
	}
	if m.Uploaded.IsZero() {
		if fi, err := os.Stat(filepath.Join(dir, name+".txt")); err == nil {
			m.Uploaded = fi.ModTime()
		}
	}
	return m
}

// LoadThreatSettings applies what the data directory records about the
// lists already loaded (their expiry) and the trusted addresses.
func LoadThreatSettings(dataDir string, thr *enrich.Threats) error {
	if dataDir == "" || thr == nil {
		return nil
	}
	dir := filepath.Join(dataDir, "threats")
	for name := range thr.Lists() {
		thr.SetExpiry(name, readMeta(dir, name).Expires)
	}
	f, err := os.Open(trustedPath(dataDir))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	e, err := enrich.ParseList(f)
	if err != nil {
		return err
	}
	thr.SetTrusted(e)
	return nil
}

// parseExpiry reads a date (the list stops matching when that day is over,
// in the server's time zone) or an RFC 3339 time; "" is no expiry.
func parseExpiry(v string) (time.Time, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		return time.Time{}, nil
	}
	if d, err := time.ParseInLocation("2006-01-02", v, time.Local); err == nil {
		return d.AddDate(0, 0, 1), nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t, nil
	}
	return time.Time{}, errors.New("the expiry is a date, as 2026-12-31")
}

// threatListInfo is one list as the settings show it.
type threatListInfo struct {
	Name     string    `json:"name"`
	Entries  int       `json:"entries"`
	Uploaded time.Time `json:"uploaded,omitzero"`
	Note     string    `json:"note,omitempty"`
	Expires  time.Time `json:"expires,omitzero"`
	Expired  bool      `json:"expired,omitempty"`
	File     string    `json:"file,omitempty"`
}

func (s *Server) threatListInfo() []threatListInfo {
	out := []threatListInfo{}
	if s.Thr == nil {
		return out
	}
	for name, n := range s.Thr.Lists() {
		m := threatMeta{}
		if s.DataDir != "" {
			m = readMeta(s.threatDir(), name)
		}
		out = append(out, threatListInfo{Name: name, Entries: n, Uploaded: m.Uploaded, Note: m.Note,
			Expires: m.Expires, Expired: s.Thr.Expired(name), File: m.File})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// getThreatLists answers the lists and the trusted addresses.
func (s *Server) getThreatLists(w http.ResponseWriter, r *http.Request) {
	out := map[string]any{"lists": s.threatListInfo(), "editable": s.Thr != nil && s.DataDir != ""}
	if s.Thr != nil {
		out["trusted_entries"] = s.Thr.TrustedLen()
	}
	if s.DataDir != "" {
		if b, err := os.ReadFile(trustedPath(s.DataDir)); err == nil {
			out["trusted"] = string(b)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// putThreatList uploads or replaces one list. Sent with no text, for a list
// that exists, it changes only the note and the expiry.
func (s *Server) putThreatList(w http.ResponseWriter, r *http.Request) {
	if s.Thr == nil || s.DataDir == "" {
		fail(w, unavailable("threat lists cannot be saved on this installation"))
		return
	}
	var in struct {
		Name    string  `json:"name"`
		Text    string  `json:"text"`
		Note    *string `json:"note"`
		Expires *string `json:"expires"`
		File    string  `json:"file"`
	}
	if err := decodeJSON(w, r, maxThreatList+4096, &in, "the list is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	in.Name = strings.TrimSuffix(strings.TrimSpace(in.Name), ".txt")
	if !threatName.MatchString(in.Name) {
		fail(w, bad("a list name is letters, digits, dot, dash or underscore, up to 40"))
		return
	}
	_, exists := s.Thr.Lists()[in.Name]
	dir := s.threatDir()
	m := threatMeta{}
	if exists {
		m = readMeta(dir, in.Name)
	}
	if in.Note != nil {
		note := strings.TrimSpace(strings.ReplaceAll(*in.Note, "\n", " "))
		if len([]rune(note)) > maxNote {
			fail(w, badf("a note is up to %d characters", maxNote))
			return
		}
		m.Note = note
	}
	if in.Expires != nil {
		at, err := parseExpiry(*in.Expires)
		if err != nil {
			failInput(w, err)
			return
		}
		m.Expires = at
	}
	var e enrich.Entries
	text := strings.TrimSpace(in.Text) != ""
	if text {
		var err error
		// read it on its own first: a file with no entry in it is refused
		// rather than replacing a working list with an empty one
		if e, err = enrich.ParseList(strings.NewReader(in.Text)); err != nil {
			failInput(w, err)
			return
		}
		if e.Len() == 0 && e.Skipped > 0 {
			writeErr(w, http.StatusBadRequest, "list_reserved", nil)
			return
		}
		if e.Len() == 0 {
			fail(w, bad("no address, network or AS number found in the list"))
			return
		}
		m.Uploaded = time.Now().UTC().Truncate(time.Second)
		m.File = filepath.Base(strings.TrimSpace(in.File))
		if m.File == "." {
			m.File = ""
		}
	} else if !exists {
		fail(w, bad("no address, network or AS number found in the list"))
		return
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		fail(w, err)
		return
	}
	if text {
		if err := atomicfile.WriteFile(filepath.Join(dir, in.Name+".txt"), []byte(in.Text), 0o644); err != nil {
			fail(w, err)
			return
		}
	}
	mb, _ := json.MarshalIndent(m, "", "  ")
	if err := atomicfile.WriteFile(metaPath(dir, in.Name), mb, 0o644); err != nil {
		fail(w, err)
		return
	}
	if text {
		s.Thr.Set(in.Name, e)
	}
	s.Thr.SetExpiry(in.Name, m.Expires)
	// skipped: entries in private or reserved space, left out (see ParseList)
	writeJSON(w, http.StatusOK, map[string]any{"name": in.Name, "entries": s.Thr.Lists()[in.Name], "skipped": e.Skipped, "lists": s.threatListInfo()})
}

// deleteThreatList stops using one list and deletes its files.
func (s *Server) deleteThreatList(w http.ResponseWriter, r *http.Request) {
	if s.Thr == nil || s.DataDir == "" {
		fail(w, unavailable("threat lists cannot be changed on this installation"))
		return
	}
	name := r.URL.Query().Get("name")
	if !threatName.MatchString(name) {
		fail(w, bad("bad list name"))
		return
	}
	if _, ok := s.Thr.Lists()[name]; !ok {
		fail(w, badf("no list called %s", name))
		return
	}
	for _, p := range []string{filepath.Join(s.threatDir(), name+".txt"), metaPath(s.threatDir(), name)} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			fail(w, err)
			return
		}
	}
	s.Thr.Remove(name)
	writeJSON(w, http.StatusOK, map[string]any{"lists": s.threatListInfo()})
}

// putTrusted replaces the trusted addresses; an empty text clears them.
func (s *Server) putTrusted(w http.ResponseWriter, r *http.Request) {
	if s.Thr == nil || s.DataDir == "" {
		fail(w, unavailable("trusted addresses cannot be saved on this installation"))
		return
	}
	var in struct {
		Text string `json:"text"`
	}
	if err := decodeJSON(w, r, maxTrusted+4096, &in, "the list is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	e, err := enrich.ParseList(strings.NewReader(in.Text))
	if err != nil {
		failInput(w, err)
		return
	}
	if len(e.ASNs) > 0 {
		fail(w, bad("trusted entries are addresses or networks; AS numbers are not taken here"))
		return
	}
	if strings.TrimSpace(in.Text) != "" && e.Len() == 0 {
		fail(w, bad("no address or network found in the list"))
		return
	}
	if err := os.MkdirAll(s.DataDir, 0o755); err != nil {
		fail(w, err)
		return
	}
	if err := atomicfile.WriteFile(trustedPath(s.DataDir), []byte(in.Text), 0o644); err != nil {
		fail(w, err)
		return
	}
	s.Thr.SetTrusted(e)
	writeJSON(w, http.StatusOK, map[string]any{"trusted_entries": s.Thr.TrustedLen()})
}
