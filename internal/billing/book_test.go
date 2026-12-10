package billing

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The links a cost book prices: kept across a restart, sorted, validated,
// and not removable while a contract still bills one.
func TestLinksPersistAndGuard(t *testing.T) {
	b := newBook(t) // contract k1 bills an object called "web"
	for _, bad := range []Link{
		{Name: "", Exporter: "10.0.0.1", IfIndex: 1},
		{Name: "bad/name", Exporter: "10.0.0.1", IfIndex: 1},
		{Name: "x", Exporter: " ", IfIndex: 1},
		{Name: "x", Exporter: "10.0.0.1", IfIndex: 0},
		{Name: "x", Exporter: "10.0.0.1", IfIndex: 1, Note: strings.Repeat("n", 501)},
	} {
		if err := b.PutLink(bad, "admin", ""); err == nil {
			t.Errorf("accepted invalid link %+v", bad)
		}
	}
	if err := b.PutLink(Link{Name: " web ", Exporter: "10.0.0.1", IfIndex: 7}, "admin", "127.0.0.1"); err != nil {
		t.Fatal(err)
	}
	if err := b.PutLink(Link{Name: "transit-b", Exporter: "10.0.0.2", IfIndex: 3}, "admin", ""); err != nil {
		t.Fatal(err)
	}
	// replacing keeps one entry under the name
	if err := b.PutLink(Link{Name: "transit-b", Exporter: "10.0.0.2", IfIndex: 4, Note: "moved"}, "admin", ""); err != nil {
		t.Fatal(err)
	}
	ls := b.Links()
	if len(ls) != 2 || ls[0].Name != "transit-b" || ls[1].Name != "web" || ls[0].IfIndex != 4 {
		t.Fatalf("links %+v", ls)
	}
	if l, ok := b.Link("web"); !ok || l.IfIndex != 7 {
		t.Fatalf("Link(web) = %+v %v (name must be trimmed)", l, ok)
	}
	if _, ok := b.Link("nope"); ok {
		t.Fatal("found a link that does not exist")
	}
	if err := b.DeleteLink("web", "admin", ""); err == nil || !strings.Contains(err.Error(), "k1") {
		t.Fatalf("deleting a billed link: %v", err)
	}
	if err := b.DeleteLink("nope", "admin", ""); err == nil {
		t.Fatal("deleting a missing link succeeded")
	}
	if err := b.DeleteLink("transit-b", "admin", ""); err != nil {
		t.Fatal(err)
	}
	b2, err := Open(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	if ls := b2.Links(); len(ls) != 1 || ls[0].Name != "web" {
		t.Fatalf("after reopen: %+v", ls)
	}
	// every change is in the audit chain, and the chain verifies
	ents, err := b2.Audit("transit-b", 0)
	if err != nil || len(ents) != 3 || ents[0].Action != "delete" {
		t.Fatalf("audit of transit-b: %v %+v", err, ents)
	}
	if err := b2.VerifyAudit(); err != nil {
		t.Fatal(err)
	}
}

// A link that cannot be written is not kept in memory either.
func TestLinkWriteFailureRollsBack(t *testing.T) {
	b := newBook(t)
	if os.Geteuid() == 0 || runtime.GOOS == "windows" {
		t.Skip("root and Windows ignore directory permissions")
	}
	if err := os.Chmod(b.dir, 0o500); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(b.dir, 0o755)
	if err := b.PutLink(Link{Name: "l", Exporter: "e", IfIndex: 1}, "admin", ""); err == nil {
		t.Fatal("write into a read-only directory succeeded")
	}
	if len(b.Links()) != 0 {
		t.Fatal("a link that was not saved is still listed")
	}
}

// The other side's bill: one record per contract and cycle, the newest
// cycle first, validated, and kept across a restart.
func TestReconRecords(t *testing.T) {
	b := newBook(t)
	if err := b.PutRecon(Recon{Contract: "k1", Cycle: "2026/01/01"}, "admin", ""); err == nil {
		t.Fatal("accepted a cycle that is not a date")
	}
	if err := b.PutRecon(Recon{Contract: "k1", Cycle: "2026-01-01", Note: strings.Repeat("x", 501)}, "admin", ""); err == nil {
		t.Fatal("accepted an over-long note")
	}
	if err := b.PutRecon(Recon{Contract: "zz", Cycle: "2026-01-01"}, "admin", ""); err == nil {
		t.Fatal("accepted a record for a contract that does not exist")
	}
	for _, r := range []Recon{
		{Contract: "k1", Cycle: "2026-01-01", Amount: 100},
		{Contract: "k1", Cycle: "2026-02-01", Amount: 200},
		{Contract: "k1", Cycle: "2026-01-01", Amount: 150, Note: "corrected"},
	} {
		if err := b.PutRecon(r, "alice", ""); err != nil {
			t.Fatal(err)
		}
	}
	got := b.Recons("K1") // contract ids compare without case
	if len(got) != 2 || got[0].Cycle != "2026-02-01" || got[1].Amount != 150 || got[1].By != "alice" || got[1].At.IsZero() {
		t.Fatalf("recons %+v", got)
	}
	if len(b.Recons("other")) != 0 {
		t.Fatal("records listed under another contract")
	}
	b2, err := Open(b.dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := b2.Recons(""); len(got) != 2 {
		t.Fatalf("after reopen: %+v", got)
	}
	// the replaced record is still in the audit log
	ents, _ := b2.Audit("k1/2026-01-01", 0)
	if len(ents) != 2 {
		t.Fatalf("audit entries for the cycle: %d", len(ents))
	}
	if lim, _ := b2.Audit("", 1); len(lim) != 1 {
		t.Fatalf("limit 1 returned %d", len(lim))
	}
}

// A changed line in the audit log breaks the chain, and VerifyAudit says so.
func TestAuditTamperDetected(t *testing.T) {
	b := newBook(t)
	if err := b.VerifyAudit(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(b.dir, "audit.log")
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	bad := strings.Replace(string(data), `"actor":"admin"`, `"actor":"mallory"`, 1)
	if bad == string(data) {
		t.Fatal("test could not alter the log")
	}
	if err := os.WriteFile(p, []byte(bad), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := b.VerifyAudit(); err == nil {
		t.Fatal("altered audit log verified")
	}
}

// Lookups and the billed objects; a disabled contract bills nothing.
func TestLookupsAndObjects(t *testing.T) {
	b := newBook(t)
	if c, ok := b.Customer("acme"); !ok || c.Name != "Acme" {
		t.Fatalf("customer %+v %v", c, ok)
	}
	if _, ok := b.Customer("nobody"); ok {
		t.Fatal("found a missing customer")
	}
	if objs := b.Objects(); len(objs) != 1 || objs[0] != "web" {
		t.Fatalf("objects %v", objs)
	}
	k, ok := b.Contract("k1")
	if !ok {
		t.Fatal("contract k1 missing")
	}
	k.Disabled = true
	if err := b.PutContract(k, "admin", "", func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	if objs := b.Objects(); len(objs) != 0 {
		t.Fatalf("a disabled contract still bills %v", objs)
	}
}

// Preview works out the same invoice a freeze would keep, and keeps nothing.
func TestPreviewMatchesFreeze(t *testing.T) {
	b := newBook(t)
	if _, _, err := b.Preview("nope", jan, steady(100, nil)); err == nil {
		t.Fatal("preview of a missing contract succeeded")
	}
	inv, pts, err := b.Preview("k1", jan, steady(100, nil))
	if err != nil {
		t.Fatal(err)
	}
	if inv.Total != 100000 || len(pts) != 1 {
		t.Fatalf("preview total %d points %d", inv.Total, len(pts))
	}
	if recs, _ := b.Invoices("k1"); len(recs) != 0 {
		t.Fatal("preview kept an invoice")
	}
	r, err := b.Freeze("k1", jan, steady(100, nil), FreezeOpts{Actor: "admin"})
	if err != nil || r.Invoice.Total != inv.Total {
		t.Fatalf("freeze %v total %d, preview %d", err, r.Invoice.Total, inv.Total)
	}
}
