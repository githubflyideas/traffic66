package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/billing"
	"github.com/githubflyideas/traffic66/internal/contract"
)

func custCall(h http.HandlerFunc, method, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h(w, httptest.NewRequest(method, path, strings.NewReader(body)))
	return w
}

// Customers and contracts are saved, refused when wrong, and an
// installation that is not registered is answered not_registered.
func TestCustomerBillingBook(t *testing.T) {
	s, _ := billingServer(t)
	book, err := billing.Open(filepath.Join(t.TempDir(), "billing"))
	if err != nil {
		t.Fatal(err)
	}
	s.Cust = book
	put := s.custAPI().on(s.custAPI().custPutCustomer)
	if w := custCall(put, "POST", "/x", `{"id":"acme","name":"Acme","currency":"CNY","exponent":2}`); w.Code != 200 {
		t.Fatalf("customer: %d %s", w.Code, w.Body)
	}
	if w := custCall(put, "POST", "/x", `{"id":"bad id","name":"x","currency":"CNY","exponent":2}`); w.Code != 400 {
		t.Fatalf("bad id accepted: %d", w.Code)
	}
	contractJSON := func(id, product string) string {
		return `{"id":"` + id + `","customer":"acme","name":"k","start":"2025-12-01","items":[{"id":"bw","name":"Bandwidth",
		"objects":["` + product + `"],"combine":"pool","rule":{"id":"r","measure":"percentile","percentile":"95","direction":"in",
		"unit":"mbps","round":"up","tier_mode":"graduated","tiers":[{"price":"10"}],"exponent":2}}]}`
	}
	putK := s.custAPI().on(s.custAPI().custPutContract)
	if w := custCall(putK, "POST", "/x", contractJSON("k1", "Nothing")); w.Code != 400 {
		t.Fatalf("a product the inventory lacks was accepted: %d", w.Code)
	}
	if w := custCall(putK, "POST", "/x", contractJSON("k1", "Shop")); w.Code != 200 {
		t.Fatalf("contract: %d %s", w.Code, w.Body)
	}
	if w := custCall(putK, "POST", "/x", contractJSON("k2", "Shop")); w.Code != 400 {
		t.Fatalf("one product billed by two contracts: %d", w.Code)
	}
	w := custCall(s.custAPI().on(s.custAPI().custBook), "GET", "/x", "")
	var got struct {
		Customers, Contracts []json.RawMessage
		Products             []string
	}
	json.Unmarshal(w.Body.Bytes(), &got)
	if len(got.Customers) != 1 || len(got.Contracts) != 1 || len(got.Products) != 1 {
		t.Fatalf("book: %s", w.Body)
	}
	// the open cycle is previewed, not frozen
	if w := custCall(s.custAPI().on(s.custAPI().custPreview), "GET", "/x?contract=k1", ""); w.Code != 200 {
		t.Fatalf("preview: %d %s", w.Code, w.Body)
	}
	if w := custCall(s.custAPI().on(s.custAPI().custFreeze), "POST", "/x", `{"contract":"k1"}`); w.Code != 400 {
		t.Fatalf("an open cycle was frozen: %d", w.Code)
	}
	// the products' samples are asked for from now on
	if _, ok := s.Store.BillingSamples("product:Shop", s.Store.DetailStart(), s.Store.DetailStart()); ok != nil {
		t.Fatal(ok)
	}
	// unregistered
	u := &Server{Store: s.Store, Inv: s.Inv, Cust: book}
	if w := custCall(u.custAPI().on(u.custAPI().custBook), "GET", "/x", ""); w.Code != 403 || !strings.Contains(w.Body.String(), "not_registered") {
		t.Fatalf("unregistered: %d %s", w.Code, w.Body)
	}
}

