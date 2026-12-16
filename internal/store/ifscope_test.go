package store

import (
	"testing"
	"time"
)

// The interface scope is the subtraction gesture at the query layer: a
// row counts when it crossed any listed interface, in either direction
// (the traversal sense the SNMP counters use), and a negated scope
// counts everything except the listed interfaces. Rows with no
// interface at all form their own bucket, exporter/0, which can be
// subtracted like any other.
func TestIfaceScopeTotals(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir(), Threads: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := time.Now().UTC().Truncate(time.Minute)
	mk := func(exp string, in, out uint32, wire uint64) Row {
		return Row{TS: base, Src: "192.0.2.1", Dst: "198.51.100.1", Client: "192.0.2.1", Server: "198.51.100.1",
			App: "HTTPS", Exporter: exp, InIf: in, OutIf: out, Bytes: wire, Wire: wire, Pkts: 1, Flows: 1}
	}
	rows := []Row{
		mk("10.0.0.1", 1, 2, 1000),
		mk("10.0.0.1", 2, 3, 2000),
		mk("10.0.0.1", 3, 1, 4000),
		mk("10.0.0.2", 1, 1, 8000),
		mk("10.0.0.1", 0, 0, 16000),
	}
	if err := s.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	q := Query{From: base.Add(-time.Hour), To: base.Add(time.Hour)}
	wire := func(filters ...Filter) uint64 {
		qq := q
		qq.Filters = filters
		tot, err := s.Totals(qq)
		if err != nil {
			t.Fatal(err)
		}
		return tot.Wire
	}
	if got := wire(); got != 31000 {
		t.Fatalf("unscoped wire = %d, want 31000", got)
	}
	if got := wire(Filter{Field: "ifscope", Value: "10.0.0.1/1"}); got != 5000 {
		t.Fatalf("scope one interface wire = %d, want 5000", got)
	}
	if got := wire(Filter{Field: "ifscope", Value: "10.0.0.1/1,10.0.0.1/2"}); got != 7000 {
		t.Fatalf("scope two interfaces wire = %d, want 7000", got)
	}
	if got := wire(Filter{Field: "ifscope", Value: "10.0.0.1/1", Neg: true}); got != 26000 {
		t.Fatalf("subtract one interface wire = %d, want 26000", got)
	}
	if got := wire(Filter{Field: "ifscope", Value: "10.0.0.1/0", Neg: true}); got != 15000 {
		t.Fatalf("subtract unknown bucket wire = %d, want 15000", got)
	}
	if _, err := s.Totals(Query{From: q.From, To: q.To, Filters: []Filter{{Field: "ifscope", Value: "bogus"}}}); err == nil {
		t.Fatal("bad scope value accepted")
	}
}

// Interface load is the traversal split: what came in through the set
// and what went out through it, the sums the SNMP counters keep.
func TestIfaceLoad(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir(), Threads: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := time.Now().UTC().Truncate(time.Minute)
	mk := func(in, out uint32, wire uint64) Row {
		return Row{TS: base, Src: "192.0.2.1", Dst: "198.51.100.1", Client: "192.0.2.1", Server: "198.51.100.1",
			App: "HTTPS", Exporter: "10.0.0.1", InIf: in, OutIf: out, Bytes: wire, Wire: wire, Pkts: 1, Flows: 1}
	}
	if err := s.AppendRows([]Row{mk(1, 2, 1000), mk(2, 3, 2000), mk(3, 1, 4000)}); err != nil {
		t.Fatal(err)
	}
	q := Query{From: base.Add(-time.Hour), To: base.Add(time.Hour),
		Filters: []Filter{{Field: "ifscope", Value: "10.0.0.1/1,10.0.0.1/2"}}}
	se, err := s.IfaceLoad(q)
	if err != nil {
		t.Fatal(err)
	}
	if se.Totals[0] != 3000 || se.Totals[1] != 5000 {
		t.Fatalf("load totals in/out = %v/%v, want 3000/5000", se.Totals[0], se.Totals[1])
	}
	if _, err := s.IfaceLoad(Query{From: q.From, To: q.To}); err == nil {
		t.Fatal("load without a scope accepted")
	}
}

