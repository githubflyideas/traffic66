package detect

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/pipeline"
	"github.com/githubflyideas/traffic66/internal/store"
)

// volumeFixture stores one VIP's traffic minute by minute: mbps(t) says how
// fast it ran at each minute, a week ago and now.
func volumeFixture(t *testing.T, watch string, mbps func(ago time.Duration) float64) (*Detector, time.Time) {
	t.Helper()
	st, err := store.Open(store.Options{Dir: t.TempDir(), RawDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	inv := enrich.NewInventory()
	if err := inv.Parse("product Shop vip=203.0.113.50\n" + watch); err != nil {
		t.Fatal(err)
	}
	asn, err := enrich.LoadTable(strings.NewReader("198.51.100.0\t198.51.100.255\t64500\tUS\tExample\n"))
	if err != nil {
		t.Fatal(err)
	}
	p := pipeline.New(pipeline.Config{}, st, inv, asn, enrich.NewThreats())
	now := time.Now().UTC().Truncate(time.Minute)
	vip, peer := netip.MustParseAddr("203.0.113.50"), netip.MustParseAddr("198.51.100.9")
	exp := netip.MustParseAddr("192.0.2.1")
	week := 7 * 24 * time.Hour
	feed := func(from, to time.Time) {
		var recs []flow.Record
		for m := from; m.Before(to); m = m.Add(time.Minute) {
			ago := now.Sub(m)
			b := uint64(mbps(ago) * 1e6 / 8 * 60)
			recs = append(recs, flow.Record{Start: m, End: m.Add(59 * time.Second), Src: peer, Dst: vip,
				SrcPort: uint16(30000 + int(m.Unix()/60)%20000), DstPort: 443, Proto: 6, Bytes: b, Packets: b/1000 + 1,
				Mult: 1, SamplingKnown: true, Exporter: exp, Source: flow.SrcNetFlow9})
		}
		p.Ingest(recs)
		p.FlushRows()
	}
	feed(now.Add(-week-150*time.Minute), now.Add(-week+10*time.Minute)) // the same hours a week ago
	feed(now.Add(-150*time.Minute), now.Add(-time.Minute))
	p.FlushRollups()
	d := New(st, inv, Config{})
	return d, now
}

func volumeFindings(t *testing.T, d *Detector, now time.Time) map[string]store.Finding {
	t.Helper()
	fs, err := d.St.Findings(store.FindingQuery{From: now.Add(-48 * time.Hour), To: now.Add(time.Hour), Status: "all"})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]store.Finding{}
	for _, f := range fs {
		if f.Kind == KindVolume || f.Kind == KindVolumeOK {
			out[f.Kind+"/"+f.Port] = f
		}
	}
	return out
}

func TestVolumeRules(t *testing.T) {
	if testing.Short() {
		t.Skip("stores a week-old hour")
	}
	// 10 Mbit/s all along, except a surge of 30 Mbit/s from 40 to 25
	// minutes ago and a dip of 2 Mbit/s from 100 to 80 minutes ago
	rate := func(ago time.Duration) float64 {
		switch {
		case ago > 6*24*time.Hour:
			return 10
		case ago <= 40*time.Minute && ago > 25*time.Minute:
			return 30
		case ago <= 100*time.Minute && ago > 80*time.Minute:
			return 2
		}
		return 10
	}
	d, now := volumeFixture(t, "watch Shop max=20M min=3M surge=100% drop=50% for=10m\n", rate)
	var seen []store.Finding
	d.OnFinding = func(f store.Finding) { seen = append(seen, f) }

	// ordinary traffic: nothing to say
	if _, err := d.Run(now.Add(-60 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := volumeFindings(t, d, now); len(got) != 0 {
		t.Fatalf("ordinary traffic made findings: %v", got)
	}

	// the dip is below the floor and far below last week's
	if _, err := d.Run(now.Add(-85 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	got := volumeFindings(t, d, now)
	if got["volume/min"].ID == 0 || got["volume/drop"].ID == 0 {
		t.Fatalf("the dip is not reported: %v", got)
	}
	if got["volume/min"].Sev != 3 || got["volume/min"].Src != "Shop" {
		t.Errorf("min finding: %+v", got["volume/min"])
	}
	if got["volume/max"].ID != 0 || got["volume/surge"].ID != 0 {
		t.Errorf("the dip also reported a surge: %v", got)
	}

	// back to normal: the dip's findings are closed with a recovery each
	if _, err := d.Run(now.Add(-60 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	got = volumeFindings(t, d, now)
	if got["volume/min"].Status != store.FindingDone || got["volume_ok/min"].ID == 0 || got["volume_ok/drop"].ID == 0 {
		t.Fatalf("the recovery is not reported: %v", got)
	}

	// the surge is above the ceiling and far above last week's
	if _, err := d.Run(now.Add(-26 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	got = volumeFindings(t, d, now)
	if got["volume/max"].Status != store.FindingOpen || got["volume/surge"].Status != store.FindingOpen {
		t.Fatalf("the surge is not reported: %v", got)
	}
	if peak, _ := got["volume/max"].Ev["peak"].(float64); peak < 29e6 || peak > 31e6 {
		t.Errorf("peak %v, want about 30 Mbit/s", got["volume/max"].Ev["peak"])
	}
	n := len(seen)
	// the same surge seen again extends the finding and is not sent twice
	if _, err := d.Run(now.Add(-26 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if len(seen) != n {
		t.Errorf("the same finding was sent again: %d -> %d", n, len(seen))
	}

	// nothing at all received in a window is a collector that is down,
	// not a fall in traffic
	d2, now2 := volumeFixture(t, "watch Shop min=3M drop=50%\n", rate)
	if _, err := d2.Run(now2.Add(-4 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := volumeFindings(t, d2, now2); len(got) != 0 {
		t.Errorf("a window without any data made findings: %v", got)
	}

	// the volume rules belong to the registered editions
	d3, now3 := volumeFixture(t, "watch Shop min=3M\n", rate)
	d3.Paid = func() bool { return false }
	if _, err := d3.Run(now3.Add(-85 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := volumeFindings(t, d3, now3); len(got) != 0 {
		t.Errorf("an unregistered installation got volume findings: %v", got)
	}
}
