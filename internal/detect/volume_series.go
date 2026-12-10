package detect

import (
	"sort"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

// Per-minute views of a billing series, shared by the live rule and its
// trial on past days.

func pickDir(b *store.Billing, dir string) []float64 {
	switch dir {
	case "in":
		return b.In
	case "out":
		return b.Out
	}
	return b.Total
}

// minuteSeries lays a billing series out per minute from start for n
// minutes: the value of the bucket each minute lies in, and whether the
// data covers it. Minutes the data does not cover (before it began, or
// not yet settled) are marked invalid, whatever the bucket width.
func minuteSeries(b *store.Billing, dir string, start time.Time, n int) ([]float64, []bool) {
	vals, ok := make([]float64, n), make([]bool, n)
	src := pickDir(b, dir)
	if len(b.Times) == 0 {
		return vals, ok
	}
	step := time.Duration(b.Step) * time.Second
	first := time.UnixMilli(b.Times[0])
	for i := 0; i < n; i++ {
		t := start.Add(time.Duration(i) * time.Minute)
		j := int(t.Sub(first) / step)
		if t.Before(first) || j < 0 || j >= len(src) {
			continue
		}
		if b.DataFrom > 0 && t.Before(time.UnixMilli(b.DataFrom)) {
			continue
		}
		if b.SettledTo > 0 && t.UnixMilli() >= b.SettledTo {
			continue
		}
		vals[i], ok[i] = src[j], true
	}
	return vals, ok
}

// windowRates is the per-minute rates of the n minutes from start that the
// data covers, or nil when it covers fewer than four fifths of them.
func windowRates(b *store.Billing, dir string, start time.Time, n int) []float64 {
	v, ok := minuteSeries(b, dir, start, n)
	var out []float64
	for i := range v {
		if ok[i] {
			out = append(out, v[i])
		}
	}
	if len(out) < n*4/5 {
		return nil
	}
	return out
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

func median(x []float64) float64 {
	if len(x) == 0 {
		return 0
	}
	c := append([]float64(nil), x...)
	sort.Float64s(c)
	if n := len(c); n%2 == 0 {
		return (c[n/2-1] + c[n/2]) / 2
	}
	return c[len(c)/2]
}

func peak(x []float64) float64 {
	p := 0.0
	for _, v := range x {
		p = max(p, v)
	}
	return p
}
