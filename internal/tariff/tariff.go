// Package tariff turns measured traffic into money.
//
// It is a calculation and nothing else: no files, no database, no clock.
// A Rule says how a figure is taken from the measurements (average, peak,
// a percentile, or the volume), which direction it is taken on, how it is
// rounded, and how the rounded quantity is priced (a flat price, graduated
// tiers, or volume tiers, with a minimum quantity). Charge applies one rule
// to one Usage and returns the lines of a bill.
//
// Money is never a float. Prices and quantities are exact decimal numbers
// (math/big rationals, written as decimal strings in a rule), and the
// amount of each line is rounded once, half up, to a whole number of the
// currency's smallest unit (cents, fen, yen). The total of a bill is the sum
// of its rounded lines, so the lines a customer reads always add up to the
// total. The same rule on the same usage gives the same bill, on any
// machine.
//
// The measurements arrive as floats (bits per second per bucket) because
// that is what the store produces; each is rounded to a whole bit per
// second before any figure is taken, and from there on the arithmetic is
// exact.
package tariff

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
)

// Measure is the figure taken from the buckets of a period.
type Measure string

const (
	Average    Measure = "avg"
	Peak       Measure = "peak"
	Percentile Measure = "percentile"
	Volume     Measure = "volume"
)

// Direction is the traffic the figure is taken on.
type Direction string

const (
	In      Direction = "in"
	Out     Direction = "out"
	Total   Direction = "total" // in + out, inside traffic counted once
	Greater Direction = "greater"
)

// RoundMode is how a quantity is brought to the precision it is billed at.
type RoundMode string

const (
	Up      RoundMode = "up"
	Nearest RoundMode = "nearest" // half up
	Down    RoundMode = "down"
)

// TierMode says how a quantity that spans several tiers is priced.
type TierMode string

const (
	// Graduated prices each part of the quantity at the price of the
	// tier it falls in.
	Graduated TierMode = "graduated"
	// Whole prices all of the quantity at the price of the tier the
	// quantity reaches.
	Whole TierMode = "volume"
)

// Tier is one band of a price list. Upto is the top of the band, in the
// rule's unit, as a decimal string; the last tier has none and goes on
// without end. Price is per unit, in the currency's major unit (dollars,
// yuan), as a decimal string.
type Tier struct {
	Upto  string `json:"upto,omitempty"`
	Price string `json:"price"`
}

// Rule is how one thing is billed.
type Rule struct {
	ID      string  `json:"id"`
	Measure Measure `json:"measure"`
	// Percentile, for the percentile measure, in (0, 100], as a decimal
	// string ("95"). Nearest rank: the sorted samples, the top
	// (100 − p)% left out, the next one is the figure.
	Percentile string    `json:"percentile,omitempty"`
	Direction  Direction `json:"direction"`
	// Unit: kbps, mbps, gbps for the rate measures; mb, gb, tb, gib, tib
	// for volume (mb, gb, tb are powers of 1000; gib, tib of 1024).
	Unit string `json:"unit"`
	// Round is applied to the quantity, to Decimals places, before it is
	// priced.
	Round    RoundMode `json:"round"`
	Decimals int       `json:"decimals"`
	// Minimum quantity billed, in the rule's unit, as a decimal string
	// ("" for none). A period that used less is billed this much.
	Minimum  string   `json:"minimum,omitempty"`
	TierMode TierMode `json:"tier_mode"`
	Tiers    []Tier   `json:"tiers"`
	// Exponent is the number of decimal places of the currency's smallest
	// unit: 2 for dollars and yuan, 0 for yen.
	Exponent int `json:"exponent"`
}

// Usage is what was measured over a billing period.
type Usage struct {
	// Step is the width of a bucket in seconds. Only the rate measures
	// need the buckets.
	Step int64
	// In, Out and Total are bits per second per bucket, the same length.
	// A negative value is a bucket with no measurement: it is left out of
	// the figure, not counted as zero. Total may be nil when the rule is
	// not on the total.
	In, Out, Total []float64
	// Bytes for the volume measure; Total is the figure with inside
	// traffic counted once.
	InBytes, OutBytes, TotalBytes uint64
}

