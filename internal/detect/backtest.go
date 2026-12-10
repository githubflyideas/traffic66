package detect

import (
	"math"
	"sort"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Trying a limit before writing it down: Backtest plays the last days
// through the same verdicts the live rule gives and says when it would
// have spoken; Suggest proposes a ceiling and a floor from how the
// address set has actually behaved. Neither saves anything.

// Episode is one stretch in which a limit would have been broken.
type Episode struct {
	Rule    string  `json:"rule"`
	From    int64   `json:"from"` // ms
	To      int64   `json:"to"`   // ms
	Mins    float64 `json:"mins"`
	Extreme float64 `json:"extreme_bps"` // the peak (max, surge) or the lowest rate (min, drop)
}

// BacktestResult is what a limit would have done over the last days.
type BacktestResult struct {
	Days     int       `json:"days"`
	From     int64     `json:"from"`
	To       int64     `json:"to"`
	Episodes []Episode `json:"episodes"`
	Judged   int       `json:"judged"`  // windows that could be judged
	Windows  int       `json:"windows"` // windows there were
	Note     string    `json:"note,omitempty"`
}

// Backtest plays the last days through w's limits, a window every
// Config.Every, ending Config.Lag ago like the live rule. Neither the
// sampled-flow guard nor the "nothing received" one is applied: the
// first needs the flow records, which reach back only so far, and the
// second is a statement about the collector, not about the traffic.
func (d *Detector) Backtest(w enrich.Watch, days int, now time.Time) (*BacktestResult, error) {
	if days < 1 {
		days = 1
	}
	days = min(days, 7)
	end := now.UTC().Add(-d.Cfg.Lag).Truncate(time.Minute)
	start := end.Add(-time.Duration(days) * 24 * time.Hour)
	n := int(end.Sub(start) / time.Minute)
	res := &BacktestResult{Days: days, From: start.UnixMilli(), To: end.UnixMilli()}

	cur, err := d.St.BillingStep(store.Query{From: start, To: end}, w.Addrs, time.Minute)
	if err != nil {
		return nil, err
	}
	cv, cok := minuteSeries(cur, w.Dir, start, n)
	// a minute nothing was received in is not a minute the traffic was zero
	if act, err := d.St.ActiveMinutes(start, end); err == nil {
		for i := range cok {
			cok[i] = cok[i] && act[i]
		}
	}

	// earlier weeks, as running sums so a window's mean costs nothing
	type week struct{ sum, cnt []float64 }
	var weeks []week
	if w.Surge > 0 || w.Drop > 0 {
		for k := 1; k <= volumeWeeks; k++ {
			off := time.Duration(k) * 7 * 24 * time.Hour
			b, err := d.St.BillingStep(store.Query{From: start.Add(-off), To: end.Add(-off)}, w.Addrs, time.Minute)
			if err != nil {
				continue
			}
			v, ok := minuteSeries(b, w.Dir, start.Add(-off), n)
			wk := week{sum: make([]float64, n+1), cnt: make([]float64, n+1)}
			for i := 0; i < n; i++ {
				wk.sum[i+1], wk.cnt[i+1] = wk.sum[i], wk.cnt[i]
				if ok[i] {
					wk.sum[i+1] += v[i]
					wk.cnt[i+1]++
				}
			}
			weeks = append(weeks, wk)
		}
	}

	forMin := int(w.For / time.Minute)
	type open struct {
		on       bool
		from, to time.Time
		extreme  float64
		coolTill time.Time
	}
	state := map[string]*open{}
	for _, r := range rulesOf(w) {
		state[r] = &open{}
	}
	flush := func(r string, o *open) {
		res.Episodes = append(res.Episodes, Episode{Rule: r, From: o.from.UnixMilli(), To: o.to.UnixMilli(),
			Mins: o.to.Sub(o.from).Minutes(), Extreme: o.extreme})
		o.on = false
	}
	for i := forMin; i <= n; i += int(d.Cfg.Every / time.Minute) {
		res.Windows++
		at := start.Add(time.Duration(i) * time.Minute)
		var vals []float64
		for j := i - forMin; j < i; j++ {
			if cok[j] {
				vals = append(vals, cv[j])
			}
		}
		if len(vals) < forMin*4/5 {
			continue
		}
		var means []float64
		for _, wk := range weeks {
			if c := wk.cnt[i] - wk.cnt[i-forMin]; c >= float64(forMin)*4/5 {
				means = append(means, (wk.sum[i]-wk.sum[i-forMin])/c)
			}
		}
		base := median(means)
		judged := false
		for _, r := range rulesOf(w) {
			v := decide(w, r, vals, base, len(means), 0, false, at.Add(-w.For), at)
			if v.State == vUnknown {
				continue
			}
			judged = true
			o := state[r]
			switch {
			case v.State == vBroken && !o.on && !at.Before(o.coolTill):
				o.on, o.from, o.to = true, at.Add(-w.For), at
				o.extreme = math.NaN()
			case v.State == vClear && o.on:
				flush(r, o)
				o.coolTill = at.Add(d.Cfg.Gap)
			}
			if o.on {
				o.to = at
				x := v.Cur
				if r == "max" || r == "surge" {
					x = peak(vals)
					if math.IsNaN(o.extreme) || x > o.extreme {
						o.extreme = x
					}
				} else if math.IsNaN(o.extreme) || x < o.extreme {
					o.extreme = x
				}
			}
		}
		if judged {
			res.Judged++
		}
	}
	for _, r := range rulesOf(w) {
		if o := state[r]; o.on {
			flush(r, o)
		}
	}
	sort.Slice(res.Episodes, func(i, j int) bool { return res.Episodes[i].From < res.Episodes[j].From })
	switch {
	case res.Windows > 0 && res.Judged == 0:
		res.Note = "no_history"
	case (w.Surge > 0 || w.Drop > 0) && len(weeks) == 0:
		res.Note = "no_baseline"
	}
	return res, nil
}
