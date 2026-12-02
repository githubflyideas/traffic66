package api

import (
	"errors"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

// What the overview compares with. A range of up to a day is set against
// the same time yesterday, up to a week against the same time last week, a
// longer one against the days before it. That is the automatic choice.
//
// Two more are asked for with the base parameter, for a range of up to a
// week: "week" is the same time one week back whatever the range, and
// "avg4" the mean of the same time in each of the four weeks before. They
// answer "is this Monday's peak every Monday's, or this one's?", and they
// are a registered feature (the same licences as the pages): the answer
// comes from the summaries, which are kept for 180 days, so the weeks it
// reaches back to are there.

// baselinePlan is the comparison chosen: its name for the page and how far
// back each compared period lies.
type baselinePlan struct {
	basis  string          // "day", "week", "prev" or "avg4"
	shifts []time.Duration // how far back each compared period starts
	days   int             // the days compared, for "prev"
}

// weekSpanLimit is the longest range a weekly comparison is made for. Ranges
// of more than six hours start on a whole hour, so the hour is allowed for.
const weekSpanLimit = 7*24*time.Hour + time.Hour

// planBaseline chooses the comparison for a range of span. mode is the
// base parameter: "" or "auto" for the automatic choice, "week" or "avg4".
// A range of more than a week keeps the automatic choice, whatever was
// asked: a comparison one week back would overlap it.
func planBaseline(mode string, span time.Duration) (baselinePlan, error) {
	const week = 7 * 24 * time.Hour
	switch mode {
	case "", "auto", "week", "avg4":
	default:
		return baselinePlan{}, errors.New("base must be auto, week or avg4")
	}
	if span <= weekSpanLimit {
		switch mode {
		case "week":
			return baselinePlan{basis: "week", shifts: []time.Duration{week}}, nil
		case "avg4":
			return baselinePlan{basis: "avg4", shifts: []time.Duration{week, 2 * week, 3 * week, 4 * week}}, nil
		}
	}
	switch {
	case span > weekSpanLimit:
		return baselinePlan{basis: "prev", shifts: []time.Duration{span}, days: int(span.Round(24*time.Hour) / (24 * time.Hour))}, nil
	case span > 25*time.Hour:
		return baselinePlan{basis: "week", shifts: []time.Duration{week}}, nil
	}
	return baselinePlan{basis: "day", shifts: []time.Duration{24 * time.Hour}}, nil
}

// paidBase reports whether the base parameter asks for one of the
// comparisons that need a licence.
func paidBase(mode string) bool { return mode == "week" || mode == "avg4" }

// meanTotals is the mean of the totals of the periods compared. Only the
// counted figures are averaged; the distinct-address counts of different
// weeks do not add up to anything.
func meanTotals(ts []store.Totals) store.Totals {
	switch len(ts) {
	case 0:
		return store.Totals{}
	case 1:
		return ts[0]
	}
	var b, w, p, f uint64
	for _, t := range ts {
		b, w, p, f = b+t.Bytes, w+t.Wire, p+t.Pkts, f+t.Flows
	}
	n := uint64(len(ts))
	return store.Totals{Bytes: b / n, Wire: w / n, Pkts: p / n, Flows: f / n}
}

// meanSeries is the mean, bucket by bucket, of series that cover the same
// buckets, n of them. A bucket with no traffic in a series is no data in
// it (before the installation, or a gap) and does not count; a bucket with
// no data in any of them is nil, a gap in the line.
func meanSeries(series [][]float64, n int) []any {
	out := make([]any, n)
	for i := 0; i < n; i++ {
		sum, have := 0.0, 0
		for _, s := range series {
			if i < len(s) && s[i] > 0 {
				sum += s[i]
				have++
			}
		}
		if have > 0 {
			out[i] = sum / float64(have)
		}
	}
	return out
}

// meanHostWire is a host's wire bytes in each compared period, averaged.
func (s *Server) meanHostWire(qs []store.Query, ips []string) map[string]uint64 {
	sum := map[string]uint64{}
	for _, q := range qs {
		for ip, v := range s.hostWire(q, ips) {
			sum[ip] += v
		}
	}
	for ip := range sum {
		sum[ip] /= uint64(len(qs))
	}
	return sum
}