// Line is one line of a bill.
type Line struct {
	Quantity string `json:"quantity"` // in the rule's unit
	Price    string `json:"price"`    // per unit, major currency unit
	Amount   int64  `json:"amount"`   // smallest currency unit
}

// Bill is the result of one rule on one usage.
type Bill struct {
	RuleID string `json:"rule_id"`
	// Figure is the measured figure before rounding, Quantity after
	// rounding, Billed after the minimum; all in the rule's unit.
	Figure   string `json:"figure"`
	Quantity string `json:"quantity"`
	Billed   string `json:"billed"`
	// Samples counts the buckets the figure was taken from, Buckets all
	// of the period's. Samples < Buckets means part of the period has no
	// measurement and the caller must say so next to the bill.
	Samples int    `json:"samples"`
	Buckets int    `json:"buckets"`
	Lines   []Line `json:"lines"`
	Amount  int64  `json:"amount"` // sum of the lines
}

var (
	rateUnits = map[string]int64{"kbps": 1e3, "mbps": 1e6, "gbps": 1e9}
	volUnits  = map[string]*big.Int{
		"mb": big.NewInt(1e6), "gb": big.NewInt(1e9), "tb": big.NewInt(1e12),
		"gib": big.NewInt(1 << 30), "tib": big.NewInt(1 << 40),
	}
)

// Limits that keep a malformed rule from costing anything: a price list is
// short, and a decimal has a handful of digits.
const (
	maxTiers   = 64
	maxDecimal = 40 // characters of a decimal string
	maxPlaces  = 9  // decimal places of a quantity or price
)

// dec parses a plain decimal ("12", "0.005"); no sign, no exponent.
func dec(s string) (*big.Rat, error) {
	if s == "" || len(s) > maxDecimal {
		return nil, fmt.Errorf("%q is not a decimal number", s)
	}
	dot := strings.IndexByte(s, '.')
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '.' && i == dot && i > 0 && i < len(s)-1 {
			continue
		}
		if c < '0' || c > '9' {
			return nil, fmt.Errorf("%q is not a decimal number", s)
		}
	}
	if dot >= 0 && len(s)-dot-1 > maxPlaces {
		return nil, fmt.Errorf("%q has more than %d decimal places", s, maxPlaces)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, fmt.Errorf("%q is not a decimal number", s)
	}
	return r, nil
}

// Validate says whether the rule can be applied, and why not.
func (r *Rule) Validate() error {
	if r.ID == "" || len(r.ID) > 64 {
		return errors.New("rule needs an id of 1 to 64 characters")
	}
	switch r.Measure {
	case Average, Peak:
	case Percentile:
		p, err := dec(r.Percentile)
		if err != nil {
			return fmt.Errorf("percentile: %w", err)
		}
		if p.Sign() <= 0 || p.Cmp(big.NewRat(100, 1)) > 0 {
			return errors.New("percentile must be above 0 and at most 100")
		}
	case Volume:
	default:
		return fmt.Errorf("unknown measure %q", r.Measure)
	}
	switch r.Direction {
	case In, Out, Total, Greater:
	default:
		return fmt.Errorf("unknown direction %q", r.Direction)
	}
	if r.Measure == Volume {
		if volUnits[r.Unit] == nil {
			return fmt.Errorf("unit %q is not a volume unit", r.Unit)
		}
	} else if rateUnits[r.Unit] == 0 {
		return fmt.Errorf("unit %q is not a rate unit", r.Unit)
	}
	switch r.Round {
	case Up, Nearest, Down:
	default:
		return fmt.Errorf("unknown rounding %q", r.Round)
	}
	if r.Decimals < 0 || r.Decimals > maxPlaces {
		return fmt.Errorf("decimals must be 0 to %d", maxPlaces)
	}
	if r.Exponent < 0 || r.Exponent > 6 {
		return errors.New("exponent must be 0 to 6")
	}
	if r.Minimum != "" {
		if _, err := dec(r.Minimum); err != nil {
			return fmt.Errorf("minimum: %w", err)
		}
	}
	switch r.TierMode {
	case Graduated, Whole:
	default:
		return fmt.Errorf("unknown tier mode %q", r.TierMode)
	}
	if len(r.Tiers) == 0 || len(r.Tiers) > maxTiers {
		return fmt.Errorf("a price list has 1 to %d tiers", maxTiers)
	}
	prev := new(big.Rat)
	for i, t := range r.Tiers {
		if _, err := dec(t.Price); err != nil {
			return fmt.Errorf("tier %d price: %w", i+1, err)
		}
		last := i == len(r.Tiers)-1
		if last {
			if t.Upto != "" {
				return errors.New("the last tier must have no upper limit")
			}
			continue
		}
		up, err := dec(t.Upto)
		if err != nil {
			return fmt.Errorf("tier %d limit: %w", i+1, err)
		}
		if up.Cmp(prev) <= 0 {
			return fmt.Errorf("tier %d limit must be above the one before", i+1)
		}
		prev = up
	}
	return nil
}

