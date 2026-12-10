package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Priced objects answer with amounts: a pool bills its members once,
// a member row carries no amount of its own, the summary is the
// entities added up, and a read-only account bound to a member sees
// no pool amount.
func TestBillingAmountsAndPool(t *testing.T) {
	s, ts := billingServer(t)
	if err := s.Inv.Parse("currency ¥\n" +
		"product Shop vip=203.0.113.10,203.0.113.11 billing=volume included=0GB price=1000000/GB\n" +
		"product Other vip=203.0.113.20 billing=95 commit=1Mbps price=3000/Mbps\n" +
		"pool Estate members=Shop,Other billing=volume included=0GB price=1000000/GB\n"); err != nil {
		t.Fatal(err)
	}
	s.Store.SetBillingObjects(s.Inv.BillingObjects())
	win := billingWindow(ts)
	get := func(path string) (*httptest.ResponseRecorder, billingOverview) {
		w := httptest.NewRecorder()
		s.billingOverviewPage(w, httptest.NewRequest("GET", path, nil))
		var ov billingOverview
		if w.Code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &ov); err != nil {
				t.Fatal(err)
			}
		}
		return w, ov
	}
	// Shop carried 17000 bytes; the pool amount is 17000/1e9 GB at
	// 1,000,000 per GB = 17, and it is the whole summary
	_, ov := get("/api/billing/overview?group_by=pool&" + win)
	if len(ov.Rows) != 1 || ov.Rows[0].Charge == nil || ov.Rows[0].Charge.Amount != 17 {
		t.Fatalf("pool rows: %+v", ov.Rows)
	}
	if ov.Summary.Amount == nil || *ov.Summary.Amount != 17 || ov.Currency != "¥" {
		t.Fatalf("summary: %+v currency %q", ov.Summary, ov.Currency)
	}
	// member rows: method and pool named, no amount
	_, ov = get("/api/billing/overview?group_by=product&" + win)
	for _, r := range ov.Rows {
		if r.Charge != nil || r.Pool != "Estate" || r.Method != "volume" {
			t.Errorf("member row %+v carries an amount or no pool", r)
		}
	}
	// the pool detail prices; the member detail does not
	w := httptest.NewRecorder()
	s.billing(w, httptest.NewRequest("GET", "/api/billing?pool=Estate&"+win, nil))
	var out billingOut
	json.Unmarshal(w.Body.Bytes(), &out)
	if w.Code != 200 || out.Charge == nil || out.Charge.Amount != 17 || len(out.PoolMembers) != 2 {
		t.Fatalf("pool detail: %d %+v", w.Code, out.Charge)
	}
	w = httptest.NewRecorder()
	s.billing(w, httptest.NewRequest("GET", "/api/billing?product=Shop&"+win, nil))
	out = billingOut{}
	json.Unmarshal(w.Body.Bytes(), &out)
	if out.Charge != nil || out.Pool != "Estate" {
		t.Fatalf("member detail: %+v pool %q", out.Charge, out.Pool)
	}
	// export carries the amount columns
	w = httptest.NewRecorder()
	s.billingExport(w, httptest.NewRequest("GET", "/api/billing/export?group_by=pool&"+win, nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), "method,dir,pool") ||
		!strings.Contains(w.Body.String(), ",17") {
		t.Fatalf("export: %d %s", w.Code, w.Body)
	}
}

// The 95th percentile over the 5-minute samples: a known sample
// sequence prices to a known amount, with the set-aside periods
// named. 100 buckets, the higher side ramping 1..100 Mbps, commit
// 50 Mbps at 100/Mbps: the 95th is 95 Mbps, overage 45, amount
// 50*100 + 45*100 = 9500.
func TestBilling95FromSamples(t *testing.T) {
	s, ts := billingServer(t)
	if err := s.Inv.Parse("product Shop vip=203.0.113.10,203.0.113.11 billing=95 commit=50Mbps price=100/Mbps\n"); err != nil {
		t.Fatal(err)
	}
	base := ts.Truncate(5 * time.Minute).Add(-100 * 5 * time.Minute)
	for i := 1; i <= 100; i++ {
		at := base.Add(time.Duration(i-1) * 5 * time.Minute)
		out := uint64(i) * 1000000 * 300 / 8 // i Mbps for 300 s, in bytes
		if _, err := s.Store.DB.Exec(`INSERT INTO r_bill5 VALUES (?, 'product:Shop', 0, ?, 0)`, at, out); err != nil {
			t.Fatal(err)
		}
	}
	win := "from=" + strconv.FormatInt(base.UnixMilli(), 10) + "&to=" + strconv.FormatInt(base.Add(100*5*time.Minute).UnixMilli(), 10)
	w := httptest.NewRecorder()
	s.billing(w, httptest.NewRequest("GET", "/api/billing?product=Shop&"+win, nil))
	var out billingOut
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if w.Code != 200 || out.Charge == nil {
		t.Fatalf("detail: %d %s", w.Code, w.Body)
	}
	if out.Charge.Rate95 != 95e6 || out.Charge.Amount != 9500 || out.P95Step != 300 {
		t.Fatalf("charge = %+v step %d", out.Charge, out.P95Step)
	}
	if out.Charge.Samples != 100 || len(out.Charge.Dropped) != 5 {
		t.Fatalf("samples %d dropped %v", out.Charge.Samples, out.Charge.Dropped)
	}
}

// A read-only account bound to a pool member cannot read the pool:
// the pool's amount is other members' bills too.
func TestReadonlyPoolScope(t *testing.T) {
	s, ts := readonlyServer(t)
	if err := s.Inv.Parse("product Shop vip=203.0.113.10,203.0.113.11 billing=volume price=1000000/GB\n" +
		"product Other vip=203.0.113.20\n" +
		"pool Estate members=Shop,Other billing=volume price=1000000/GB\n"); err != nil {
		t.Fatal(err)
	}
	h := s.Handler()
	call := func(method, path, body, user, pass string) *httptest.ResponseRecorder {
		var r *http.Request
		if body != "" {
			r = httptest.NewRequest(method, path, strings.NewReader(body))
		} else {
			r = httptest.NewRequest(method, path, nil)
		}
		r.SetBasicAuth(user, pass)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	if w := call("POST", "/api/readonly",
		`{"user":"shop","password":"shop-password-1","kind":"product","object":"Shop"}`,
		"admin", "admin-password-1"); w.Code != 200 {
		t.Fatalf("create readonly: %d %s", w.Code, w.Body)
	}
	win := billingWindow(ts)
	for _, path := range []string{
		"/api/billing?pool=Estate&" + win,
		"/api/billing/lookup?q=Estate",
		"/api/billing/export?pool=Estate&" + win,
	} {
		if w := call("GET", path, "", "shop", "shop-password-1"); w.Code != 403 ||
			!strings.Contains(w.Body.String(), `"readonly_scope"`) {
			t.Errorf("ro %s: %d %s, want 403 readonly_scope", path, w.Code, w.Body)
		}
	}
	// its own line answers, with the pool named and no amount
	w := call("GET", "/api/billing/overview?group_by=pool&"+win, "", "shop", "shop-password-1")
	var ov billingOverview
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ov) != nil || len(ov.Rows) != 1 ||
		ov.Rows[0].Name != "Shop" || ov.Rows[0].Charge != nil || ov.Summary.Amount != nil {
		t.Errorf("ro pool overview: %d %s", w.Code, w.Body)
	}
}
