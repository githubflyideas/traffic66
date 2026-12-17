package detect

import (
	"log"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/store"
)

// usualRate is the middle of the window's mean over the last volumeWeeks
// weeks (the weeks the data covers), and how many weeks that was. The
// weeks come from the flow records while they reach back and from the
// hourly summaries after.
func (d *Detector) usualRate(w enrich.Watch, from time.Time, mins int) (float64, int) {
	var means []float64
	for k := 1; k <= volumeWeeks; k++ {
		off := time.Duration(k) * 7 * 24 * time.Hour
		st := from.Add(-off)
		b, err := d.St.Billing(store.Query{From: st, To: st.Add(time.Duration(mins) * time.Minute)}, w.Addrs)
		if err != nil {
			continue
		}
		if vals := windowRates(b, w.Dir, st, mins); vals != nil {
			means = append(means, mean(vals))
		}
	}
	return median(means), len(means)
}

// Judge applies every rule of w to the window of w.For minutes ending at
// end, without saving anything.
func (d *Detector) Judge(w enrich.Watch, end time.Time) ([]Verdict, error) {
	mins := int(w.For / time.Minute)
	from := end.Add(-w.For)
	q := store.Query{From: from, To: end}
	unjudged := func(reason string) []Verdict {
		var out []Verdict
		for _, r := range rulesOf(w) {
			out = append(out, Verdict{Rule: r, Status: "unknown", Reason: reason})
		}
		return out
	}
	// Nothing received from anyone is a collector or a link that is
	// down, not a product whose traffic fell: say nothing about it.
	tot, err := d.St.Totals(q)
	if err != nil {
		return nil, err
	}
	if tot.Flows == 0 {
		return unjudged(ReasonNoFlows), nil
	}
	cur, err := d.St.Billing(q, w.Addrs)
	if err != nil {
		return nil, err
	}
	vals := windowRates(cur, w.Dir, from, mins)
	if vals == nil {
		return unjudged(ReasonNoData), nil
	}
	var base float64
	var weeks int
	if w.Surge > 0 || w.Drop > 0 {
		base, weeks = d.usualRate(w, from, mins)
	}
	samples, serr := d.St.WatchSamples(q, w.Addrs)
	ds := d.St.DetailStart()
	// A device that went quiet takes its share of the traffic with it: a
	// floor or a drop judged then would be about the device, not the
	// traffic, and would be broken for every address at once. Such a
	// device is one that carried traffic in the same hours a week ago.
	var silent []string
	if w.Min > 0 || w.Drop > 0 {
		silent = d.silentExporters(from, end)
	}
	var out []Verdict
	for _, r := range rulesOf(w) {
		if (r == "min" || r == "drop") && len(silent) > 0 {
			out = append(out, Verdict{Rule: r, Status: "unknown", Reason: ReasonSilent, Cur: mean(vals)})
			continue
		}
		v := decide(w, r, vals, base, weeks, samples, serr == nil && !ds.IsZero() && !from.Before(ds), from, end)
		if v.Finding != nil {
			d.addCauses(v.Finding, w, from, end, r)
		}
		out = append(out, v)
	}
	return out, nil
}

// volume judges every watch at the window ending at end. It returns the
// findings for the limits that are broken (those that have not just
// recovered) and the state of every limit, so that a finding left open by
// an earlier run can be closed when its limit is clear.
func (d *Detector) volume(end time.Time) ([]store.Finding, map[string]vstate) {
	if d.Paid != nil && !d.Paid() {
		return nil, nil
	}
	ws := d.Inv.Watches()
	ws = append(ws, d.autoWatches(end, ws)...)
	if len(ws) == 0 {
		return nil, nil
	}
	cool := d.cooling(end)
	var out []store.Finding
	state := map[string]vstate{}
	for _, w := range ws {
		vs, err := d.Judge(w, end)
		if err != nil {
			// one watch that cannot be answered does not stop the others
			log.Printf("detect: watch %s: %v", w.Target, err)
			continue
		}
		for _, v := range vs {
			k := v.key(w)
			state[k] = v.State
			switch {
			case v.Finding == nil:
			case cool[k]:
				state[k] = vHold // recovered a moment ago: not opened again yet
			default:
				out = append(out, *v.Finding)
			}
		}
	}
	return out, state
}

// silentExporters is store.SilentExporters for the window [from, end),
// asked once per window however many watches are judged on it.
func (d *Detector) silentExporters(from, end time.Time) []string {
	key := from.Format(time.RFC3339) + "|" + end.Format(time.RFC3339)
	d.mu.Lock()
	if d.silentKey == key {
		out := d.silent
		d.mu.Unlock()
		return out
	}
	d.mu.Unlock()
	out, err := d.St.SilentExporters(from, end)
	if err != nil {
		log.Printf("detect: devices heard from: %v", err)
		return nil
	}
	d.mu.Lock()
	d.silentKey, d.silent = key, out
	d.mu.Unlock()
	return out
}
