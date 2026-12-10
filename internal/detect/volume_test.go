package detect

import (
	"math"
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
	return volumeFixtureB(t, watch, mbps, nil, 1)
}

// volumeFixtureB also sends a second peer's traffic (peerB, Mbit/s by time)
// and stores weeks earlier weeks of the hours around the same time.
func volumeFixtureB(t *testing.T, watch string, mbps, peerB func(ago time.Duration) float64, weeks int) (*Detector, time.Time) {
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
	peer2 := netip.MustParseAddr("198.51.100.77")
	feed := func(from, to time.Time) {
		var recs []flow.Record
		one := func(m time.Time, src netip.Addr, port uint16, r float64) {
			if r <= 0 {
				return
			}
			b := uint64(r * 1e6 / 8 * 60)
			recs = append(recs, flow.Record{Start: m, End: m.Add(59 * time.Second), Src: src, Dst: vip,
				SrcPort: uint16(30000+int(m.Unix()/60)%20000) + port, DstPort: 443, Proto: 6, Bytes: b, Packets: b/1000 + 1,
				Mult: 1, SamplingKnown: true, Exporter: exp, Source: flow.SrcNetFlow9})
		}
		for m := from; m.Before(to); m = m.Add(time.Minute) {
			ago := now.Sub(m)
			one(m, peer, 0, mbps(ago))
			if peerB != nil {
				one(m, peer2, 7, peerB(ago))
			}
		}
		p.Ingest(recs)
		p.FlushRows()
	}
	for k := 1; k <= weeks; k++ { // the same hours in earlier weeks
		w := time.Duration(k) * week
		feed(now.Add(-w-150*time.Minute), now.Add(-w+10*time.Minute))
	}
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

// who the traffic was with comes with the finding; a rate that hovers at
// the line neither closes it nor opens it again; and what recovered is
// not reopened within the cooldown.
func TestVolumeCausesHoldAndCooldown(t *testing.T) {
	if testing.Short() {
		t.Skip("stores a week-old hour")
	}
	// peer A sends 10 Mbit/s all along; peer B adds 20 from 60 to 45
	// minutes ago (30 in all, a surge), 9 from 45 to 30 (19 in all: under
	// the ceiling, but not clear of it), nothing from 30 to 12, and 20
	// again from 12 minutes ago
	a := func(time.Duration) float64 { return 10 }
	b := func(ago time.Duration) float64 {
		switch {
		case ago <= 60*time.Minute && ago > 45*time.Minute:
			return 20
		case ago <= 45*time.Minute && ago > 30*time.Minute:
			return 9
		case ago <= 12*time.Minute:
			return 20
		}
		return 0
	}
	d, now := volumeFixtureB(t, "watch Shop max=20M for=5m\n", func(ago time.Duration) float64 { return a(ago) }, b, 1)
	var sent []store.Finding
	d.OnFinding = func(f store.Finding) { sent = append(sent, f) }

	if _, err := d.Run(now.Add(-50 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	got := volumeFindings(t, d, now)
	f := got["volume/max"]
	if f.Status != store.FindingOpen {
		t.Fatalf("the ceiling is not reported: %v", got)
	}
	peers, _ := f.Ev["peers"].([]any)
	if len(peers) == 0 {
		t.Fatalf("no causes in the evidence: %v", f.Ev)
	}
	top, _ := peers[0].(map[string]any)
	if top["key"] != "198.51.100.77" {
		t.Errorf("top cause %v, want the peer that added the traffic", top)
	}
	if n, _ := top["now"].(float64); n < 19e6 || n > 21e6 {
		t.Errorf("top cause now %v, want about 20 Mbit/s", top["now"])
	}
	if w, _ := top["was"].(float64); w != 0 {
		t.Errorf("top cause was %v, want 0 a week ago", top["was"])
	}
	if ports, _ := f.Ev["ports"].([]any); len(ports) == 0 {
		t.Errorf("no service in the evidence: %v", f.Ev)
	}

	// 19 Mbit/s: under the ceiling but inside the margin — still open
	if _, err := d.Run(now.Add(-35 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := volumeFindings(t, d, now); got["volume/max"].Status != store.FindingOpen || got["volume_ok/max"].ID != 0 {
		t.Fatalf("a rate at the line closed the finding: %v", got)
	}

	// 10 Mbit/s: clear — closed, with how long and how bad
	if _, err := d.Run(now.Add(-20 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	got = volumeFindings(t, d, now)
	if got["volume/max"].Status != store.FindingDone || got["volume_ok/max"].ID == 0 {
		t.Fatalf("the recovery is not reported: %v", got)
	}
	ok := got["volume_ok/max"]
	if m, _ := ok.Ev["mins"].(float64); m < 20 || m > 40 {
		t.Errorf("recovery says %v minutes, want about 30", ok.Ev["mins"])
	}
	if p, _ := ok.Ev["peak"].(float64); p < 29e6 {
		t.Errorf("recovery peak %v, want about 30 Mbit/s", ok.Ev["peak"])
	}

	// 30 Mbit/s again: inside the cooldown, so not opened again
	n := len(sent)
	if _, err := d.Run(now.Add(-3 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if got := volumeFindings(t, d, now); got["volume/max"].Status == store.FindingOpen || len(sent) != n {
		t.Fatalf("a limit that had just recovered was opened again: %v", got)
	}
}

// the usual rate is the middle of the earlier weeks, so one odd week does
// not spoil it; a ceiling rests on enough sampled flows.
func TestVolumeUsualRateAndSamples(t *testing.T) {
	if testing.Short() {
		t.Skip("stores weeks")
	}
	rate := func(ago time.Duration) float64 {
		switch {
		case ago > 20*24*time.Hour: // three weeks back: an odd week
			return 100
		}
		return 10
	}
	d, now := volumeFixtureB(t, "watch Shop surge=100% max=1G for=5m\n", rate, nil, 3)
	w := d.Inv.Watches()[0]
	vs, err := d.Judge(w, now.Add(-30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range vs {
		if v.Rule == "surge" {
			if v.Weeks != 3 || v.Base < 9e6 || v.Base > 11e6 {
				t.Errorf("usual rate %v from %d weeks, want 10 Mbit/s from 3", v.Base, v.Weeks)
			}
			if v.Status != "ok" {
				t.Errorf("surge status %q, want ok", v.Status)
			}
		}
	}

	// a ceiling is not judged on four sampled flows (five minutes of one
	// peer are five rows; with ten needed)
	d2, now2 := volumeFixtureB(t, "watch Shop max=1M for=5m\n", func(time.Duration) float64 { return 30 }, nil, 1)
	vs, err = d2.Judge(d2.Inv.Watches()[0], now2.Add(-30*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if len(vs) != 1 || vs[0].Status != "unknown" || vs[0].Reason != ReasonFewSamples {
		t.Errorf("verdict %+v, want unknown (few samples)", vs)
	}
}

// A limit can be tried on the last days before it is written down: the
// same verdicts, played back, name each stretch it would have spoken in —
// once, not once per window.
func TestVolumeBacktestAndSuggest(t *testing.T) {
	if testing.Short() {
		t.Skip("stores a week-old hour")
	}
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
	res, err := d.Backtest(d.Inv.Watches()[0], 1, now)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]Episode{}
	for _, e := range res.Episodes {
		got[e.Rule] = append(got[e.Rule], e)
	}
	for _, r := range []string{"max", "min", "surge", "drop"} {
		if len(got[r]) != 1 {
			t.Fatalf("%s: %d episodes, want 1 (%+v)", r, len(got[r]), res.Episodes)
		}
	}
	if x := got["max"][0].Extreme; x < 29e6 || x > 31e6 {
		t.Errorf("max episode peak %v, want about 30 Mbit/s", x)
	}
	if x := got["min"][0].Extreme; x < 1.9e6 || x > 2.1e6 {
		t.Errorf("min episode low %v, want about 2 Mbit/s", x)
	}
	if res.Judged == 0 || res.Judged >= res.Windows {
		t.Errorf("judged %d of %d windows; only the hours with data can be judged", res.Judged, res.Windows)
	}

	// nothing stored means nothing to say, and it says so
	d2, now2 := volumeFixture(t, "watch Shop max=20M\n", rate)
	res, err = d2.Backtest(d2.Inv.Watches()[0], 1, now2.Add(-30*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Episodes) != 0 || res.Note != "no_history" {
		t.Errorf("an empty past gave %+v", res)
	}

	// the suggestion rests on hours; too few and it proposes nothing
	sg, err := d.Suggest(d.Inv.Watches()[0], 7, now)
	if err != nil {
		t.Fatal(err)
	}
	if sg.Max != 0 {
		t.Errorf("suggested %v from %d hours, want nothing from so few", sg.Max, sg.Hours)
	}
}

// The figure an alert states is the figure the billing page shows for the
// same window: the mean of the billing series' buckets in it, and (for
// traffic that is all one direction through the product) the bytes of the
// window as bits per second.
func TestVolumeAlertMatchesBillingPage(t *testing.T) {
	if testing.Short() {
		t.Skip("stores a few hours of flows")
	}
	rate := func(ago time.Duration) float64 {
		if ago <= 40*time.Minute && ago > 25*time.Minute {
			return 30
		}
		return 10
	}
	d, now := volumeFixture(t, "watch Shop max=20M for=10m\n", rate)
	w := d.Inv.Watches()[0]
	end := now.Add(-25 * time.Minute) // the window lies wholly in the 30 Mbit/s stretch
	vs, err := d.Judge(w, end)
	if err != nil || len(vs) != 1 || vs[0].Finding == nil {
		t.Fatalf("verdicts: %v %+v", err, vs)
	}
	q := store.Query{From: end.Add(-w.For), To: end}
	b, err := d.St.Billing(q, w.Addrs)
	if err != nil {
		t.Fatal(err)
	}
	var sum float64
	var n int
	for i, ts := range b.Times {
		if tm := time.UnixMilli(ts); !tm.Before(q.From) && tm.Before(q.To) {
			sum += b.Total[i]
			n++
		}
	}
	if n == 0 {
		t.Fatal("the billing series has no bucket in the window")
	}
	if page, alert := sum/float64(n), vs[0].Cur; math.Abs(page-alert) > 1 {
		t.Errorf("billing page %.0f bit/s, alert %.0f bit/s", page, alert)
	}
	tot, err := d.St.Totals(q)
	if err != nil {
		t.Fatal(err)
	}
	if bps := float64(tot.Wire) * 8 / w.For.Seconds(); math.Abs(bps-30e6) > 0.02*30e6 || math.Abs(vs[0].Cur-30e6) > 0.02*30e6 {
		t.Errorf("30 Mbit/s were sent: totals say %.0f, alert says %.0f", bps, vs[0].Cur)
	}
}