// bps rounds one measurement to a whole bit per second.
func bps(x float64) (uint64, error) {
	if math.IsNaN(x) || math.IsInf(x, 0) || x > 1e15 {
		return 0, fmt.Errorf("measurement %v is not a rate", x)
	}
	return uint64(math.Round(x)), nil
}

// samples is the valid buckets of one series as whole bits per second, and
// the number of buckets there were.
func samples(v []float64) ([]uint64, int, error) {
	out := make([]uint64, 0, len(v))
	for _, x := range v {
		if x < 0 {
			continue
		}
		b, err := bps(x)
		if err != nil {
			return nil, 0, err
		}
		out = append(out, b)
	}
	return out, len(v), nil
}

// figureOf takes the rule's measure from one series, in bits per second.
func figureOf(r *Rule, v []uint64, p *big.Rat) *big.Rat {
	switch r.Measure {
	case Peak:
		var m uint64
		for _, x := range v {
			m = max(m, x)
		}
		return new(big.Rat).SetUint64(m)
	case Average:
		s := new(big.Int)
		for _, x := range v {
			s.Add(s, new(big.Int).SetUint64(x))
		}
		return new(big.Rat).SetFrac(s, big.NewInt(int64(len(v))))
	}
	// nearest rank, in whole numbers: index = ceil(p·n/100) − 1
	s := append([]uint64(nil), v...)
	sort.Slice(s, func(i, j int) bool { return s[i] < s[j] })
	k := new(big.Rat).Mul(p, big.NewRat(int64(len(s)), 100))
	idx := new(big.Int).Div(new(big.Int).Add(k.Num(), new(big.Int).Sub(k.Denom(), big.NewInt(1))), k.Denom())
	i := int(idx.Int64()) - 1
	i = max(0, min(i, len(s)-1))
	return new(big.Rat).SetUint64(s[i])
}

// roundTo brings q to the given places by the mode.
func roundTo(q *big.Rat, places int, m RoundMode) *big.Rat {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	x := new(big.Rat).Mul(q, new(big.Rat).SetInt(scale))
	n, d := x.Num(), x.Denom()
	quo, rem := new(big.Int).QuoRem(n, d, new(big.Int)) // q, r ≥ 0 here
	switch m {
	case Up:
		if rem.Sign() > 0 {
			quo.Add(quo, big.NewInt(1))
		}
	case Nearest:
		if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(d) >= 0 {
			quo.Add(quo, big.NewInt(1))
		}
	}
	return new(big.Rat).SetFrac(quo, scale)
}

// str writes a rational that is a decimal fraction as a plain decimal.
func str(q *big.Rat) string {
	s := q.FloatString(maxPlaces + 3)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// money turns a major-unit amount into whole smallest units, half up.
func money(q *big.Rat, exp int) (int64, error) {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exp)), nil)
	x := new(big.Rat).Mul(q, new(big.Rat).SetInt(scale))
	quo, rem := new(big.Int).QuoRem(x.Num(), x.Denom(), new(big.Int))
	if new(big.Int).Mul(rem, big.NewInt(2)).Cmp(x.Denom()) >= 0 {
		quo.Add(quo, big.NewInt(1))
	}
	if !quo.IsInt64() {
		return 0, errors.New("amount does not fit")
	}
	return quo.Int64(), nil
}

