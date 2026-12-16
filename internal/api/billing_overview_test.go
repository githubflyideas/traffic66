package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// overviewServer is the billing fixture with a second, quiet product
// line and a named host, so every grouping has something to group.
func overviewServer(t *testing.T) (*Server, time.Time) {
	t.Helper()
	s, ts := billingServer(t)
	if err := s.Inv.Parse("product Shop vip=203.0.113.10,203.0.113.11\n" +
		"product Other vip=203.0.113.20\n" +
		"net 203.0.113.0/28 DMZ\n" +
		"host 198.51.100.9 Spare box\n"); err != nil {
		t.Fatal(err)
	}
	// the subnet path reads the billing summaries, so the same flows are
	// folded there too, into the five-minute row settling would leave
	// them in
	hour := ts.Truncate(5 * time.Minute)
	for _, f := range []struct {
		src, dst string
		wire     uint64
	}{{"198.51.100.7", "203.0.113.10", 1000}, {"203.0.113.10", "198.51.100.7", 9000},
		{"203.0.113.10", "203.0.113.11", 5000}, {"203.0.113.11", "198.51.100.7", 2000}} {
		if _, err := s.Store.DB.Exec(`INSERT INTO r_bill VALUES (?, false, ?, ?, ?)`,
			hour, f.src, f.dst, f.wire); err != nil {
			t.Fatal(err)
		}
	}
	return s, ts
}

func TestBillingOverviewGroupings(t *testing.T) {
	s, ts := overviewServer(t)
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
	// by product line: Shop carries the 17000, Other is quiet, and the
	// summary is the rows added up
	w, ov := get("/api/billing/overview?group_by=product&" + win)
	if w.Code != 200 || len(ov.Rows) != 2 || ov.Summary.Bytes != 17000 ||
		ov.Rows[0].Name != "Shop" || ov.Rows[0].Bytes != 17000 || ov.Rows[0].Inside != 5000 ||
		ov.Rows[0].Share != 1 || ov.Summary.Objects != 2 {
		t.Fatalf("product overview: %d %+v", w.Code, ov)
	}
	var trendSum uint64
	for _, p := range ov.Trend {
		trendSum += p.Bytes
	}
	if trendSum != ov.Summary.Bytes {
		t.Errorf("trend adds to %d, summary %d", trendSum, ov.Summary.Bytes)
	}
	// by IP group: the named network bills like the addresses in it
	_, ov = get("/api/billing/overview?group_by=group&" + win)
	if len(ov.Rows) != 1 || ov.Rows[0].Name != "DMZ" || ov.Rows[0].Kind != "group" ||
		ov.Rows[0].Label != "203.0.113.0/28" || ov.Rows[0].Bytes != 17000 {
		t.Errorf("group rows: %+v", ov.Rows)
	}
	// by single IP: the members' own figures, inside traffic on both
	// sides; the older vip spelling answers the same
	_, ov = get("/api/billing/overview?group_by=ip&" + win)
	byName := map[string]billingRow{}
	for _, r := range ov.Rows {
		byName[r.Name] = r
	}
	if byName["203.0.113.10"].Bytes != 15000 || byName["203.0.113.11"].Bytes != 7000 ||
		byName["203.0.113.10"].Label != "Shop" {
		t.Errorf("vip rows: %+v", ov.Rows)
	}
	// by subnet: the /24 the Shop VIPs stand in bills like the line
	_, ov = get("/api/billing/overview?group_by=subnet&" + win)
	found := false
	for _, r := range ov.Rows {
		if r.Name == "203.0.113.0/24" && r.Bytes == 17000 {
			found = true
		}
	}
	if !found {
		t.Errorf("subnet rows: %+v", ov.Rows)
	}
	// search narrows the rows, never the summary; sort is honoured
	_, ov = get("/api/billing/overview?group_by=product&search=oth&sort=name&order=asc&" + win)
	if len(ov.Rows) != 1 || ov.Rows[0].Name != "Other" || ov.Summary.Bytes != 17000 {
		t.Errorf("search: %+v", ov)
	}
	// pagination cuts the page, never the summary or the row count
	_, ov = get("/api/billing/overview?group_by=ip&limit=2&offset=1&" + win)
	if len(ov.Rows) != 2 || ov.TotalRows != 4 || ov.Summary.Objects != 4 {
		t.Errorf("page: rows %d total_rows %d objects %d", len(ov.Rows), ov.TotalRows, ov.Summary.Objects)
	}
	// the refusals carry a suggestion
	for path, code := range map[string]string{
		"/api/billing/overview?group_by=banana&" + win:           "bad_group_by",
		"/api/billing/overview?granularity=hour&" + win:          "bad_granularity",
		"/api/billing/overview?sort=banana&" + win:               "bad_sort",
		"/api/billing/export?group_by=product&format=xml&" + win: "bad_format",
		"/api/billing/export?group_by=product&split=all&" + win:  "bad_split",
		"/api/billing/overview?group_by=ip&limit=0&" + win:       "bad_limit",
	} {
		w := httptest.NewRecorder()
		if strings.Contains(path, "export") {
			s.billingExport(w, httptest.NewRequest("GET", path, nil))
		} else {
			s.billingOverviewPage(w, httptest.NewRequest("GET", path, nil))
		}
		if w.Code != 400 || !strings.Contains(w.Body.String(), `"`+code+`"`) ||
			!strings.Contains(w.Body.String(), `"suggestion"`) {
			t.Errorf("%s: %d %s, want 400 %s with a suggestion", path, w.Code, w.Body, code)
		}
	}
}

