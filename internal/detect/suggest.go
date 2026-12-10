package detect

import (
	"math"
	"sort"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Suggestion is a ceiling and a floor proposed from the last days.
type Suggestion struct {
	Days  int     `json:"days"`
	Hours int     `json:"hours"` // hourly points the figures rest on
	P5    float64 `json:"p5_bps"`
	P50   float64 `json:"p50_bps"`
	P95   float64 `json:"p95_bps"`
	P99   float64 `json:"p99_bps"`
	Peak  float64 `json:"peak_bps"`
	Max   float64 `json:"max_bps"`           // a ceiling a normal hour does not reach: above the 99th percentile
	Min   float64 `json:"min_bps,omitempty"` // a floor under the 5th, only for traffic that is steady
	MaxS  string  `json:"max,omitempty"`     // Max and Min as a watch line writes them
	MinS  string  `json:"min,omitempty"`
}

func percentile(sorted []float64, p float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	return sorted[int(math.Round(p*float64(len(sorted)-1)))]
}

// roundNice rounds up to two significant figures, so a suggested limit
// reads like one a person would write.
func roundNice(v float64, up bool) float64 {
	if v <= 0 {
		return 0
	}
	e := math.Pow(10, math.Floor(math.Log10(v))-1)
	if up {
		return math.Ceil(v/e) * e
	}
	return math.Floor(v/e) * e
}

// Suggest proposes limits for w's address set and direction from its
// hourly rates over the last days (up to 30): the ceiling a quarter above
// the 99th percentile, the floor half the 5th — and a floor only when the
// traffic is steady enough (its 5th percentile at least a fifth of its
// median, and above the baseline floor) for a floor to mean anything.
func (d *Detector) Suggest(w enrich.Watch, days int, now time.Time) (*Suggestion, error) {
	days = max(1, min(days, 30))
	end := now.UTC().Truncate(time.Hour)
	b, err := d.St.BillingHourly(store.Query{From: end.Add(-time.Duration(days) * 24 * time.Hour), To: end}, w.Addrs)
	if err != nil {
		return nil, err
	}
	src := pickDir(b, w.Dir)
	var xs []float64
	for i, ms := range b.Times {
		// an hour with no traffic at all is taken for an hour nothing was
		// received in, and left out: the figures are of the hours the
		// address was in use
		if i < len(src) && src[i] > 0 && (b.SettledTo == 0 || ms < b.SettledTo) && (b.DataFrom == 0 || ms >= b.DataFrom) {
			xs = append(xs, src[i])
		}
	}
	s := &Suggestion{Days: days, Hours: len(xs)}
	if len(xs) < 24 {
		return s, nil
	}
	sort.Float64s(xs)
	s.P5, s.P50, s.P95, s.P99, s.Peak = percentile(xs, .05), percentile(xs, .5), percentile(xs, .95), percentile(xs, .99), xs[len(xs)-1]
	s.Max = roundNice(s.P99*1.25, true)
	if s.P5 >= volumeBaseFloor && s.P5 >= s.P50/5 {
		s.Min = roundNice(s.P5*0.5, false)
	}
	s.MaxS = enrich.FormatRate(s.Max)
	if s.Min > 0 {
		s.MinS = enrich.FormatRate(s.Min)
	}
	return s, nil
}