// Charge applies the rule to the usage.
func Charge(r *Rule, u *Usage) (*Bill, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	var p *big.Rat
	if r.Measure == Percentile {
		p, _ = dec(r.Percentile)
	}
	b := &Bill{RuleID: r.ID}
	var figure *big.Rat
	if r.Measure == Volume {
		var in, out, tot uint64 = u.InBytes, u.OutBytes, u.TotalBytes
		var n uint64
		switch r.Direction {
		case In:
			n = in
		case Out:
			n = out
		case Total:
			n = tot
		case Greater:
			n = max(in, out)
		}
		figure = new(big.Rat).SetFrac(new(big.Int).SetUint64(n), volUnits[r.Unit])
	} else {
		series := map[Direction][]float64{In: u.In, Out: u.Out, Total: u.Total}
		take := func(v []float64) (*big.Rat, error) {
			s, n, err := samples(v)
			if err != nil {
				return nil, err
			}
			if len(s) == 0 {
				return nil, errors.New("no measurement in the period")
			}
			b.Samples, b.Buckets = len(s), n
			return figureOf(r, s, p), nil
		}
		var f *big.Rat
		var err error
		if r.Direction == Greater {
			fi, e1 := take(u.In)
			fo, e2 := take(u.Out)
			if e1 != nil || e2 != nil {
				return nil, errors.Join(e1, e2)
			}
			f = fi
			if fo.Cmp(fi) > 0 {
				f = fo
			}
		} else {
			v := series[r.Direction]
			if v == nil {
				return nil, fmt.Errorf("usage has no %s series", r.Direction)
			}
			if f, err = take(v); err != nil {
				return nil, err
			}
		}
		figure = f.Quo(f, new(big.Rat).SetInt64(rateUnits[r.Unit]))
	}
	b.Figure = str(roundTo(figure, maxPlaces, Nearest))
	qty := roundTo(figure, r.Decimals, r.Round)
	b.Quantity = str(qty)
	billed := qty
	if r.Minimum != "" {
		m, _ := dec(r.Minimum)
		if m.Cmp(billed) > 0 {
			billed = m
		}
	}
	b.Billed = str(billed)
	if err := price(r, billed, b); err != nil {
		return nil, err
	}
	return b, nil
}

// price prices the billed quantity by the tiers.
func price(r *Rule, q *big.Rat, b *Bill) error {
	add := func(part *big.Rat, p string) error {
		pr, _ := dec(p)
		a, err := money(new(big.Rat).Mul(part, pr), r.Exponent)
		if err != nil {
			return err
		}
		if b.Amount > math.MaxInt64-a {
			return errors.New("amount does not fit")
		}
		b.Lines = append(b.Lines, Line{Quantity: str(part), Price: p, Amount: a})
		b.Amount += a
		return nil
	}
	if r.TierMode == Whole {
		for i, t := range r.Tiers {
			if i == len(r.Tiers)-1 {
				return add(q, t.Price)
			}
			if up, _ := dec(t.Upto); q.Cmp(up) <= 0 {
				return add(q, t.Price)
			}
		}
	}
	lo := new(big.Rat)
	for i, t := range r.Tiers {
		hi := q
		if i < len(r.Tiers)-1 {
			if up, _ := dec(t.Upto); up.Cmp(q) < 0 {
				hi = up
			}
		}
		if part := new(big.Rat).Sub(hi, lo); part.Sign() > 0 {
			if err := add(part, t.Price); err != nil {
				return err
			}
		}
		if hi.Cmp(q) >= 0 {
			break
		}
		lo = hi
	}
	if len(b.Lines) == 0 { // nothing billed: one line says so
		return add(new(big.Rat), r.Tiers[0].Price)
	}
	return nil
}
