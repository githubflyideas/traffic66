package detect

import (
	"sort"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/store"
)

// rankCauses sets the window's parties against the same window a week
// earlier and returns the limit that changed most in the direction of the
// breach: those that grew for a ceiling or a surge, those that fell — the
// ones that went quiet included — for a floor or a drop. Rates are bits
// per second over secs.
func rankCauses(now, was []store.Cause, secs float64, grew bool, limit int) []map[string]any {
	type row struct {
		cc       string
		now, was float64
	}
	rows := map[string]*row{}
	add := func(cs []store.Cause, set func(*row, float64)) {
		for _, c := range cs {
			r := rows[c.Key]
			if r == nil {
				r = &row{}
				rows[c.Key] = r
			}
			if r.cc == "" {
				r.cc = c.CC
			}
			set(r, c.Bytes*8/secs)
		}
	}
	add(now, func(r *row, v float64) { r.now = v })
	add(was, func(r *row, v float64) { r.was = v })
	delta := func(r *row) float64 {
		if grew {
			return r.now - r.was
		}
		return r.was - r.now
	}
	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := delta(rows[keys[i]]), delta(rows[keys[j]])
		return a > b || a == b && keys[i] < keys[j]
	})
	var out []map[string]any
	for _, k := range keys {
		if r := rows[k]; len(out) < limit && delta(r) > 0 {
			m := map[string]any{"key": k, "now": r.now, "was": r.was}
			if r.cc != "" {
				m["cc"] = r.cc
			}
			out = append(out, m)
		}
	}
	return out
}

// addCauses writes into a finding who the traffic of the watch was with in
// the window, and on which services, as against the same window a week
// earlier.
func (d *Detector) addCauses(f *store.Finding, w enrich.Watch, from, end time.Time, rule string) {
	week := 7 * 24 * time.Hour
	for _, by := range []struct {
		name  string
		limit int
	}{{"peer", causePeers}, {"port", causePorts}} {
		now, err := d.St.WatchCauses(store.Query{From: from, To: end}, w.Addrs, by.name, 0)
		if err != nil {
			continue
		}
		was, _ := d.St.WatchCauses(store.Query{From: from.Add(-week), To: end.Add(-week)}, w.Addrs, by.name, 0)
		if out := rankCauses(now, was, end.Sub(from).Seconds(), rule == "max" || rule == "surge", by.limit); len(out) > 0 {
			f.Ev[by.name+"s"] = out
		}
	}
}
