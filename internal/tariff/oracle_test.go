package tariff

import (
	"encoding/json"
	"math/big"
	"os"
	"testing"
)

// TestAgainstOracle compares Charge with an independent implementation
// (Python, exact fractions, written from the rules and not from this code)
// on random rules and usages. The cases file is made by gen.py; set
// T66_TARIFF_CASES to its path.
func TestAgainstOracle(t *testing.T) {
	path := os.Getenv("T66_TARIFF_CASES")
	if path == "" {
		t.Skip("set T66_TARIFF_CASES to the file gen.py wrote")
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Rule  Rule `json:"rule"`
		Usage struct {
			In         []float64 `json:"in"`
			Out        []float64 `json:"out"`
			Total      []float64 `json:"total"`
			InBytes    uint64    `json:"in_bytes"`
			OutBytes   uint64    `json:"out_bytes"`
			TotalBytes uint64    `json:"total_bytes"`
		} `json:"usage"`
		Want struct {
			Amounts  []int64 `json:"amounts"`
			Total    int64   `json:"total"`
			Quantity string  `json:"quantity"`
			Billed   string  `json:"billed"`
		} `json:"want"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	same := func(got, want string) bool {
		g, ok1 := new(big.Rat).SetString(got)
		w, ok2 := new(big.Rat).SetString(want)
		return ok1 && ok2 && g.Cmp(w) == 0
	}
	bad := 0
	for i := range cases {
		c := &cases[i]
		u := &Usage{In: c.Usage.In, Out: c.Usage.Out, Total: c.Usage.Total,
			InBytes: c.Usage.InBytes, OutBytes: c.Usage.OutBytes, TotalBytes: c.Usage.TotalBytes}
		b, err := Charge(&c.Rule, u)
		if err != nil {
			t.Errorf("case %d: %v", i, err)
			bad++
		} else {
			var amts []int64
			for _, l := range b.Lines {
				amts = append(amts, l.Amount)
			}
			ok := b.Amount == c.Want.Total && len(amts) == len(c.Want.Amounts) &&
				same(b.Quantity, c.Want.Quantity) && same(b.Billed, c.Want.Billed)
			for j := range amts {
				ok = ok && j < len(c.Want.Amounts) && amts[j] == c.Want.Amounts[j]
			}
			if !ok {
				t.Errorf("case %d: got %v total %d q %s billed %s; want %v total %d q %s billed %s\nrule %+v",
					i, amts, b.Amount, b.Quantity, b.Billed, c.Want.Amounts, c.Want.Total, c.Want.Quantity, c.Want.Billed, c.Rule)
				bad++
			}
		}
		if bad >= 5 {
			t.Fatal("stopping after 5 differences")
		}
	}
	t.Logf("%d cases agree with the oracle", len(cases)-bad)
}
