package store

import (
	"net/netip"
	"testing"
	"time"
)

// The 5-minute samples of a priced object: backfilled from the
// records when the object is first priced, folded from then on, zero
// buckets where nothing flowed, inside traffic on both sides.
func TestBillingSamples(t *testing.T) {
	s := openFoldStore(t)
	defer s.Close()
	base := time.Now().UTC().Add(-2 * time.Hour).Truncate(5 * time.Minute)
	mk := func(at time.Time, src, dst string, wire uint64) Row {
		return Row{TS: at, Src: src, Dst: dst, Client: src, Server: dst,
			Bytes: wire, Wire: wire, Pkts: 1, Flows: 1, Exporter: "10.0.0.1", Dir: DirTransit}
	}
	a, b, user := "203.0.113.10", "203.0.113.11", "198.51.100.7"
	if err := s.AppendRows([]Row{
		mk(base, user, a, 1000), mk(base, a, user, 9000), mk(base, a, b, 5000),
		mk(base.Add(10*time.Minute), b, user, 2000),
	}); err != nil {
		t.Fatal(err)
	}
	objs := map[string][]netip.Addr{"product:Shop": {netip.MustParseAddr(a), netip.MustParseAddr(b)}}
	s.SetBillingObjects(objs)
	rows, err := s.BillingSamples("product:Shop", base, base.Add(15*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("buckets = %d, want 3 (traffic, zero, traffic): %+v", len(rows), rows)
	}
	if rows[0].In != 6000 || rows[0].Out != 14000 || rows[0].Inside != 5000 {
		t.Errorf("first bucket = %+v, want in 6000 out 14000 inside 5000", rows[0])
	}
	if rows[1].In != 0 || rows[1].Out != 0 {
		t.Errorf("zero bucket = %+v", rows[1])
	}
	if rows[2].Out != 2000 {
		t.Errorf("third bucket = %+v", rows[2])
	}
	// an unpriced object materialises nothing
	if rows, _ := s.BillingSamples("product:Other", base, base.Add(time.Hour)); len(rows) != 0 {
		t.Errorf("unpriced samples = %v", rows)
	}
	// the guard's last resort takes the oldest month
	n, err := s.DropOldestSampleMonth()
	if err != nil || n == 0 {
		t.Fatalf("drop oldest month: %d, %v", n, err)
	}
	if rows, _ := s.BillingSamples("product:Shop", base, base.Add(15*time.Minute)); len(rows) != 0 {
		t.Errorf("after guard drop: %v", rows)
	}
}

// Recovery rebuilds billing samples only up to the committed fold
// watermark: rows at or after it belong to the next fold.
func TestRecoveryBillingCutoff(t *testing.T) {
	s := openFoldStore(t)
	defer s.Close()
	base := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	addr := netip.MustParseAddr("192.0.2.7")
	s.billMu.Lock()
	s.billObjs = map[string][]netip.Addr{"A": {addr}, "B": {addr}}
	s.billMu.Unlock()
	now := base.Add(15 * time.Minute)
	s.wmu.Lock()
	s.foldWM.Store(base.Add(10 * time.Minute).UnixNano())
	err := s.rebuildUntil(base, now.Add(48*time.Hour), now)
	s.wmu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"A", "B"} {
		rows, err := s.BillingSamples(key, base, now.Add(48*time.Hour))
		if err != nil || len(rows) != 2 || rows[0].At != base.UnixMilli() || rows[1].At != base.Add(5*time.Minute).UnixMilli() {
			t.Fatalf("%s: unexpected recovered samples %v, err=%v", key, rows, err)
		}
	}
}