func TestBillingGroupedExport(t *testing.T) {
	s, ts := overviewServer(t)
	win := billingWindow(ts)
	// CSV: basis lines, the group's total, and the summary row reconcile
	w := httptest.NewRecorder()
	s.billingExport(w, httptest.NewRequest("GET",
		"/api/billing/export?group_by=product&format=csv&"+win, nil))
	body := w.Body.String()
	if w.Code != 200 || !strings.Contains(body, "# basis:") ||
		!strings.Contains(body, "product,Shop,total,6000,16000,5000,17000") ||
		!strings.Contains(body, "summary,,total,6000,16000,5000,17000") {
		t.Fatalf("grouped csv: %d %s", w.Code, body)
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "billing-by-product") {
		t.Errorf("disposition: %s", cd)
	}
	// JSON: meta beside the same figures
	w = httptest.NewRecorder()
	s.billingExport(w, httptest.NewRequest("GET",
		"/api/billing/export?group_by=product&format=json&filename=bill-{group}-{month}&"+win, nil))
	var doc struct {
		Meta    map[string]any `json:"meta"`
		Summary billingSummary `json:"summary"`
		Rows    []billingRow   `json:"rows"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &doc) != nil ||
		doc.Summary.Bytes != 17000 || doc.Meta["group_by"] != "product" {
		t.Fatalf("grouped json: %d %s", w.Code, w.Body)
	}
	if cd := w.Header().Get("Content-Disposition"); !strings.Contains(cd, "bill-product-") ||
		!strings.HasSuffix(strings.TrimSuffix(cd, `"`), ".json") && !strings.Contains(cd, ".json") {
		t.Errorf("named disposition: %s", cd)
	}
	// split: one file per group in a zip, named by the template
	w = httptest.NewRecorder()
	s.billingExport(w, httptest.NewRequest("GET",
		"/api/billing/export?group_by=product&split=group&filename={object}-{month}&"+win, nil))
	if w.Code != 200 {
		t.Fatalf("split: %d %s", w.Code, w.Body)
	}
	zr, err := zip.NewReader(bytes.NewReader(w.Body.Bytes()), int64(w.Body.Len()))
	if err != nil || len(zr.File) != 2 {
		t.Fatalf("zip: %v, %d files", err, len(zr.File))
	}
	names := map[string]bool{}
	for _, f := range zr.File {
		names[f.Name] = true
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if strings.Contains(f.Name, "Shop") && !strings.Contains(string(b), "17000") {
			t.Errorf("shop file %s lacks its total: %s", f.Name, b)
		}
	}
	joined := ""
	for n := range names {
		joined += n + " "
	}
	if !strings.Contains(joined, "Shop-") || !strings.Contains(joined, "Other-") {
		t.Errorf("zip names: %s", joined)
	}
	// a name that cannot be a file name is refused with the nearest
	// name that can, never silently rewritten
	for _, bad := range []string{"../{object}", "a/b", "{banana}", "bill.txt", "a:b"} {
		w = httptest.NewRecorder()
		s.billingExport(w, httptest.NewRequest("GET",
			"/api/billing/export?group_by=product&filename="+bad+"&"+win, nil))
		if w.Code != 400 || !strings.Contains(w.Body.String(), `"bad_filename"`) ||
			!strings.Contains(w.Body.String(), `"suggestion"`) {
			t.Errorf("filename %q: %d %s, want 400 bad_filename with a suggestion", bad, w.Code, w.Body)
		}
	}
	// the single-object export carries the basis and takes a name too
	w = httptest.NewRecorder()
	s.billingExport(w, httptest.NewRequest("GET",
		"/api/billing/export?product=Shop&format=json&filename={object}-bill&"+win, nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"basis"`) ||
		!strings.Contains(w.Body.String(), `"bytes": 17000`) {
		t.Errorf("single json: %d %s", w.Code, w.Body)
	}
}

func TestExportName(t *testing.T) {
	zone := time.UTC
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, zone)
	to := from.AddDate(0, 1, 0)
	for _, tc := range []struct {
		tmpl, want string
		ok         bool
	}{
		{"", "Shop-20261201_20270101.csv", true},
		{"{object}-{month}", "Shop-2026-12.csv", true},
		{"{object}-{month}.csv", "Shop-2026-12.csv", true},
		{"账单-{object}", "账单-Shop.csv", true},
		{"../{object}", "Shop.csv", false},
		{"{nope}-{object}", "Shop.csv", false},
		{"bill.txt", "bill.csv", false},
		{"...", "Shop-20261201_20270101.csv", false},
	} {
		name, suggestion, ok := exportName(tc.tmpl, "Shop", "Shop", "product", from, to, zone, ".csv")
		got := name
		if !ok {
			got = suggestion
		}
		if ok != tc.ok || got != tc.want {
			t.Errorf("exportName(%q) = %q/%q ok=%v, want %q ok=%v",
				tc.tmpl, name, suggestion, ok, tc.want, tc.ok)
		}
	}
}

// A read-only account's overview, grouped export and statements are
// narrowed to its bound line by the server, whatever it asks for.
func TestReadonlyOverviewScope(t *testing.T) {
	s, ts := readonlyServer(t)
	if err := s.Inv.Parse("product Shop vip=203.0.113.10,203.0.113.11\n" +
		"product Other vip=203.0.113.20\n"); err != nil {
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
	// any grouping it asks for, the answer is its own line only
	for _, g := range []string{"product", "group", "ip", "vip", "subnet", "object"} {
		w := call("GET", "/api/billing/overview?group_by="+g+"&"+win, "", "shop", "shop-password-1")
		var ov billingOverview
		if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &ov) != nil ||
			len(ov.Rows) != 1 || ov.Rows[0].Name != "Shop" || ov.Summary.Bytes != 17000 {
			t.Errorf("ro overview %s: %d %s", g, w.Code, w.Body)
		}
	}
	w := call("GET", "/api/billing/export?group_by=vip&split=group&"+win, "", "shop", "shop-password-1")
	if w.Code != 200 || strings.Contains(w.Body.String(), "Other") {
		t.Errorf("ro grouped export: %d", w.Code)
	}
	// statements: its own line's frozen months, never another line's
	for _, group := range []string{"Shop", "Other"} {
		body := []byte(`{"format":1,"month":"2026-11","group":"` + group + `","bytes":17000}`)
		path := filepath.Join(s.statementDir(), "2026-11", statementName(group)+".json")
		if err := writeOnce(path, body); err != nil {
			t.Fatal(err)
		}
	}
	w = call("GET", "/api/statements", "", "shop", "shop-password-1")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"group":"Shop"`) ||
		strings.Contains(w.Body.String(), `"group":"Other"`) {
		t.Errorf("ro statements: %d %s", w.Code, w.Body)
	}
	other := "/api/statements/file?month=2026-11&file=" + statementName("Other") + ".json"
	if w := call("GET", other, "", "shop", "shop-password-1"); w.Code != 403 ||
		!strings.Contains(w.Body.String(), `"readonly_scope"`) {
		t.Errorf("ro other statement file: %d %s, want 403 readonly_scope", w.Code, w.Body)
	}
	own := "/api/statements/file?month=2026-11&file=" + statementName("Shop") + ".json"
	if w := call("GET", own, "", "shop", "shop-password-1"); w.Code != 200 {
		t.Errorf("ro own statement file: %d %s", w.Code, w.Body)
	}
	// a member of its own line asked for alone is still another
	// object than the line: refused, like every other object
	for _, path := range []string{
		"/api/billing?ip=203.0.113.10&" + win,
		"/api/billing?ip=203.0.113.20&" + win,
		"/api/billing?vip=203.0.113.10,203.0.113.11&" + win,
		"/api/billing?group=DMZ&" + win,
		"/api/billing/lookup?q=203.0.113.20",
		"/api/billing/lookup?q=203.0.113.0/24",
	} {
		if w := call("GET", path, "", "shop", "shop-password-1"); w.Code != 403 ||
			!strings.Contains(w.Body.String(), `"readonly_scope"`) {
			t.Errorf("ro %s: %d %s, want 403 readonly_scope", path, w.Code, w.Body)
		}
	}
	if w := call("GET", "/api/billing/lookup?q=Shop", "", "shop", "shop-password-1"); w.Code != 200 {
		t.Errorf("ro lookup own line: %d %s", w.Code, w.Body)
	}
	// and the administrator still sees both
	w = call("GET", "/api/statements", "", "admin", "admin-password-1")
	if !strings.Contains(w.Body.String(), `"group":"Other"`) {
		t.Errorf("admin statements: %s", w.Body)
	}
}

// The IP lookup settles typed text: one IP, an IP list, a CIDR, a
// product line or IP group name; near misses are refused with the
// nearest spelling that works, impossibilities plainly.
func TestBillingLookup(t *testing.T) {
	s, _ := overviewServer(t)
	lookup := func(q string) (*httptest.ResponseRecorder, map[string]any) {
		w := httptest.NewRecorder()
		s.billingLookup(w, httptest.NewRequest("GET", "/api/billing/lookup?q="+q, nil))
		var out map[string]any
		json.Unmarshal(w.Body.Bytes(), &out)
		return w, out
	}
	for q, want := range map[string][2]string{
		"203.0.113.10":              {"vip", "203.0.113.10"},
		"203.0.113.10,203.0.113.11": {"vip", "203.0.113.10,203.0.113.11"},
		"203.0.113.0/24":            {"subnet", "203.0.113.0/24"},
		"Shop":                      {"product", "Shop"},
		"DMZ":                       {"group", "DMZ"},
		"2001:db8::1":               {"vip", "2001:db8::1"},
	} {
		w, out := lookup(q)
		if w.Code != 200 || out["kind"] != want[0] || out["name"] != want[1] {
			t.Errorf("lookup %q: %d %v, want %v", q, w.Code, out, want)
		}
	}
	// a single IP says where it belongs
	if _, out := lookup("203.0.113.10"); out["product"] != "Shop" || out["network"] != "DMZ" {
		t.Errorf("lookup belonging: %v", out)
	}
	// ambiguous forms: refused, with the recommended spelling
	for q, suggestion := range map[string]string{
		"203.0.113.10/24":           "203.0.113.0/24",
		"203.0.113.10/33":           "203.0.113.0/24",
		"203.0.113.010":             "203.0.113.10",
		"203。0。113。10":              "203.0.113.10",
		"203.0.113.10，203.0.113.11": "203.0.113.10,203.0.113.11",
	} {
		w, out := lookup(q)
		if w.Code != 400 || out["code"] != "bad_ip" || out["suggestion"] != suggestion {
			t.Errorf("lookup %q: %d %v, want 400 bad_ip suggesting %s", q, w.Code, out, suggestion)
		}
	}
	// impossible forms: refused plainly
	for _, q := range []string{"", "banana", "999.1.1.1", "203.0.113", "203.0.113.10/24/1"} {
		w, out := lookup(q)
		if w.Code != 400 || out["code"] != "bad_ip" {
			t.Errorf("lookup %q: %d %v, want 400 bad_ip", q, w.Code, out)
		}
	}
}
