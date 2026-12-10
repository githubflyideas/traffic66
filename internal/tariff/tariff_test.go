package tariff

import (
	"math"
	"strings"
	"testing"
)

// mbps makes a series of n buckets at the given rates in Mbps.
func mbps(v ...float64) []float64 {
	o := make([]float64, len(v))
	for i, x := range v {
		if x < 0 {
			o[i] = -1
		} else {
			o[i] = x * 1e6
		}
	}
	return o
}

func rule(m Measure, tiers ...Tier) *Rule {
	return &Rule{ID: "r", Measure: m, Percentile: "95", Direction: Total, Unit: "mbps",
		Round: Nearest, Decimals: 0, TierMode: Graduated, Tiers: tiers, Exponent: 2}
}

func flat(price string) []Tier { return []Tier{{Price: price}} }

func mustCharge(t *testing.T, r *Rule, u *Usage) *Bill {
	t.Helper()
	b, err := Charge(r, u)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// 20 buckets of 1..20 Mbps. Nearest rank 95th percentile: ceil(0.95·20) = 19,
// the 19th smallest = 19 Mbps. At 2.50 per Mbps: 47.50 = 4750 cents.
func TestPercentileFlat(t *testing.T) {
	var v []float64
	for i := 20; i >= 1; i-- { // unsorted on purpose
		v = append(v, float64(i))
	}
	b := mustCharge(t, rule(Percentile, flat("2.50")...), &Usage{Total: mbps(v...)})
	if b.Quantity != "19" || b.Amount != 4750 {
		t.Fatalf("got quantity %s amount %d, want 19 and 4750", b.Quantity, b.Amount)
	}
}

// The percentile is a parameter, and the rank is exact: 100 buckets, 90th
// percentile is the 90th smallest, 99th the 99th, 100th the largest.
func TestOtherPercentiles(t *testing.T) {
	var v []float64
	for i := 1; i <= 100; i++ {
		v = append(v, float64(i))
	}
	for p, want := range map[string]string{"90": "90", "99": "99", "100": "100", "50": "50", "99.9": "100", "0.5": "1"} {
		r := rule(Percentile, flat("1")...)
		r.Percentile = p
		b := mustCharge(t, r, &Usage{Total: mbps(v...)})
		if b.Quantity != want {
			t.Errorf("p%s = %s, want %s", p, b.Quantity, want)
		}
	}
}

// Buckets with no measurement are left out, not counted as zero: 1,2,3,4
// and four missing: average 2.5, not 1.25. 5 → 95th is the 4th of 4 = 4.
func TestMissingBucketsAreNotZero(t *testing.T) {
	u := &Usage{Total: mbps(1, -1, 2, -1, 3, -1, 4, -1)}
	r := rule(Average, flat("1")...)
	r.Decimals = 2
	b := mustCharge(t, r, u)
	if b.Quantity != "2.5" || b.Samples != 4 || b.Buckets != 8 {
		t.Fatalf("avg %s samples %d buckets %d", b.Quantity, b.Samples, b.Buckets)
	}
	if b := mustCharge(t, rule(Percentile, flat("1")...), u); b.Quantity != "4" {
		t.Fatalf("p95 %s, want 4", b.Quantity)
	}
}

func TestNoMeasurementIsAnError(t *testing.T) {
	if _, err := Charge(rule(Peak, flat("1")...), &Usage{Total: mbps(-1, -1)}); err == nil {
		t.Fatal("a period with no measurement must not be billed as zero")
	}
}

// 250 Mbps on tiers up to 100 at 3.00, up to 200 at 2.00, above at 1.00.
// Graduated: 100·3 + 100·2 + 50·1 = 550.00. Whole: all 250 at 1.00 = 250.00.
func TestTiers(t *testing.T) {
	tiers := []Tier{{Upto: "100", Price: "3"}, {Upto: "200", Price: "2"}, {Price: "1"}}
	u := &Usage{Total: mbps(250)}
	g := mustCharge(t, rule(Peak, tiers...), u)
	if g.Amount != 55000 || len(g.Lines) != 3 {
		t.Fatalf("graduated: %+v", g)
	}
	for i, want := range []int64{30000, 20000, 5000} {
		if g.Lines[i].Amount != want {
			t.Errorf("line %d = %d, want %d", i, g.Lines[i].Amount, want)
		}
	}
	r := rule(Peak, tiers...)
	r.TierMode = Whole
	if w := mustCharge(t, r, u); w.Amount != 25000 || len(w.Lines) != 1 {
		t.Fatalf("volume: %+v", w)
	}
	// exactly on a limit belongs to the lower tier
	r.TierMode = Whole
	if w := mustCharge(t, r, &Usage{Total: mbps(200)}); w.Amount != 40000 {
		t.Fatalf("on the limit: %d, want 40000 (200 at 2.00)", w.Amount)
	}
	// inside the first tier only one line
	if g := mustCharge(t, rule(Peak, tiers...), &Usage{Total: mbps(40)}); g.Amount != 12000 || len(g.Lines) != 1 {
		t.Fatalf("first tier: %+v", g)
	}
}

// A minimum of 300 Mbps: 120 used, 300 billed. Commit and overage is the
// same rule: 300 at the commit price, what is above at the overage price.
func TestMinimumAndOverage(t *testing.T) {
	tiers := []Tier{{Upto: "300", Price: "2"}, {Price: "5"}}
	r := rule(Peak, tiers...)
	r.Minimum = "300"
	b := mustCharge(t, r, &Usage{Total: mbps(120)})
	if b.Quantity != "120" || b.Billed != "300" || b.Amount != 60000 {
		t.Fatalf("under the commit: %+v", b)
	}
	// 350 used: 300·2 + 50·5 = 850.00
	if b := mustCharge(t, r, &Usage{Total: mbps(350)}); b.Amount != 85000 {
		t.Fatalf("over the commit: %d, want 85000", b.Amount)
	}
}

func TestDirections(t *testing.T) {
	u := &Usage{In: mbps(10, 20), Out: mbps(30, 5), Total: mbps(40, 25)}
	for d, want := range map[Direction]string{In: "20", Out: "30", Total: "40", Greater: "30"} {
		r := rule(Peak, flat("1")...)
		r.Direction = d
		if b := mustCharge(t, r, u); b.Quantity != want {
			t.Errorf("%s peak = %s, want %s", d, b.Quantity, want)
		}
	}
	// greater of in and out on the average: in 15, out 17.5
	r := rule(Average, flat("1")...)
	r.Direction, r.Decimals = Greater, 1
	if b := mustCharge(t, r, u); b.Quantity != "17.5" {
		t.Errorf("greater avg = %s, want 17.5", b.Quantity)
	}
	// a series the usage does not have is an error, not a zero bill
	if _, err := Charge(rule(Peak, flat("1")...), &Usage{In: mbps(1)}); err == nil {
		t.Error("total without a total series was billed")
	}
}

// 19.0004 Mbps to whole Mbps: up 20, nearest 19, down 19. 19.5 nearest is 20.
func TestRounding(t *testing.T) {
	for _, c := range []struct {
		mode RoundMode
		dec  int
		in   float64
		want string
	}{
		{Up, 0, 19.0004, "20"}, {Nearest, 0, 19.0004, "19"}, {Down, 0, 19.9, "19"},
		{Nearest, 0, 19.5, "20"}, {Up, 0, 19, "19"}, {Up, 2, 19.001, "19.01"},
		{Nearest, 2, 19.005, "19.01"}, {Down, 1, 19.99, "19.9"},
	} {
		r := rule(Peak, flat("1")...)
		r.Round, r.Decimals = c.mode, c.dec
		if b := mustCharge(t, r, &Usage{Total: []float64{c.in * 1e6}}); b.Quantity != c.want {
			t.Errorf("%s %d places of %v = %s, want %s", c.mode, c.dec, c.in, b.Quantity, c.want)
		}
	}
}

// Money is rounded half up per line, to the currency's smallest unit.
// 1 Mbps at 0.005 = 0.5 cent → 1; at 0.004 → 0; yen (exponent 0) 2.5 → 3.
func TestMoneyRounding(t *testing.T) {
	u := &Usage{Total: mbps(1)}
	for _, c := range []struct {
		price string
		exp   int
		want  int64
	}{{"0.005", 2, 1}, {"0.004", 2, 0}, {"0.015", 2, 2}, {"2.5", 0, 3}, {"2.4", 0, 2}, {"1.234567", 6, 1234567}} {
		r := rule(Peak, flat(c.price)...)
		r.Exponent = c.exp
		if b := mustCharge(t, r, u); b.Amount != c.want {
			t.Errorf("price %s exp %d: %d, want %d", c.price, c.exp, b.Amount, c.want)
		}
	}
}

// The lines a customer reads add up to the total, and the quantities of a
// graduated bill add up to the billed quantity, for any quantity.
func TestLinesAddUp(t *testing.T) {
	tiers := []Tier{{Upto: "1.5", Price: "0.333"}, {Upto: "7", Price: "0.0777"}, {Upto: "100", Price: "1.111"}, {Price: "0.9"}}
	for q := 0.0; q <= 400; q += 0.37 {
		r := rule(Peak, tiers...)
		r.Decimals = 3
		b := mustCharge(t, r, &Usage{Total: []float64{q * 1e6}})
		var sum int64
		for _, l := range b.Lines {
			sum += l.Amount
		}
		if sum != b.Amount {
			t.Fatalf("q=%v lines %d != total %d", q, sum, b.Amount)
		}
	}
}

// More traffic never costs less.
func TestMonotonic(t *testing.T) {
	tiers := []Tier{{Upto: "10", Price: "5"}, {Upto: "50", Price: "3"}, {Price: "1"}}
	var last int64 = -1
	for q := 0.0; q <= 200; q += 0.5 {
		b := mustCharge(t, rule(Peak, tiers...), &Usage{Total: []float64{q * 1e6}})
		if b.Amount < last {
			t.Fatalf("at %v the bill fell from %d to %d", q, last, b.Amount)
		}
		last = b.Amount
	}
}

// Volume: 1.5 TB = 1500 GB at 0.02 a GB = 30.00; in GiB the same bytes are
// 1396.9… GiB, rounded up to 1397.
func TestVolume(t *testing.T) {
	r := rule(Volume, flat("0.02")...)
	r.Unit = "gb"
	b := mustCharge(t, r, &Usage{TotalBytes: 1_500_000_000_000})
	if b.Quantity != "1500" || b.Amount != 3000 {
		t.Fatalf("%+v", b)
	}
	r.Unit, r.Round = "gib", Up
	if b := mustCharge(t, r, &Usage{TotalBytes: 1_500_000_000_000}); b.Quantity != "1397" {
		t.Fatalf("gib quantity %s, want 1397", b.Quantity)
	}
	r.Direction, r.Round, r.Unit = Greater, Nearest, "gb"
	if b := mustCharge(t, r, &Usage{InBytes: 3e9, OutBytes: 8e9}); b.Quantity != "8" {
		t.Fatalf("greater volume %s", b.Quantity)
	}
}

func TestValidate(t *testing.T) {
	bad := map[string]func(r *Rule){
		"no id":              func(r *Rule) { r.ID = "" },
		"bad measure":        func(r *Rule) { r.Measure = "x" },
		"percentile zero":    func(r *Rule) { r.Percentile = "0" },
		"percentile 101":     func(r *Rule) { r.Percentile = "101" },
		"percentile letters": func(r *Rule) { r.Percentile = "ninety" },
		"percentile sign":    func(r *Rule) { r.Percentile = "-5" },
		"percentile exp":     func(r *Rule) { r.Percentile = "1e2" },
		"bad direction":      func(r *Rule) { r.Direction = "up" },
		"volume unit":        func(r *Rule) { r.Unit = "gb" },
		"bad round":          func(r *Rule) { r.Round = "x" },
		"decimals":           func(r *Rule) { r.Decimals = 10 },
		"exponent":           func(r *Rule) { r.Exponent = 7 },
		"minimum":            func(r *Rule) { r.Minimum = "-1" },
		"tier mode":          func(r *Rule) { r.TierMode = "x" },
		"no tiers":           func(r *Rule) { r.Tiers = nil },
		"last bounded":       func(r *Rule) { r.Tiers = []Tier{{Upto: "10", Price: "1"}} },
		"unordered":          func(r *Rule) { r.Tiers = []Tier{{Upto: "10", Price: "1"}, {Upto: "5", Price: "1"}, {Price: "1"}} },
		"equal limits":       func(r *Rule) { r.Tiers = []Tier{{Upto: "10", Price: "1"}, {Upto: "10", Price: "1"}, {Price: "1"}} },
		"negative price":     func(r *Rule) { r.Tiers = []Tier{{Price: "-1"}} },
		"empty price":        func(r *Rule) { r.Tiers = []Tier{{Price: ""}} },
		"too many places":    func(r *Rule) { r.Tiers = []Tier{{Price: "0.1234567891"}} },
		"too long":           func(r *Rule) { r.Tiers = []Tier{{Price: strings.Repeat("9", 41)}} },
		"fraction slash":     func(r *Rule) { r.Tiers = []Tier{{Price: "1/3"}} },
		"dot only":           func(r *Rule) { r.Tiers = []Tier{{Price: "."}} },
		"trailing dot":       func(r *Rule) { r.Tiers = []Tier{{Price: "1."}} },
	}
	for name, mut := range bad {
		r := rule(Percentile, flat("1")...)
		mut(r)
		if r.Validate() == nil {
			t.Errorf("%s: accepted", name)
		}
		if _, err := Charge(r, &Usage{Total: mbps(1)}); err == nil {
			t.Errorf("%s: charged", name)
		}
	}
	if err := rule(Percentile, flat("1")...).Validate(); err != nil {
		t.Fatalf("a good rule was refused: %v", err)
	}
}

func TestBadMeasurements(t *testing.T) {
	for _, x := range []float64{math.NaN(), math.Inf(1), 2e15} {
		if _, err := Charge(rule(Peak, flat("1")...), &Usage{Total: []float64{1e6, x}}); err == nil {
			t.Errorf("%v accepted", x)
		}
	}
}

// An amount that cannot be written in an int64 is refused, never wrapped.
func TestOverflow(t *testing.T) {
	r := rule(Peak, flat("99999999999999999999999999999999999")...)
	r.Unit, r.Exponent = "kbps", 6
	if _, err := Charge(r, &Usage{Total: []float64{1e12}}); err == nil {
		t.Fatal("overflow was not refused")
	}
}

// The same rule on the same usage is the same bill, however often.
func TestDeterministic(t *testing.T) {
	r := rule(Percentile, Tier{Upto: "3", Price: "1.07"}, Tier{Price: "0.33"})
	u := &Usage{Total: mbps(1, 5, 2.2, 9.9, 7, 3, 4, 8, 6, 0.1, 5.5, 5.4)}
	a := mustCharge(t, r, u)
	for i := 0; i < 50; i++ {
		b := mustCharge(t, r, u)
		if b.Amount != a.Amount || b.Quantity != a.Quantity || len(b.Lines) != len(a.Lines) {
			t.Fatal("not repeatable")
		}
	}
}

// The usage is only read.
func TestUsageUntouched(t *testing.T) {
	v := mbps(5, 3, 9, 1)
	u := &Usage{Total: v}
	mustCharge(t, rule(Percentile, flat("1")...), u)
	for i, want := range []float64{5e6, 3e6, 9e6, 1e6} {
		if v[i] != want {
			t.Fatalf("series was changed: %v", v)
		}
	}
}

// Every line fits an int64 but their sum does not: refused, never wrapped.
func TestSumOverflow(t *testing.T) {
	r := rule(Peak, Tier{Upto: "1", Price: "5000000000000000000"}, Tier{Price: "5000000000000000000"})
	r.Unit, r.Exponent = "kbps", 0
	if b, err := Charge(r, &Usage{Total: []float64{2000}}); err == nil {
		t.Fatalf("a bill of %d (wrapped) was issued", b.Amount)
	}
	// one unit less on each side of the limit is fine
	if b, err := Charge(r, &Usage{Total: []float64{1000}}); err != nil || b.Amount != 5000000000000000000 {
		t.Fatalf("%v %+v", err, b)
	}
}