// A supplier's contract bills a link: its figure comes from the
// interface's 5-minute samples, and a bill recorded from the other side
// is kept beside it.
func TestCostBookBillsALink(t *testing.T) {
	s, _ := billingServer(t)
	cost, err := billing.Open(filepath.Join(t.TempDir(), "cost"))
	if err != nil {
		t.Fatal(err)
	}
	s.Cost = cost
	a := s.costAPI()
	// a day of counters: 100 Mbit/s in, 50 out
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	if _, err := s.Store.DB.Exec(`INSERT INTO ifc SELECT TIMESTAMP '2026-01-01' + m * INTERVAL 1 MINUTE, '10.0.0.1', 3, 1000000000,
		(m * 750000000)::UBIGINT, (m * 375000000)::UBIGINT, 0, 0 FROM range(0, 1451) t(m)`); err != nil {
		t.Fatal(err)
	}
	if err := s.Store.FoldInterfaceSamples(base.Add(25 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	post := func(h http.HandlerFunc, body string) *httptest.ResponseRecorder {
		return custCall(h, "POST", "/x", body)
	}
	if w := post(a.on(a.custPutCustomer), `{"id":"ntt","name":"NTT","currency":"USD","exponent":2}`); w.Code != 200 {
		t.Fatalf("supplier: %d %s", w.Code, w.Body)
	}
	body := `{"id":"c1","customer":"ntt","name":"Transit","start":"2026-01-01","end":"2026-01-02","items":[{"id":"t","name":"Transit",
	"objects":["NTT-1"],"combine":"pool","rule":{"id":"r","measure":"percentile","percentile":"95","direction":"greater",
	"unit":"mbps","round":"up","tier_mode":"graduated","tiers":[{"price":"10"}],"exponent":2}}]}`
	if w := post(a.on(a.custPutContract), body); w.Code != 400 {
		t.Fatalf("a link that is not defined was accepted: %d", w.Code)
	}
	if w := post(s.costOn(s.costPutLink), `{"name":"NTT-1","exporter":"10.0.0.1","ifindex":3}`); w.Code != 200 {
		t.Fatalf("link: %d %s", w.Code, w.Body)
	}
	if w := post(a.on(a.custPutContract), body); w.Code != 200 {
		t.Fatalf("contract: %d %s", w.Code, w.Body)
	}
	w := custCall(a.on(a.custPreview), "GET", "/x?contract=c1&at=2026-01-01", "")
	var pv struct {
		Invoice struct {
			Total    int64
			Complete bool
		}
		Points []struct{ Complete bool }
	}
	json.Unmarshal(w.Body.Bytes(), &pv)
	// 100 Mbit/s is the higher side at the 95th percentile: 100 x 10 = 1000.00
	if w.Code != 200 || pv.Invoice.Total != 100000 || !pv.Invoice.Complete || len(pv.Points) != 1 {
		t.Fatalf("preview: %d %s", w.Code, w.Body)
	}
	if w := post(s.costOn(s.costPutRecon), `{"contract":"c1","cycle":"2026-01-01","amount":105000,"figure":"105"}`); w.Code != 200 {
		t.Fatalf("recon: %d %s", w.Code, w.Body)
	}
	// a customer with a fixed fee only: revenue 500.00 against a cost of 1000.00
	cb, err := billing.Open(filepath.Join(t.TempDir(), "billing"))
	if err != nil {
		t.Fatal(err)
	}
	s.Cust = cb
	cb.PutCustomer(contract.Customer{ID: "acme", Name: "Acme", Currency: "USD", Exponent: 2}, "admin", "")
	if err := cb.PutContract(contract.Contract{ID: "k", Customer: "acme", Name: "k", Start: "2025-12-01",
		Fees: []contract.Fee{{ID: "f", Name: "Fee", Amount: "500"}}}, "admin", "", func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	w = custCall(s.costOn(s.margin), "GET", "/x?at=2026-01-01", "")
	var mg struct {
		Revenue, Cost, Margin, Unallocated int64
		Rows                               []struct{ Customer string }
	}
	json.Unmarshal(w.Body.Bytes(), &mg)
	if w.Code != 200 || mg.Revenue != 50000 || mg.Cost != 100000 || mg.Margin != -50000 || mg.Unallocated != 100000 || len(mg.Rows) != 1 {
		t.Fatalf("margin: %d %s", w.Code, w.Body)
	}
	w = custCall(s.costOn(a.custBook), "GET", "/x", "")
	if !strings.Contains(w.Body.String(), `"amount":105000`) || !strings.Contains(w.Body.String(), `"NTT-1"`) {
		t.Fatalf("book: %s", w.Body)
	}
}

func TestParseAtForms(t *testing.T) {
	east := 8 * 3600
	west := -5 * 3600
	// A day is the customer's own date, at noon there.
	got, err := parseAt("2026-03-01", west)
	if err != nil || !got.Equal(time.Date(2026, 3, 1, 17, 0, 0, 0, time.UTC)) {
		t.Fatalf("west day: %v %v", got, err)
	}
	got, err = parseAt("2026-03-01", east)
	if err != nil || !got.Equal(time.Date(2026, 3, 1, 4, 0, 0, 0, time.UTC)) {
		t.Fatalf("east day: %v %v", got, err)
	}
	// The page sends an invoice's from as RFC 3339 when revising.
	got, err = parseAt("2026-02-01T00:00:00-05:00", 0)
	if err != nil || !got.Equal(time.Date(2026, 2, 1, 5, 0, 0, 0, time.UTC)) {
		t.Fatalf("rfc3339: %v %v", got, err)
	}
	got, err = parseAt("1772323200000", 0)
	if err != nil || got.UnixMilli() != 1772323200000 {
		t.Fatalf("ms: %v %v", got, err)
	}
	if _, err := parseAt("March", 0); err == nil {
		t.Fatal("garbage accepted")
	}
}
