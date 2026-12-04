package detect

import (
	"log"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Volume rules: the traffic of a product line or of one address held
// above a ceiling, below a floor, or far from what it was at the same
// time a week ago. They are written as "watch" lines in the inventory
// (see enrich.Watch) and give one finding per rule that is broken, which
// is extended while it stays broken and followed by a "volume_ok" one when
// it is not.
const (
	KindVolume   = "volume"    // a limit on a product's or an address's traffic is broken
	KindVolumeOK = "volume_ok" // and it is back within it
)

// volumeBaseFloor is the lowest weekly baseline, in bits per second, that
// surge and drop are judged against: a percentage of a trickle is noise.
const volumeBaseFloor = 100e3

// volumeMaxAddrs caps the addresses listed in a finding's evidence.
const volumeMaxAddrs = 20

type vstate int

const (
	vUnknown vstate = iota // not judged: no data to judge by
	vOK
	vBroken
)

// volumeRule is one limit of one watch.
type volumeRule struct {
	w    enrich.Watch
	rule string // max, min, surge or drop
}

func (r volumeRule) key() string { return r.w.Target + "|" + r.w.Dir + "|" + r.rule }

// volume judges every watch at the window ending at end. It returns the
// findings for the limits that are broken and, for every limit that was
// judged and is not broken, its key — so that a finding left open by an
// earlier run can be closed with a recovery message.
func (d *Detector) volume(end time.Time) ([]store.Finding, map[string]vstate, error) {
	if d.Paid != nil && !d.Paid() {
		return nil, nil, nil
	}
	ws := d.Inv.Watches()
	if len(ws) == 0 {
		return nil, nil, nil
	}
	var out []store.Finding
	state := map[string]vstate{}
	for _, w := range ws {
		fs, st, err := d.judge(w, end)
		if err != nil {
			// one watch that cannot be answered does not stop the others
			log.Printf("detect: watch %s: %v", w.Target, err)
			continue
		}
		out = append(out, fs...)
		for k, v := range st {
			state[k] = v
		}
	}
	return out, state, nil
}

func pickDir(b *store.Billing, dir string) []float64 {
	switch dir {
	case "in":
		return b.In
	case "out":
		return b.Out
	}
	return b.Total
}

// window returns the settled bits per second of each bucket of b that lies
// inside [from, to), and whether the data covers the whole of it.
func settledRates(b *store.Billing, dir string, from, to time.Time) ([]float64, bool) {
	vals := pickDir(b, dir)
	var out []float64
	for i, ms := range b.Times {
		t := time.UnixMilli(ms)
		if i >= len(vals) || t.Before(from.Add(-time.Duration(b.Step)*time.Second+time.Second)) || !t.Before(to) {
			continue
		}
		if b.SettledTo > 0 && ms >= b.SettledTo {
			continue
		}
		out = append(out, vals[i])
	}
	full := b.DataFrom == 0 || time.UnixMilli(b.DataFrom).Before(from.Add(time.Second))
	return out, full
}

func mean(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	s := 0.0
	for _, v := range x {
		s += v
	}
	return s / float64(len(x))
}

// every reports whether pred holds for every value.
func every(x []float64, pred func(float64) bool) bool {
	for _, v := range x {
		if !pred(v) {
			return false
		}
	}
	return len(x) > 0
}

func (d *Detector) judge(w enrich.Watch, end time.Time) ([]store.Finding, map[string]vstate, error) {
	from := end.Add(-w.For)
	rules := []volumeRule{}
	if w.Max > 0 {
		rules = append(rules, volumeRule{w, "max"})
	}
	if w.Min > 0 {
		rules = append(rules, volumeRule{w, "min"})
	}
	if w.Surge > 0 {
		rules = append(rules, volumeRule{w, "surge"})
	}
	if w.Drop > 0 {
		rules = append(rules, volumeRule{w, "drop"})
	}
	state := map[string]vstate{}
	for _, r := range rules {
		state[r.key()] = vUnknown
	}
	// Nothing received from anyone is a collector or a link that is
	// down, not a product whose traffic fell: say nothing about it.
	tot, err := d.St.Totals(store.Query{From: from, To: end})
	if err != nil {
		return nil, state, err
	}
	if tot.Flows == 0 {
		return nil, state, nil
	}
	cur, err := d.St.Billing(store.Query{From: from, To: end}, w.Addrs)
	if err != nil {
		return nil, state, err
	}
	vals, full := settledRates(cur, w.Dir, from, end)
	need := int(w.For/time.Minute) * 4 / 5 // a fifth of the minutes may be missing
	if !full || len(vals) < need || cur.Step > 60 {
		return nil, state, nil
	}

	var base float64
	var haveBase bool
	if w.Surge > 0 || w.Drop > 0 {
		wk := 7 * 24 * time.Hour
		bb, err := d.St.Billing(store.Query{From: from.Add(-wk), To: end.Add(-wk)}, w.Addrs)
		if err == nil {
			if bv, bfull := settledRates(bb, w.Dir, from.Add(-wk), end.Add(-wk)); bfull && len(bv) > 0 {
				base = mean(bv)
				haveBase = base >= volumeBaseFloor
			}
		}
	}

	avg := mean(vals)
	peak := 0.0
	for _, v := range vals {
		peak = max(peak, v)
	}
	ev := func(m map[string]any) map[string]any {
		m["dir"], m["for"] = w.Dir, w.For.Minutes()
		if w.Product != "" {
			m["product"] = w.Product
		}
		var vips []string
		for i, a := range w.Addrs {
			if i == volumeMaxAddrs {
				break
			}
			vips = append(vips, a.String())
		}
		m["vips"], m["vips_n"] = vips, float64(len(w.Addrs))
		return m
	}
	var fs []store.Finding
	broke := func(r volumeRule, sev int, e map[string]any) {
		state[r.key()] = vBroken
		fs = append(fs, store.Finding{Kind: KindVolume, Sev: sev, Src: w.Target, Port: r.rule,
			First: from, Last: end, Ev: ev(e)})
	}
	for _, r := range rules {
		switch r.rule {
		case "max":
			if every(vals, func(v float64) bool { return v > w.Max }) {
				broke(r, 2, map[string]any{"peak": peak, "limit": w.Max})
			} else {
				state[r.key()] = vOK
			}
		case "min":
			if every(vals, func(v float64) bool { return v < w.Min }) {
				broke(r, 3, map[string]any{"limit": w.Min, "short": w.Min - avg})
			} else {
				state[r.key()] = vOK
			}
		case "surge":
			if !haveBase {
				continue
			}
			if every(vals, func(v float64) bool { return v >= base*(1+w.Surge) }) {
				broke(r, 2, map[string]any{"rise": (avg/base - 1) * 100, "base": base, "limit": w.Surge * 100, "peak": peak})
			} else {
				state[r.key()] = vOK
			}
		case "drop":
			if !haveBase {
				continue
			}
			if every(vals, func(v float64) bool { return v <= base*(1-w.Drop) }) {
				broke(r, 3, map[string]any{"fall": (1 - avg/base) * 100, "base": base, "limit": w.Drop * 100})
			} else {
				state[r.key()] = vOK
			}
		}
	}
	return fs, state, nil
}

// recoverVolume closes the volume findings left open by earlier runs whose
// limit was judged again at end and is no longer broken, and reports each
// with a volume_ok finding of its own — which is what a collector hears.
func (d *Detector) recoverVolume(end time.Time, state map[string]vstate) {
	if len(state) == 0 {
		return
	}
	open, err := d.St.Findings(store.FindingQuery{From: end.Add(-48 * time.Hour), To: end.Add(time.Minute), Status: store.FindingOpen, Limit: 500})
	if err != nil {
		log.Printf("detect: volume recovery: %v", err)
		return
	}
	for _, f := range open {
		if f.Kind != KindVolume {
			continue
		}
		dir, _ := f.Ev["dir"].(string)
		if dir == "" {
			dir = "total"
		}
		if state[f.Src+"|"+dir+"|"+f.Port] != vOK {
			continue
		}
		ok := store.Finding{Kind: KindVolumeOK, Sev: f.Sev, Src: f.Src, Port: f.Port,
			First: end, Last: end, Ev: map[string]any{"dir": dir, "since": float64(f.First.UnixMilli()), "product": f.Ev["product"], "for": f.Ev["for"]}}
		if p, _ := f.Ev["product"].(string); p == "" {
			delete(ok.Ev, "product")
		}
		id, created, err := d.St.SaveFinding(ok, d.Cfg.Gap)
		if err != nil {
			log.Printf("detect: volume recovery: %v", err)
			continue
		}
		// the breach is dealt with; a recurrence opens a new one. The
		// recovery notice is a report, not a task, so it is closed too.
		ids := []int64{f.ID}
		if created {
			ok.ID = id
			ids = append(ids, id)
		}
		if err := d.St.SetFindingStatus(ids, store.FindingDone); err != nil {
			log.Printf("detect: volume recovery: %v", err)
		}
		if created && d.OnFinding != nil {
			d.OnFinding(ok)
		}
	}
}
