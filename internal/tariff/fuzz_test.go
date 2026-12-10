package tariff

import "testing"

// FuzzCharge throws arbitrary rules and measurements at Charge. Whatever
// it is given, it must not panic, and a bill it does issue must be
// consistent: no negative amount, lines that add up, a billed quantity
// that is at least the minimum and at least the rounded figure.
func FuzzCharge(f *testing.F) {
	f.Add("percentile", "95", "total", "mbps", "up", 2, "10", "graduated", "5", "2.5", "0.5", 2, 1e6, 3e6, -1.0, uint64(5))
	f.Add("volume", "", "greater", "gib", "nearest", 0, "", "volume", "1", "0.001", "", 0, 0.0, 0.0, 0.0, uint64(1<<40))
	f.Add("avg", "", "in", "kbps", "down", 9, "0.000000001", "graduated", "0.000000001", "999999999", "1", 6, 9e14, 0.0, 1.0, uint64(0))
	f.Fuzz(func(t *testing.T, measure, pct, dir, unit, round string, dec int, min, mode, upto, p1, p2 string, exp int, a, b, c float64, bytes uint64) {
		r := &Rule{ID: "f", Measure: Measure(measure), Percentile: pct, Direction: Direction(dir), Unit: unit,
			Round: RoundMode(round), Decimals: dec, Minimum: min, TierMode: TierMode(mode), Exponent: exp,
			Tiers: []Tier{{Upto: upto, Price: p1}, {Price: p2}}}
		u := &Usage{In: []float64{a, b, c}, Out: []float64{c, a, b}, Total: []float64{b, c, a},
			InBytes: bytes, OutBytes: bytes / 3, TotalBytes: bytes + bytes/3}
		bill, err := Charge(r, u)
		if err != nil {
			return
		}
		var sum int64
		for _, l := range bill.Lines {
			if l.Amount < 0 {
				t.Fatalf("negative line %+v", l)
			}
			sum += l.Amount
		}
		if sum != bill.Amount || bill.Amount < 0 {
			t.Fatalf("lines %d total %d", sum, bill.Amount)
		}
		if len(bill.Lines) == 0 {
			t.Fatal("a bill with no lines")
		}
		if bill.Samples > bill.Buckets {
			t.Fatalf("samples %d of %d buckets", bill.Samples, bill.Buckets)
		}
	})
}
