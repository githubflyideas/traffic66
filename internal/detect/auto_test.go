package detect

import (
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/pipeline"
	"github.com/githubflyideas/traffic66/internal/store"
)

// 10 Mbit/s all along, with a dip to 2 Mbit/s from 100 to 80 minutes ago.
func dipRate(ago time.Duration) float64 {
	if ago <= 100*time.Minute && ago > 80*time.Minute {
		return 2
	}
	return 10
}

func TestAutoRule(t *testing.T) {
	if testing.Short() {
		t.Skip("stores a week-old hour")
	}
	rule := AutoRule{MinBase: 5e6, Surge: 1, Drop: 0.5, For: 10 * time.Minute}

	// a VIP whose usual traffic is above MinBase: its fall is found, and
	// marked as the alert rule's
	d, now := volumeFixtureB(t, "", dipRate, nil, 1)
	var seen []store.Finding
	d.Listen(func(f store.Finding) { seen = append(seen, f) })
	d.SetAuto(&rule)
	if _, err := d.Run(now.Add(-85 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	picked, at := d.AutoPicked()
	if len(picked) != 1 || picked[0].Addr != "203.0.113.50" || picked[0].Product != "Shop" || at.IsZero() {
		t.Fatalf("picked %+v at %v", picked, at)
	}
	got := volumeFindings(t, d, now)
	f := got["volume/drop"]
	if f.ID == 0 || f.Src != "203.0.113.50" || f.Ev["auto"] != true || f.Ev["vip_of"] != "Shop" {
		t.Fatalf("the fall is not reported as the alert rule's: %v", got)
	}
	if got["volume/surge"].ID != 0 {
		t.Errorf("a fall reported a rise: %v", got)
	}
	if len(seen) != 1 || seen[0].Port != "drop" {
		t.Errorf("listener heard %+v", seen)
	}

	// the same rule again keeps the pick; turning it off watches nothing
	d.SetAuto(&rule)
	if p, at2 := d.AutoPicked(); len(p) != 1 || !at2.Equal(at) {
		t.Errorf("setting the same rule again dropped the pick")
	}
	d.SetAuto(nil)
	if ws := d.autoWatches(now, nil); len(ws) != 0 {
		t.Errorf("rule off, still watching %v", ws)
	}

	// an address an inventory line watches on its own is left to it
	d.SetAuto(&rule)
	hand := []enrich.Watch{{Target: "203.0.113.50"}}
	if ws := d.autoWatches(now, hand); len(ws) != 0 {
		t.Errorf("watched twice: %v", ws)
	}

	// a VIP whose usual traffic is under MinBase is not even picked
	d2, now2 := volumeFixtureB(t, "", dipRate, nil, 1)
	d2.SetAuto(&AutoRule{MinBase: 50e6, Surge: 1, Drop: 0.5, For: 10 * time.Minute})
	if _, err := d2.Run(now2.Add(-85 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if p, _ := d2.AutoPicked(); len(p) != 0 {
		t.Errorf("a quiet VIP was picked: %v", p)
	}
	if got := volumeFindings(t, d2, now2); len(got) != 0 {
		t.Errorf("a quiet VIP made findings: %v", got)
	}

	// a usual rate under MinBase at that time is not judged, even for an
	// address that was picked
	w := enrich.Watch{Target: "203.0.113.50", Addrs: []netip.Addr{netip.MustParseAddr("203.0.113.50")}, Dir: "total",
		Drop: 0.5, For: 10 * time.Minute, MinBase: 50e6, Auto: true}
	vs, err := d.Judge(w, now.Add(-85*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Reason != ReasonLowBase {
		t.Errorf("judged under MinBase: %+v", vs)
	}
}

// A device that stops sending takes its share of the traffic with it:
// the fall that follows is not judged while the week compared with still
// had the device.
func TestSilentDeviceIsNotADrop(t *testing.T) {
	if testing.Short() {
		t.Skip("stores a week-old hour")
	}
	st, err := store.Open(store.Options{Dir: t.TempDir(), RawDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	inv := enrich.NewInventory()
	if err := inv.Parse("product Shop vip=203.0.113.50\nwatch 203.0.113.50 drop=40% for=10m\n"); err != nil {
		t.Fatal(err)
	}
	asn, err := enrich.LoadTable(strings.NewReader("198.51.100.0\t198.51.100.255\t64500\tUS\tExample\n"))
	if err != nil {
		t.Fatal(err)
	}
	p := pipeline.New(pipeline.Config{}, st, inv, asn, enrich.NewThreats())
	now := time.Now().UTC().Truncate(time.Minute)
	vip, peer := netip.MustParseAddr("203.0.113.50"), netip.MustParseAddr("198.51.100.9")
	expA, expB := netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("192.0.2.2")
	week := 7 * 24 * time.Hour
	stopB := now.Add(-30 * time.Minute) // B sends nothing from here on
	feed := func(from, to time.Time) {
		var recs []flow.Record
		for m := from; m.Before(to); m = m.Add(time.Minute) {
			for i, exp := range []netip.Addr{expA, expB} {
				if exp == expB && !m.Before(stopB) {
					continue
				}
				b := uint64(5e6 / 8 * 60) // 5 Mbit/s through each device
				recs = append(recs, flow.Record{Start: m, End: m.Add(59 * time.Second), Src: peer, Dst: vip,
					SrcPort: uint16(30000 + i*10000 + int(m.Unix()/60)%5000), DstPort: 443, Proto: 6, Bytes: b, Packets: b/1000 + 1,
					Mult: 1, SamplingKnown: true, Exporter: exp, Source: flow.SrcNetFlow9})
			}
		}
		p.Ingest(recs)
		p.FlushRows()
	}
	feed(now.Add(-week-150*time.Minute), now.Add(-week+10*time.Minute))
	feed(now.Add(-150*time.Minute), now.Add(-time.Minute))
	p.FlushRollups()
	d := New(st, inv, Config{})
	w := inv.Watches()[0]

	silent, err := st.SilentExporters(now.Add(-20*time.Minute), now.Add(-10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(silent, []string{"192.0.2.2"}) {
		t.Fatalf("silent devices %v, want 192.0.2.2", silent)
	}
	vs, err := d.Judge(w, now.Add(-10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Status != "unknown" || vs[0].Reason != ReasonSilent {
		t.Errorf("the fall of a silent device was judged: %+v", vs)
	}
	// while both devices sent, the rule is judged as ever
	vs, err = d.Judge(w, now.Add(-60*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Status != "ok" {
		t.Errorf("both devices sending: %+v", vs)
	}
}
