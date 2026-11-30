package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/store"
)

// A list uploaded today finds the contacts already stored, trusted
// addresses left out; without the pages feature it is refused.
func TestRetroSearch(t *testing.T) {
	st, err := store.Open(store.Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Now().UTC().Truncate(time.Minute)
	mk := func(ago time.Duration, cli, srv string, wire uint64, dir uint8) store.Row {
		return store.Row{TS: now.Add(-ago), Src: cli, Dst: srv, Client: cli, Server: srv,
			Bytes: wire, Wire: wire, Pkts: 1, Flows: 1, Exporter: "10.0.0.1", Dir: dir}
	}
	if err := st.AppendRows([]store.Row{
		mk(72*time.Hour, "10.1.1.5", "203.0.113.200", 5000, store.DirOutbound),
		mk(2*time.Hour, "10.1.1.5", "203.0.113.200", 1000, store.DirOutbound),
		mk(time.Hour, "198.51.100.9", "10.1.1.80", 700, store.DirInbound),
		mk(time.Hour, "10.1.1.6", "192.0.2.53", 300, store.DirOutbound),
		mk(time.Hour, "10.1.1.6", "8.8.8.8", 900, store.DirOutbound),
	}); err != nil {
		t.Fatal(err)
	}
	run := func(s *Server, body string) (int, map[string]any) {
		w := httptest.NewRecorder()
		s.paidOnly("retro", s.retroSearch)(w, httptest.NewRequest("POST", "/api/threats/retro", strings.NewReader(body)))
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	s := registered(t)
	s.Store, s.Thr, s.DataDir = st, enrich.NewThreats(), t.TempDir()
	for _, b := range []string{`{"name":"ioc","text":"203.0.113.200\n198.51.100.0/24\n192.0.2.53\n"}`} {
		w := httptest.NewRecorder()
		s.putThreatList(w, httptest.NewRequest("POST", "/", strings.NewReader(b)))
		if w.Code != 200 {
			t.Fatal(w.Code, w.Body)
		}
	}
	w := httptest.NewRecorder()
	s.putTrusted(w, httptest.NewRequest("POST", "/", strings.NewReader(`{"text":"192.0.2.53"}`)))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	code, out := run(s, `{"name":"ioc"}`)
	if code != 200 {
		t.Fatal(code, out)
	}
	rows, _ := out["rows"].([]any)
	if out["listed"] != float64(2) || len(rows) != 2 {
		t.Fatalf("%v", out)
	}
	first := rows[0].(map[string]any)
	if first["remote"] != "203.0.113.200" || first["wire"] != float64(6000) || first["flows"] != float64(2) {
		t.Fatalf("first contact: %v", first)
	}
	if rows[1].(map[string]any)["remote"] != "198.51.100.9" {
		t.Fatalf("second contact: %v", rows[1])
	}
	if code, _ := run(s, `{"name":"nope"}`); code != 400 {
		t.Errorf("an unknown list: %d", code)
	}
	std := registeredAs(t, "standard")
	std.Store, std.Thr, std.DataDir = st, s.Thr, s.DataDir
	if code, out := run(std, `{"name":"ioc"}`); code == 200 || out["code"] != "not_registered" {
		t.Errorf("standard licence: %d %v", code, out)
	}
}
