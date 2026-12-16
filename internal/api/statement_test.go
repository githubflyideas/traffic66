package api

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

func lastMonth() (string, time.Time) {
	now := time.Now().UTC()
	first := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, -1, 0)
	return first.Format("2006-01"), first
}

func statementServer(t *testing.T) (*Server, string) {
	// the rows billingServer makes must not fall into the month under test:
	// two hours ago is last month during the first two hours of a month,
	// and the figures below came out too high then. The start of this month
	// is always this month and always past.
	n := time.Now().UTC()
	s, _ := billingServerAt(t, time.Date(n.Year(), n.Month(), 1, 0, 0, 0, 0, time.UTC))
	month, first := lastMonth()
	mk := func(h int, src, dst string, wire uint64) store.Row {
		ts := first.Add(time.Duration(h) * time.Hour)
		return store.Row{TS: ts, Src: src, Dst: dst, Client: src, Server: dst,
			Bytes: wire, Wire: wire, Pkts: 1, Flows: 1, Exporter: "10.0.0.1", Dir: store.DirTransit}
	}
	if err := s.Store.AppendRows([]store.Row{mk(3, "198.51.100.7", "203.0.113.10", 4000), mk(3, "203.0.113.10", "198.51.100.7", 6000), mk(30, "203.0.113.11", "198.51.100.7", 2000)}); err != nil {
		t.Fatal(err)
	}
	return s, month
}

// A finished month is frozen once: the file holds the hourly figures, a
// checksum sits beside it, a second run changes nothing, and altering the
// file afterwards is found by the check.
func TestMonthlyStatementFreezeAndVerify(t *testing.T) {
	s, month := statementServer(t)
	w := httptest.NewRecorder()
	s.postStatement(w, httptest.NewRequest("POST", "/api/statements?month="+month+"&tz=0", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Shop") {
		t.Fatalf("freeze: %d %s", w.Code, w.Body)
	}
	files, _ := filepath.Glob(filepath.Join(s.DataDir, "statements", month, "*.json"))
	if len(files) != 1 {
		t.Fatalf("files: %v", files)
	}
	body, _ := os.ReadFile(files[0])
	var st struct {
		Group string  `json:"group"`
		Bytes uint64  `json:"bytes"`
		Step  int64   `json:"step"`
		Times []int64 `json:"times"`
	}
	if err := json.Unmarshal(body, &st); err != nil || st.Group != "Shop" || st.Bytes != 12000 || st.Step != 3600 {
		t.Fatalf("statement: %v %+v", err, st)
	}
	if n := len(st.Times); n < 28*24 || n > 31*24 {
		t.Errorf("hourly buckets: %d", n)
	}
	// a second run leaves the frozen file alone
	w = httptest.NewRecorder()
	s.postStatement(w, httptest.NewRequest("POST", "/api/statements?month="+month+"&tz=0", nil))
	again, _ := os.ReadFile(files[0])
	if string(again) != string(body) || strings.Contains(w.Body.String(), "Shop") {
		t.Errorf("a frozen month was written again: %s", w.Body)
	}
	check := func() (int, float64) {
		w := httptest.NewRecorder()
		s.verifyStatements(w, httptest.NewRequest("GET", "/api/statements/verify", nil))
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return int(out["checked"].(float64)), out["changed"].(float64)
	}
	if n, bad := check(); n != 1 || bad != 0 {
		t.Errorf("verify of an intact statement: %d checked, %v changed", n, bad)
	}
	os.Chmod(files[0], 0o644)
	os.WriteFile(files[0], []byte(strings.Replace(string(body), "12000", "12001", 1)), 0o644)
	if n, bad := check(); n != 1 || bad != 1 {
		t.Errorf("verify of an altered statement: %d checked, %v changed", n, bad)
	}
	// csv and json downloads
	w = httptest.NewRecorder()
	s.getStatementFile(w, httptest.NewRequest("GET", "/api/statements/file?month="+month+"&file="+filepath.Base(files[0])+"&format=csv", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "p95_bps") {
		t.Errorf("csv: %d %.80s", w.Code, w.Body)
	}
	// no path walks out of the directory
	w = httptest.NewRecorder()
	s.getStatementFile(w, httptest.NewRequest("GET", "/api/statements/file?month="+month+"&file=../../x.json", nil))
	if w.Code != 400 {
		t.Errorf("path escape: %d", w.Code)
	}
}

// A priced line's frozen statement carries its amount, and the list
// reads it back; a statement frozen before pricing existed lists no
// amount rather than an invented one.
func TestStatementListCarriesAmount(t *testing.T) {
	s, month := statementServer(t)
	if err := s.Inv.Parse("currency ¥\nproduct Shop vip=203.0.113.10,203.0.113.11 billing=volume included=0GB price=1000000/GB\n"); err != nil {
		t.Fatal(err)
	}
	s.Store.SetBillingObjects(s.Inv.BillingObjects())
	w := httptest.NewRecorder()
	s.postStatement(w, httptest.NewRequest("POST", "/api/statements?month="+month+"&tz=0", nil))
	if w.Code != 200 {
		t.Fatalf("freeze: %d %s", w.Code, w.Body)
	}
	rows := s.listStatements(false)
	// Shop carried 12000 bytes = 0.000012 GB at 1,000,000 per GB = 12
	if len(rows) != 1 || rows[0].Amount == nil || *rows[0].Amount != 12 || rows[0].Currency != "¥" {
		t.Fatalf("listed: %+v", rows)
	}
	// an old frozen file without a charge lists no amount
	dir := filepath.Join(s.DataDir, "statements", month)
	old := []byte(`{"format":1,"month":"` + month + `","group":"Old","frozen_at":1,"bytes":5,"p95_bps":7}`)
	if err := os.WriteFile(filepath.Join(dir, "Old-000000.json"), old, 0o444); err != nil {
		t.Fatal(err)
	}
	for _, r := range s.listStatements(false) {
		if r.Group == "Old" && r.Amount != nil {
			t.Errorf("old statement invented an amount: %+v", r)
		}
	}
}

func TestStatementOfOpenMonthIsRefused(t *testing.T) {
	s, _ := statementServer(t)
	w := httptest.NewRecorder()
	s.postStatement(w, httptest.NewRequest("POST", "/api/statements?month="+time.Now().UTC().Format("2006-01")+"&tz=0", nil))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "month_open") {
		t.Errorf("open month: %d %s", w.Code, w.Body)
	}
}

func TestStatementsNeedAPagesLicence(t *testing.T) {
	s, _ := statementServer(t)
	u := &Server{Store: s.Store, Inv: s.Inv, DataDir: s.DataDir}
	w := httptest.NewRecorder()
	u.paidOnly("statements", u.getStatements)(w, httptest.NewRequest("GET", "/api/statements", nil))
	if w.Code != 403 || !strings.Contains(w.Body.String(), "not_registered") {
		t.Errorf("unregistered: %d %s", w.Code, w.Body)
	}
}

func TestStatementName(t *testing.T) {
	a, b := statementName("Shop/A"), statementName("Shop A")
	if a == b || strings.ContainsAny(a, "/\\ ") {
		t.Errorf("%q %q", a, b)
	}
	if n := statementName("商城-主站"); !strings.HasPrefix(n, "商城-主站-") {
		t.Errorf("%q", n)
	}
}
