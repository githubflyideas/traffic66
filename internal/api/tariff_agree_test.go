package api

import (
	"fmt"
	"math/rand/v2"
	"testing"

	"github.com/githubflyideas/traffic66/internal/tariff"
)

// The 95th percentile on a bill is the one the pages show: the same
// series gives the same number from percentile95 and from the tariff.
func TestTariffPercentileMatchesThePages(t *testing.T) {
	rng := rand.New(rand.NewPCG(5, 6))
	r := &tariff.Rule{ID: "p", Measure: tariff.Percentile, Percentile: "95", Direction: tariff.Total,
		Unit: "kbps", Round: tariff.Nearest, Decimals: 3, TierMode: tariff.Graduated,
		Tiers: []tariff.Tier{{Price: "1"}}, Exponent: 6}
	for i := 0; i < 3000; i++ {
		n := 1 + rng.IntN(1500)
		v := make([]float64, n)
		for j := range v {
			v[j] = float64(rng.IntN(5_000_000_000)) // whole bits/s, as the buckets are
		}
		page := percentile95(append([]float64(nil), v...))
		b, err := tariff.Charge(r, &tariff.Usage{Total: v})
		if err != nil {
			t.Fatal(err)
		}
		// the bill's quantity is in kbps with 3 places = whole bits/s
		want := float64(int64(page)) / 1000
		got := mustFloat(t, b.Quantity)
		if got != want {
			t.Fatalf("n=%d: page %v bit/s, bill %s kbit/s", n, page, b.Quantity)
		}
	}
}

func mustFloat(t *testing.T, s string) float64 {
	t.Helper()
	var f float64
	if _, err := fmt.Sscan(s, &f); err != nil {
		t.Fatal(err)
	}
	return f
}
