package billing

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/contract"
	"github.com/githubflyideas/traffic66/internal/tariff"
)

// steady is a source with the same rate in every bucket of January 2026,
// and nothing outside it.
func steady(mbps float64, skip func(i int) bool) SampleSource {
	return SampleSource{
		Key: func(o string) string { return "product:" + o },
		Rows: func(key string, from, to time.Time) ([]Sample, error) {
			var out []Sample
			i := 0
			for t := from; t.Before(to); t = t.Add(5 * time.Minute) {
				if skip == nil || !skip(i) {
					b := uint64(mbps * 1e6 / 8 * 300)
					out = append(out, Sample{At: t.UnixMilli(), In: b, Out: b / 2})
				}
				i++
			}
			return out, nil
		},
	}
}

func newBook(t *testing.T) *Book {
	t.Helper()
	b, err := Open(filepath.Join(t.TempDir(), "billing"))
	if err != nil {
		t.Fatal(err)
	}
	if err := b.PutCustomer(contract.Customer{ID: "acme", Name: "Acme", Currency: "CNY", Exponent: 2}, "admin", ""); err != nil {
		t.Fatal(err)
	}
	rule := tariff.Rule{ID: "r", Measure: tariff.Percentile, Percentile: "95", Direction: tariff.In, Unit: "mbps",
		Round: tariff.Up, TierMode: tariff.Graduated, Tiers: []tariff.Tier{{Price: "10"}}, Exponent: 2}
	k := contract.Contract{ID: "k1", Customer: "acme", Name: "k", Start: "2025-12-01",
		Items: []contract.Item{{ID: "bw", Name: "Bandwidth", Objects: []string{"web"}, Combine: contract.Pool, Rule: rule}}}
	if err := b.PutContract(k, "admin", "", func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	return b
}

var jan = time.Date(2026, 1, 10, 0, 0, 0, 0, time.UTC)

func TestFreezeReviseVoid(t *testing.T) {
	b := newBook(t)
	r, err := b.Freeze("k1", jan, steady(100, nil), FreezeOpts{Actor: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Invoice.Total != 100000 || r.Status != "frozen" || r.Version != 1 || len(r.Points) != 1 {
		t.Fatalf("got total %d status %s version %d points %d", r.Invoice.Total, r.Status, r.Version, len(r.Points))
	}
	if _, err := b.Freeze("k1", jan, steady(100, nil), FreezeOpts{Actor: "admin"}); err == nil {
		t.Fatal("a second freeze without revising was accepted")
	}
	if _, err := b.Freeze("k1", jan, steady(200, nil), FreezeOpts{Actor: "admin", Revise: true}); err == nil {
		t.Fatal("a revision without a reason was accepted")
	}
	r2, err := b.Freeze("k1", jan, steady(200, nil), FreezeOpts{Actor: "admin", Revise: true, Reason: "corrected"})
	if err != nil || r2.Version != 2 || r2.Invoice.Total != 200000 {
		t.Fatalf("revise: %v %+v", err, r2)
	}
	recs, _ := b.Invoices("k1")
	if len(recs) != 2 || recs[0].Number == recs[1].Number {
		t.Fatalf("%d invoices", len(recs))
	}
	st := map[int]string{}
	for _, x := range recs {
		st[x.Version] = x.Status
	}
	if st[1] != "superseded" || st[2] != "frozen" {
		t.Fatalf("states %v", st)
	}
	if err := b.VoidInvoice(r2.Number, "admin", "", ""); err == nil {
		t.Fatal("void without a reason")
	}
	if err := b.VoidInvoice(r2.Number, "admin", "", "wrong customer"); err != nil {
		t.Fatal(err)
	}
	got, _ := b.Invoice(r2.Number)
	if got.Status != "void" {
		t.Fatalf("status %s", got.Status)
	}
	if bad := b.Verify(); len(bad) != 0 {
		t.Fatalf("verify: %v", bad)
	}
}

func TestIncompleteIsNotFrozenUnlessSaid(t *testing.T) {
	b := newBook(t)
	gap := func(i int) bool { return i%50 == 0 }
	if _, err := b.Freeze("k1", jan, steady(100, gap), FreezeOpts{Actor: "admin"}); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("incomplete invoice frozen: %v", err)
	}
	if _, err := b.Freeze("k1", jan, steady(100, gap), FreezeOpts{Actor: "admin", Partial: true}); err == nil {
		t.Fatal("partial freeze without a reason")
	}
	r, err := b.Freeze("k1", jan, steady(100, gap), FreezeOpts{Actor: "admin", Partial: true, Reason: "collector was down"})
	if err != nil || !r.Partial || r.Reason == "" {
		t.Fatalf("%v %+v", err, r)
	}
}

func TestOpenCycleIsNotFrozen(t *testing.T) {
	b := newBook(t)
	if _, err := b.Freeze("k1", time.Now(), steady(1, nil), FreezeOpts{Actor: "admin"}); err == nil {
		t.Fatal("a cycle that has not ended was frozen")
	}
}

func TestTamperingIsFound(t *testing.T) {
	b := newBook(t)
	r, err := b.Freeze("k1", jan, steady(100, nil), FreezeOpts{Actor: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(b.dir, "invoices", "k1", "2026-01-01", "v1.json")
	os.Chmod(path, 0o644)
	data, _ := os.ReadFile(path)
	os.WriteFile(path, []byte(strings.Replace(string(data), "100000", "1", 1)), 0o644)
	if bad := b.Verify(); len(bad) != 1 {
		t.Fatalf("verify after edit: %v (%s)", bad, r.Number)
	}
	// an audit line edited
	b2 := newBook(t)
	ap := filepath.Join(b2.dir, "audit.log")
	d, _ := os.ReadFile(ap)
	os.WriteFile(ap, []byte(strings.Replace(string(d), "Acme", "Acne", 1)), 0o644)
	if err := b2.VerifyAudit(); err == nil {
		t.Fatal("edited audit log verified")
	}
}

func TestPersistsAndRefusesOverlap(t *testing.T) {
	b := newBook(t)
	b2, err := Open(b.dir)
	if err != nil || len(b2.Customers()) != 1 || len(b2.Contracts()) != 1 {
		t.Fatalf("reopen: %v", err)
	}
	k, _ := b.Contract("k1")
	k.ID = "k2"
	if err := b.PutContract(k, "admin", "", func(string) bool { return true }); err == nil {
		t.Fatal("two contracts billing one product at once")
	}
	if err := b.VerifyAudit(); err != nil {
		t.Fatal(err)
	}
}

func TestSampleSourceGapsAreNotZero(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	m, err := steady(10, func(i int) bool { return i == 3 }).Usage([]string{"a"}, from, from.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if m.Complete || m.Usage.In[3] >= 0 || m.Usage.In[2] <= 0 {
		t.Fatalf("complete %v, buckets %v", m.Complete, m.Usage.In[:5])
	}
}

func TestCombinedCoverage(t *testing.T) {
	src := steady(10, nil)
	rows := src.Rows
	src.Rows = func(key string, a, b time.Time) ([]Sample, error) {
		r, err := rows(key, a, b)
		if key == "product:b" {
			return r[1:], err
		}
		return append(r, r[0]), err
	}
	m, err := src.Usage([]string{"a", "b"}, jan, jan.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if m.Complete || m.Usage.In[0] >= 0 || m.Usage.In[1] <= 0 {
		t.Fatal("duplicate samples masked missing object")
	}
}

func TestBrokenVoidMarker(t *testing.T) {
	b := newBook(t)
	r, err := b.Freeze("k1", jan, steady(100, nil), FreezeOpts{Actor: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(b.dir, "invoices", "k1", "2026-01-01", "v1.void.json")
	if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Invoice(r.Number); err == nil || len(b.Verify()) == 0 {
		t.Fatal("invalid void marker ignored")
	}
}

func TestFreezeRecoveryAndMissingInvoice(t *testing.T) {
	b := newBook(t)
	r, err := b.Freeze("k1", jan, steady(100, nil), FreezeOpts{Actor: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(b.dir, "invoices", "k1", "2026-01-01", "v1.json")
	if err := os.Rename(path, path+".pending"); err != nil {
		t.Fatal(err)
	}
	b, err = Open(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	got, err := b.Invoice(r.Number)
	if err != nil || got.SHA256 != r.SHA256 || len(b.Verify()) != 0 {
		t.Fatal("audited invoice not recovered")
	}
	for _, name := range []string{path, path + ".sha256"} {
		if err := os.Rename(name, name+".lost"); err != nil {
			t.Fatal(err)
		}
	}
	if len(b.Verify()) == 0 {
		t.Fatal("missing invoice went unnoticed")
	}
	if _, err := b.Freeze("k1", jan, steady(100, nil), FreezeOpts{}); err == nil {
		t.Fatal("reused missing invoice number")
	}
}

// A cycle whose last buckets the folder has not finished is not frozen
// as complete: the last bucket would be counted with part of its bytes.
func TestFreezeWaitsForTheFold(t *testing.T) {
	b := newBook(t)
	src := steady(100, nil)
	end := time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)
	src.Settled = func() time.Time { return end.Add(-time.Minute) }
	if _, err := b.Freeze("k1", jan, src, FreezeOpts{Actor: "admin"}); err == nil || !strings.Contains(err.Error(), "incomplete") {
		t.Fatalf("froze before the fold reached the cycle's end: %v", err)
	}
	src.Settled = func() time.Time { return end }
	if _, err := b.Freeze("k1", jan, src, FreezeOpts{Actor: "admin"}); err != nil {
		t.Fatal(err)
	}
}

// The book refuses to save a contract billing one product's traffic in
// two items.
func TestPutContractRefusesDoubleBilling(t *testing.T) {
	b := newBook(t)
	k := b.Contracts()[0]
	k.Items = append(k.Items, k.Items[0])
	k.Items[1].ID = "bw2"
	if err := b.PutContract(k, "admin", "", func(string) bool { return true }); err == nil || !strings.Contains(err.Error(), "same traffic") {
		t.Fatalf("saved: %v", err)
	}
}

// A second sample of one key in one bucket is not added: the bucket is
// no measurement, never billed twice. One object named twice is read once.
func TestUsageDuplicateSamples(t *testing.T) {
	from := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	to := from.Add(15 * time.Minute)
	src := SampleSource{
		Key: func(o string) string { return "k" },
		Rows: func(key string, f, tt time.Time) ([]Sample, error) {
			return []Sample{
				{At: from.UnixMilli(), In: 300},
				{At: from.Add(5 * time.Minute).UnixMilli(), In: 300},
				{At: from.Add(5 * time.Minute).UnixMilli(), In: 300}, // again
				{At: from.Add(10 * time.Minute).UnixMilli(), In: 300},
			}, nil
		},
	}
	m, err := src.Usage([]string{"a", "b"}, from, to) // two names, one key
	if err != nil {
		t.Fatal(err)
	}
	if m.Complete || m.Usage.InBytes != 600 || m.Usage.In[1] >= 0 {
		t.Fatalf("complete=%v in=%d buckets=%v", m.Complete, m.Usage.InBytes, m.Usage.In)
	}
}

// Any freeze of a cycle with an interrupted freeze waiting on disk is
// refused as pending, not as already frozen or already audited.
func TestFreezeRefusedWhilePending(t *testing.T) {
	b := newBook(t)
	if _, err := b.Freeze("k1", jan, steady(100, nil), FreezeOpts{Actor: "admin"}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(b.dir, "invoices", "k1", "2026-01-01")
	if err := os.WriteFile(filepath.Join(dir, "v2.json.pending"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, o := range []FreezeOpts{{Actor: "admin"}, {Actor: "admin", Revise: true, Reason: "fix"}} {
		if _, err := b.Freeze("k1", jan, steady(100, nil), o); !errors.Is(err, ErrPendingInvoice) {
			t.Errorf("revise=%v: %v, want ErrPendingInvoice", o.Revise, err)
		}
	}
}
