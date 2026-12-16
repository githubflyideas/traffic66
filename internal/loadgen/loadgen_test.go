package loadgen

import (
	"math"
	"net/netip"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/flow"
)

func minuteOf(g *Gen, m time.Time) []flow.Record {
	var all []flow.Record
	g.Minute(m, 5000, func(r []flow.Record) { all = append(all, r...) })
	return all
}

// The bits a minute stands for are the configured rate at that hour.
func TestRateFollowsConfigAndDay(t *testing.T) {
	g := New(Config{Seed: 1, PeakGbps: 300, Thin: 10})
	for _, h := range []int{13, 4} { // 21:00 and 12:00 at +8
		m := time.Date(2026, 1, 5, h, 0, 0, 0, time.UTC)
		_, bits := g.Minute(m, 1<<20, func([]flow.Record) {})
		got := bits / 60 / 1e9
		want := 300 * g.Diurnal(m)
		if math.Abs(got-want)/want > 0.02 {
			t.Fatalf("%02d:00 UTC: %.1f Gbps, want %.1f", h, got, want)
		}
	}
	if d := g.Diurnal(time.Date(2026, 1, 5, 13, 0, 0, 0, time.UTC)); d != 1 {
		t.Fatalf("peak %v", d)
	}
}

// A few networks and customers carry most of it, as on a real router.
func TestHeavyTailed(t *testing.T) {
	g := New(Config{Seed: 2, Thin: 20})
	recs := minuteOf(g, time.Date(2026, 1, 5, 13, 0, 0, 0, time.UTC))
	inv := enrich.NewInventory()
	inv.Parse(g.Inventory())
	asn, err := enrich.LoadTable(strings.NewReader(g.ASNTable()))
	if err != nil {
		t.Fatal(err)
	}
	byAS := map[uint32]float64{}
	byVIP := map[netip.Addr]float64{}
	var tot float64
	for _, r := range recs {
		vip, ext := r.Src, r.Dst
		if r.InIf != CustomerIf {
			vip, ext = r.Dst, r.Src
		}
		if !inv.Internal(vip) || inv.Internal(ext) {
			t.Fatalf("sides: %v %v", vip, ext)
		}
		a, _, _ := asn.Lookup(ext)
		if a == 0 {
			t.Fatalf("no AS for %v", ext)
		}
		w := float64(r.Bytes) * r.Mult
		byAS[a] += w
		byVIP[vip] += w
		tot += w
	}
	top := func(m map[uint32]float64, n int) float64 {
		v := make([]float64, 0, len(m))
		for _, x := range m {
			v = append(v, x)
		}
		sort.Sort(sort.Reverse(sort.Float64Slice(v)))
		s := 0.0
		for i := 0; i < n && i < len(v); i++ {
			s += v[i]
		}
		return s / tot
	}
	if s := top(byAS, 20); s < 0.4 || s > 0.9 {
		t.Fatalf("top 20 ASes carry %.0f%%", s*100)
	}
	t.Logf("records %d, ASes seen %d (top 20: %.0f%%), VIPs seen %d", len(recs), len(byAS), top(byAS, 20)*100, len(byVIP))
}

// Events are where they were put, with the size they were given.
func TestEvents(t *testing.T) {
	g := New(Config{Seed: 3, Thin: 50})
	m := time.Date(2026, 1, 5, 13, 0, 0, 0, time.UTC)
	victim := g.VIP(7, 3)
	g.DDoS = []DDoS{{From: m, To: m.Add(time.Minute), Victim: victim, Gbps: 40, SrcPort: 123, PktSize: 468, Reflectors: 20000}}
	bad := g.External(4000, 77)
	g.Contacts = []Contact{{From: m, To: m.Add(time.Minute), Bad: bad, VIPs: []netip.Addr{g.VIP(1, 1), g.VIP(2, 2)}, Port: 4444}}
	g.Shifts = []Shift{{At: m.Add(time.Minute), From: 1, To: 2}}
	var flood float64
	contacts := 0
	for _, r := range minuteOf(g, m) {
		if r.Dst == victim && r.SrcPort == 123 {
			flood += float64(r.Bytes) * r.Mult * 8
		}
		if r.Dst == bad {
			contacts++
		}
	}
	if math.Abs(flood/60/1e9-40) > 1 {
		t.Fatalf("flood %.1f Gbps", flood/60/1e9)
	}
	if contacts != 2 {
		t.Fatalf("contacts %d", contacts)
	}
	// after the shift nothing even-numbered goes through uplink 1
	for _, r := range minuteOf(g, m.Add(time.Minute)) {
		if r.OutIf == 1 {
			if k := g.asOf(r.Dst); k >= 0 && g.ases[k].asn%2 == 0 {
				t.Fatalf("AS %d still on uplink 1", g.ases[k].asn)
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	m := time.Date(2026, 1, 5, 3, 0, 0, 0, time.UTC)
	a := minuteOf(New(Config{Seed: 9, Thin: 100}), m)
	b := minuteOf(New(Config{Seed: 9, Thin: 100}), m)
	if len(a) != len(b) || len(a) == 0 {
		t.Fatalf("%d vs %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("record %d differs", i)
		}
	}
}