// The separate view is the merged view taken apart: for each direction the
// lines of the interfaces add up to IfaceLoad's line, bucket by bucket,
// whatever the traffic looks like — a flow that came in and went out
// through the same interface, the same interface number on another
// device, an interface named twice, an interface with no traffic.
func TestIfaceSplitAddsUpToTheLoad(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir(), Threads: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := time.Now().UTC().Truncate(time.Hour).Add(-time.Hour)
	mk := func(min int, exp string, in, out uint32, wire uint64) Row {
		return Row{TS: base.Add(time.Duration(min) * time.Minute), Src: "192.0.2.1", Dst: "198.51.100.1", Client: "192.0.2.1", Server: "198.51.100.1",
			App: "HTTPS", Exporter: exp, InIf: in, OutIf: out, Bytes: wire, Wire: wire, Pkts: 1, Flows: 1}
	}
	var rows []Row
	w := uint64(1000)
	for min := 0; min < 10; min++ {
		for _, p := range [][2]uint32{{1, 2}, {2, 3}, {3, 1}, {1, 1}, {4, 1}, {0, 2}, {5, 6}} {
			rows = append(rows, mk(min, "10.0.0.1", p[0], p[1], w))
			w += 137
		}
		rows = append(rows, mk(min, "10.0.0.2", 1, 2, w), mk(min, "10.0.0.2", 2, 1, w+1))
		w += 11
	}
	if err := s.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	// 10.0.0.1/9 carries nothing; 10.0.0.1/2 is named twice
	scope := "10.0.0.1/1,10.0.0.1/2,10.0.0.1/2,10.0.0.1/3,10.0.0.1/9,10.0.0.2/1"
	q := Query{From: base, To: base.Add(15 * time.Minute), Filters: []Filter{{Field: "ifscope", Value: scope}}}
	load, err := s.IfaceLoad(q)
	if err != nil {
		t.Fatal(err)
	}
	for d, dir := range []string{"in", "out"} {
		sp, err := s.IfaceSplit(q, dir)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"10.0.0.1/1", "10.0.0.1/2", "10.0.0.1/3", "10.0.0.1/9", "10.0.0.2/1"}
		if len(sp.Names) != len(want) {
			t.Fatalf("%s: names %v, want %v", dir, sp.Names, want)
		}
		for i := range want {
			if sp.Names[i] != want[i] {
				t.Fatalf("%s: names %v, want %v", dir, sp.Names, want)
			}
		}
		if len(sp.Times) != len(load.Times) {
			t.Fatalf("%s: %d buckets, load has %d", dir, len(sp.Times), len(load.Times))
		}
		var sumTot float64
		active := 0
		for b := range load.Times {
			var sum float64
			for i := range sp.Values {
				sum += sp.Values[i][b]
			}
			if diff := sum - load.Values[d][b]; diff > 1e-6 || diff < -1e-6 {
				t.Fatalf("%s bucket %d: lines add up to %v, merged line is %v", dir, b, sum, load.Values[d][b])
			}
			if sum > 0 {
				active++
			}
		}
		for _, x := range sp.Totals {
			sumTot += x
		}
		if sumTot != load.Totals[d] {
			t.Fatalf("%s: totals %v != merged %v", dir, sumTot, load.Totals[d])
		}
		if active < 5 {
			t.Fatalf("%s: only %d buckets with traffic: the test is not testing anything", dir, active)
		}
		// the interface with no traffic is there, at zero
		for b := range sp.Times {
			if sp.Values[3][b] != 0 {
				t.Fatalf("%s: 10.0.0.1/9 has traffic", dir)
			}
		}
		if sp.Totals[4] == 0 {
			t.Fatalf("%s: 10.0.0.2/1 lost: its traffic was mixed up with 10.0.0.1/1", dir)
		}
	}
	// the two directions are not the same line (a flow in 1 out 2 counts
	// as in for 1 and as out for 2)
	in, _ := s.IfaceSplit(q, "in")
	out, _ := s.IfaceSplit(q, "out")
	if in.Totals[0] == out.Totals[0] {
		t.Fatal("in and out of interface 1 are the same")
	}
	if _, err := s.IfaceSplit(q, "sideways"); err == nil {
		t.Fatal("bad direction accepted")
	}
	if _, err := s.IfaceSplit(Query{From: q.From, To: q.To}, "in"); err == nil {
		t.Fatal("split without a scope accepted")
	}
}
