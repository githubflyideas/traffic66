package store

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"
)

// HostWire must give, for every address, exactly what Totals gives with an
// "ip" filter for it — also for the awkward records: both ends the same
// address, both ends in the list, IPv6, a duplicate record seen by two
// devices, another filter on top, an address written two ways, an address
// that is not there, and one that is not an address.
func TestHostWireIsTotalsWithAnIPFilter(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir(), Threads: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	base := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	rng := rand.New(rand.NewPCG(3, 4))
	addrs := []string{"10.0.0.1", "10.0.0.2", "10.0.0.3", "192.0.2.7", "198.51.100.9", "2001:db8::1", "2001:db8::2", "10.0.0.10"}
	apps := []string{"HTTPS", "SMB", "DNS"}
	var rows []Row
	for i := 0; i < 6000; i++ {
		c, v := addrs[rng.IntN(len(addrs))], addrs[rng.IntN(len(addrs))]
		if i%11 == 0 {
			v = c // both ends the same address
		}
		rows = append(rows, Row{TS: base.Add(time.Duration(rng.IntN(120)) * time.Minute), Src: c, Dst: v, Client: c, Server: v,
			App: apps[rng.IntN(len(apps))], Exporter: fmt.Sprintf("10.9.9.%d", 1+rng.IntN(2)), InIf: uint32(1 + rng.IntN(3)), OutIf: uint32(1 + rng.IntN(3)),
			Wire: uint64(100 + rng.IntN(5000)), Bytes: 1, Pkts: 1, Flows: 1, Dup: i%7 == 0})
	}
	if err := s.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	ask := append(append([]string{}, addrs...), "10.0.0.99", "::ffff:10.0.0.1", " 10.0.0.2 ", "10.0.0.1", "10.0.0.0/24", "10.0.0.5/32", "__other__", "")
	for _, c := range []struct {
		name string
		q    Query
	}{
		{"all", Query{From: base, To: base.Add(3 * time.Hour)}},
		{"a part of the range", Query{From: base.Add(20 * time.Minute), To: base.Add(70 * time.Minute)}},
		{"with duplicates", Query{From: base, To: base.Add(3 * time.Hour), IncludeDup: true}},
		{"app filter", Query{From: base, To: base.Add(3 * time.Hour), Filters: []Filter{{Field: "app", Value: "HTTPS"}}}},
		{"one device", Query{From: base, To: base.Add(3 * time.Hour), Filters: []Filter{{Field: "exporter", Value: "10.9.9.1"}}}},
		{"an interface", Query{From: base, To: base.Add(3 * time.Hour), Filters: []Filter{{Field: "iface", Value: "10.9.9.1/2"}}}},
		{"nothing in range", Query{From: base.Add(-5 * time.Hour), To: base.Add(-4 * time.Hour)}},
	} {
		got, err := s.HostWire(c.q, ask)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		nonzero := 0
		for _, ip := range ask {
			qq := c.q
			qq.Filters = append(append([]Filter{}, c.q.Filters...), Filter{Field: "ip", Value: ip})
			tot, err := s.Totals(qq)
			if err != nil {
				// the filter itself refuses it (e.g. an empty value): HostWire need not answer
				continue
			}
			if got[ip] != tot.Wire {
				t.Errorf("%s: %q: HostWire %d, Totals with the filter %d", c.name, ip, got[ip], tot.Wire)
			}
			if tot.Wire > 0 {
				nonzero++
			}
		}
		if c.name == "all" && nonzero < 8 {
			t.Fatalf("only %d addresses have traffic: the test is not testing anything", nonzero)
		}
	}
	if m, err := s.HostWire(Query{From: base, To: base.Add(time.Hour)}, nil); err != nil || len(m) != 0 {
		t.Fatalf("no addresses: %v %v", m, err)
	}
}
