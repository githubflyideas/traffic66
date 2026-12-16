package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/enrich"
)

// A list imported from the page is saved where the startup loader reads
// it, and is in use at once.
func TestThreatListImport(t *testing.T) {
	dir := t.TempDir()
	s := &Server{Thr: enrich.NewThreats(), DataDir: dir}
	call := func(method, url, body string) int {
		w := httptest.NewRecorder()
		r := httptest.NewRequest(method, url, strings.NewReader(body))
		if method == "POST" {
			s.putThreatList(w, r)
		} else {
			s.deleteThreatList(w, r)
		}
		return w.Code
	}
	if c := call("POST", "/api/threats/lists", `{"name":"drop","text":"# Spamhaus DROP\n198.51.100.0/24 ; SBL1\n203.0.113.66\n"}`); c != 200 {
		t.Fatal(c)
	}
	if got := s.Thr.Match(netip.MustParseAddr("198.51.100.7")); got != "drop" {
		t.Fatalf("not in use: %q", got)
	}
	if b, err := os.ReadFile(filepath.Join(dir, "threats", "drop.txt")); err != nil || !strings.Contains(string(b), "203.0.113.66") {
		t.Fatalf("not saved: %v", err)
	}
	for _, bad := range []string{`{"name":"../etc","text":"1.2.3.4"}`, `{"name":"x","text":"no addresses here"}`, `{"name":"","text":"1.2.3.4"}`} {
		if c := call("POST", "/api/threats/lists", bad); c != 400 {
			t.Errorf("%s accepted: %d", bad, c)
		}
	}
	if c := call("DELETE", "/api/threats/lists?name=drop", ""); c != 200 {
		t.Fatal(c)
	}
	if s.Thr.Match(netip.MustParseAddr("198.51.100.7")) != "" || len(s.Thr.Lists()) != 0 {
		t.Fatal("the list is still in use")
	}
	if _, err := os.Stat(filepath.Join(dir, "threats", "drop.txt")); !os.IsNotExist(err) {
		t.Fatal("the file is still there")
	}
}

// The note, the expiry and the trusted addresses are kept on disk and
// read back at start-up.
func TestThreatListSettings(t *testing.T) {
	dir := t.TempDir()
	s := &Server{Thr: enrich.NewThreats(), DataDir: dir}
	post := func(h func(w http.ResponseWriter, r *http.Request), body string) (int, string) {
		w := httptest.NewRecorder()
		h(w, httptest.NewRequest("POST", "/", strings.NewReader(body)))
		return w.Code, w.Body.String()
	}
	if c, b := post(s.putThreatList, `{"name":"ioc","text":"ip,seen\n192.0.2.7,today\n","note":"case 12","expires":"2000-01-01","file":"export.csv"}`); c != 200 {
		t.Fatal(c, b)
	}
	if !s.Thr.Expired("ioc") || s.Thr.Match(netip.MustParseAddr("192.0.2.7")) != "" {
		t.Fatal("an expired list is in use")
	}
	if c, b := post(s.putThreatList, `{"name":"ioc","expires":""}`); c != 200 {
		t.Fatal(c, b)
	}
	if s.Thr.Match(netip.MustParseAddr("192.0.2.7")) != "ioc" {
		t.Fatal("clearing the expiry did not apply")
	}
	info := s.threatListInfo()
	if len(info) != 1 || info[0].Note != "case 12" || info[0].File != "export.csv" || info[0].Uploaded.IsZero() || info[0].Entries != 1 {
		t.Fatalf("%+v", info)
	}
	if c, _ := post(s.putThreatList, `{"name":"none","note":"x"}`); c != 400 {
		t.Error("a note for a list that is not there was taken")
	}
	if c, _ := post(s.putThreatList, `{"name":"ioc","expires":"soon"}`); c != 400 {
		t.Error("a bad expiry was taken")
	}
	if c, _ := post(s.putTrusted, `{"text":"AS64500"}`); c != 400 {
		t.Error("an AS number was trusted")
	}
	if c, b := post(s.putTrusted, `{"text":"192.0.2.0/29 # our scanner"}`); c != 200 {
		t.Fatal(c, b)
	}
	if s.Thr.Match(netip.MustParseAddr("192.0.2.7")) != "" {
		t.Fatal("a trusted address matched")
	}
	// as at start-up: the files are read again into a new set
	thr := enrich.NewThreats()
	if _, err := thr.Add("ioc", strings.NewReader("192.0.2.7\n198.51.100.1\n")); err != nil {
		t.Fatal(err)
	}
	if err := LoadThreatSettings(dir, thr); err != nil {
		t.Fatal(err)
	}
	if thr.TrustedLen() != 1 || thr.Match(netip.MustParseAddr("192.0.2.7")) != "" || thr.Match(netip.MustParseAddr("198.51.100.1")) != "ioc" {
		t.Fatal("settings not read back")
	}
	if c, _ := post(s.putTrusted, `{"text":""}`); c != 200 || s.Thr.TrustedLen() != 0 {
		t.Fatal("trusted addresses not cleared")
	}
}

// A list carrying private space (FireHOL level 1 carries the bogons) is
// loaded without it and says how many entries were left out; one with
// nothing else in it is refused rather than loaded empty.
func TestThreatListLeavesOutPrivateSpace(t *testing.T) {
	s := &Server{Thr: enrich.NewThreats(), DataDir: t.TempDir()}
	post := func(body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		s.putThreatList(w, httptest.NewRequest("POST", "/api/threats/lists", strings.NewReader(body)))
		var j map[string]any
		json.Unmarshal(w.Body.Bytes(), &j)
		return w.Code, j
	}
	c, j := post(`{"name":"firehol","text":"0.0.0.0/8\n10.0.0.0/8\n192.168.0.0/16\n1.10.16.0/20\n"}`)
	if c != 200 || j["skipped"] != float64(3) || j["entries"] != float64(1) {
		t.Fatalf("%d %v", c, j)
	}
	if s.Thr.Match(netip.MustParseAddr("10.1.2.3")) != "" || s.Thr.Match(netip.MustParseAddr("1.10.16.1")) != "firehol" {
		t.Fatal("matches")
	}
	if c, j := post(`{"name":"bogons","text":"10.0.0.0/8\n192.168.0.0/16\n"}`); c != 400 || j["code"] != "list_reserved" {
		t.Fatalf("%d %v", c, j)
	}
}
