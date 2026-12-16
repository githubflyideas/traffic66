package contract

import (
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/tariff"
)

// fakeSource answers with a constant rate per object, and sums them for a
// pool the way the store sums the traffic of several products.
type fakeSource struct {
	mbps     map[string]float64
	complete bool
	asked    [][]string
}

func (f *fakeSource) Usage(objs []string, from, to time.Time) (*Measured, error) {
	f.asked = append(f.asked, objs)
	var sum float64
	for _, o := range objs {
		sum += f.mbps[o]
	}
	n := int(to.Sub(from) / (5 * time.Minute))
	u := &tariff.Usage{Step: 300, In: make([]float64, n), Out: make([]float64, n), Total: make([]float64, n),
		TotalBytes: uint64(sum * 1e6 / 8 * to.Sub(from).Seconds())}
	for i := range u.Total {
		u.In[i], u.Total[i] = sum*1e6, sum*1e6
	}
	return &Measured{Usage: u, Complete: f.complete}, nil
}

func p95(tiers ...tariff.Tier) tariff.Rule {
	return tariff.Rule{ID: "r", Measure: tariff.Percentile, Percentile: "95", Direction: tariff.Total, Unit: "mbps",
		Round: tariff.Up, Decimals: 0, TierMode: tariff.Graduated, Tiers: tiers, Exponent: 2}
}

var (
	cust = &Customer{ID: "acme", Name: "Acme", Currency: "CNY", Exponent: 2}
	jan  = Period{time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)}
)

func contractWith(items ...Item) *Contract {
	return &Contract{ID: "k1", Customer: "acme", Name: "k", Start: "2025-12-01", Items: items}
}

func TestCommitmentWithOverage(t *testing.T) {
	// 1000 Mbit/s committed at 10 a Mbit/s, the rest at 6
	rule := p95(tariff.Tier{Upto: "1000", Price: "10"}, tariff.Tier{Price: "6"})
	rule.Minimum = "1000"
	k := contractWith(Item{ID: "bw", Name: "Bandwidth", Objects: []string{"web"}, Combine: Pool, Rule: rule})
	for _, c := range []struct {
		mbps float64
		want int64
	}{{800, 1000000}, {1200, 1000000 + 120000}} {
		inv, err := Compute(cust, k, jan, &fakeSource{mbps: map[string]float64{"web": c.mbps}, complete: true})
		if err != nil {
			t.Fatal(err)
		}
		if inv.Total != c.want || !inv.Complete {
			t.Errorf("%v Mbit/s: total %d complete %v, want %d", c.mbps, inv.Total, inv.Complete, c.want)
		}
	}
}

func TestPoolAndSeparate(t *testing.T) {
	rule := p95(tariff.Tier{Price: "2"})
	src := func() *fakeSource {
		return &fakeSource{mbps: map[string]float64{"a": 100, "b": 50}, complete: true}
	}
	s := src()
	inv, err := Compute(cust, contractWith(Item{ID: "i", Name: "N", Objects: []string{"a", "b"}, Combine: Pool, Rule: rule}), jan, s)
	if err != nil || inv.Total != 30000 || len(s.asked) != 1 {
		t.Fatalf("pool: %v total %d asks %d", err, inv.Total, len(s.asked))
	}
	s = src()
	inv, err = Compute(cust, contractWith(Item{ID: "i", Name: "N", Objects: []string{"a", "b"}, Combine: Separate, Rule: rule}), jan, s)
	if err != nil || inv.Total != 30000 || len(s.asked) != 2 || len(inv.Lines) != 2 {
		t.Fatalf("separate: %v total %d asks %d lines %d", err, inv.Total, len(s.asked), len(inv.Lines))
	}
	if !strings.Contains(inv.Lines[0].Description, "a") || !strings.Contains(inv.Lines[1].Description, "b") {
		t.Errorf("lines do not say which object: %+v", inv.Lines)
	}
}

func TestStartInsideTheCycle(t *testing.T) {
	rule := p95(tariff.Tier{Price: "1"})
	k := contractWith(Item{ID: "i", Name: "N", Objects: []string{"a"}, Combine: Pool, Rule: rule, Prorate: true})
	k.Start = "2026-01-16" // 16 of 31 days
	k.Fees = []Fee{
		{ID: "m", Name: "monthly", Amount: "310", Prorate: true},
		{ID: "o", Name: "set-up", Amount: "500", Once: true, Prorate: true},
		{ID: "n", Name: "flat", Amount: "10"},
	}
	src := &fakeSource{mbps: map[string]float64{"a": 100}, complete: true}
	inv, err := Compute(cust, k, jan, src)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Fraction != "0.516129" || !inv.ActiveFrom.Equal(time.Date(2026, 1, 16, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("fraction %s from %v", inv.Fraction, inv.ActiveFrom)
	}
	// usage 100 Mbit/s at 1: 10000 fen, scaled; monthly 31000 scaled to 16000; set-up whole; flat whole
	want := int64(5161) + 16000 + 50000 + 1000
	if inv.Total != want {
		t.Errorf("total %d, want %d (%+v)", inv.Total, want, inv.Lines)
	}
	// the next cycle: the whole of it, and no set-up fee
	feb := Period{jan.To, time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)}
	inv, err = Compute(cust, k, feb, src)
	if err != nil {
		t.Fatal(err)
	}
	for _, l := range inv.Lines {
		if l.Ref == "o" {
			t.Error("the set-up fee is billed again")
		}
	}
	if inv.Fraction != "1" || inv.Total != 10000+31000+1000 {
		t.Errorf("full cycle: fraction %s total %d", inv.Fraction, inv.Total)
	}
	// before the start, and after the end, there is nothing to bill
	k.Start, k.End = "2026-03-01", ""
	if _, err := Compute(cust, k, jan, src); err == nil {
		t.Error("a contract that has not started was billed")
	}
	k.Start, k.End = "2025-01-01", "2026-01-10"
	inv, err = Compute(cust, k, jan, src)
	if err != nil || inv.Fraction != "0.290323" {
		t.Errorf("ending inside the cycle: %v %v", err, inv)
	}
}

func TestAdjustmentsAndTax(t *testing.T) {
	c := *cust
	c.TaxRate = "0.06"
	k := contractWith()
	k.Fees = []Fee{{ID: "f", Name: "fee", Amount: "100"}}
	k.Adjust = []Adjust{{ID: "d", Name: "discount", Kind: "percent", Value: "-10"}, {ID: "c", Name: "credit", Kind: "amount", Value: "-5"}}
	inv, err := Compute(&c, k, jan, &fakeSource{complete: true})
	if err != nil {
		t.Fatal(err)
	}
	// 100.00 - 10.00 - 5.00 = 85.00; tax 5.10; total 90.10
	if inv.Subtotal != 10000 || inv.Adjusted != 8500 || inv.Tax != 510 || inv.Total != 9010 {
		t.Errorf("%+v", inv)
	}
	var sum int64
	for _, l := range inv.Lines {
		sum += l.Amount
	}
	if sum != inv.Total {
		t.Errorf("the lines add up to %d, the total is %d", sum, inv.Total)
	}
	k.Adjust = []Adjust{{ID: "d", Name: "too much", Kind: "amount", Value: "-500"}}
	if _, err := Compute(&c, k, jan, &fakeSource{complete: true}); err == nil {
		t.Error("an adjustment larger than the bill was accepted")
	}
}

func TestIncompleteMeasurementsAreSaid(t *testing.T) {
	k := contractWith(Item{ID: "i", Name: "N", Objects: []string{"a"}, Combine: Pool, Rule: p95(tariff.Tier{Price: "1"})})
	inv, err := Compute(cust, k, jan, &fakeSource{mbps: map[string]float64{"a": 10}, complete: false})
	if err != nil || inv.Complete || len(inv.Warnings) == 0 {
		t.Errorf("an invoice over partial measurements: %v %+v", err, inv)
	}
}

func TestOneObjectIsBilledOnce(t *testing.T) {
	cs := []*Customer{cust, {ID: "other", Name: "O", Exponent: 2}}
	item := func(o string) Item {
		return Item{ID: "i", Name: "N", Objects: []string{o}, Combine: Pool, Rule: p95(tariff.Tier{Price: "1"})}
	}
	a := contractWith(item("web"))
	a.End = "2026-06-01"
	b := &Contract{ID: "k2", Customer: "other", Name: "k", Start: "2026-05-15", Items: []Item{item("web")}}
	if err := CheckOverlap(cs, []*Contract{a, b}); err == nil || !strings.Contains(err.Error(), "web") {
		t.Errorf("one product in two contracts at once: %v", err)
	}
	b.Start = "2026-06-01" // starts the day the first ends
	if err := CheckOverlap(cs, []*Contract{a, b}); err != nil {
		t.Errorf("handing over on the end day: %v", err)
	}
	a.End, b.Start = "", "2030-01-01"
	if err := CheckOverlap(cs, []*Contract{a, b}); err == nil {
		t.Error("an open-ended contract and a later one")
	}
	b.Disabled = true
	if err := CheckOverlap(cs, []*Contract{a, b}); err != nil {
		t.Errorf("a disabled contract counted: %v", err)
	}
}

func TestValidation(t *testing.T) {
	good := func() *Contract {
		return contractWith(Item{ID: "i", Name: "N", Objects: []string{"web"}, Combine: Pool, Rule: p95(tariff.Tier{Price: "1"})})
	}
	has := func(o string) bool { return o == "web" }
	if err := good().Validate(cust, has); err != nil {
		t.Fatal(err)
	}
	for name, mut := range map[string]func(*Contract){
		"unknown product":   func(k *Contract) { k.Items[0].Objects = []string{"nope"} },
		"exponent mismatch": func(k *Contract) { k.Items[0].Rule.Exponent = 0 },
		"volume prorated": func(k *Contract) {
			k.Items[0].Rule = tariff.Rule{ID: "v", Measure: tariff.Volume, Direction: tariff.Total, Unit: "gb", Round: tariff.Up, TierMode: tariff.Graduated, Tiers: []tariff.Tier{{Price: "1"}}, Exponent: 2}
			k.Items[0].Prorate = true
		},
		"bad combine":       func(k *Contract) { k.Items[0].Combine = "both" },
		"duplicate id":      func(k *Contract) { k.Fees = []Fee{{ID: "i", Name: "x", Amount: "1"}} },
		"ends before start": func(k *Contract) { k.End = "2025-01-01" },
		"cycle day":         func(k *Contract) { k.CycleDay = 31 },
		"empty":             func(k *Contract) { k.Items = nil },
		"bad date":          func(k *Contract) { k.Start = "yesterday" },
		"bad adjust":        func(k *Contract) { k.Adjust = []Adjust{{ID: "a", Name: "x", Kind: "percent", Value: "ten"}} },
		"another customer":  func(k *Contract) { k.Customer = "other" },
		"duplicate object":  func(k *Contract) { k.Items[0].Objects = []string{"web", "web"} },
	} {
		k := good()
		mut(k)
		if err := k.Validate(cust, has); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestCycleDay(t *testing.T) {
	k := &Contract{CycleDay: 15}
	at := func(y int, m time.Month, d int) Period {
		return CycleOf(cust, k, time.Date(y, m, d, 12, 0, 0, 0, time.UTC))
	}
	if p := at(2026, 3, 20); !p.From.Equal(time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)) || !p.To.Equal(time.Date(2026, 4, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("%v", p)
	}
	if p := at(2026, 1, 3); !p.From.Equal(time.Date(2025, 12, 15, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("across the year: %v", p)
	}
	east := *cust
	east.ZoneSec = 8 * 3600
	k.CycleDay = 0
	p := CycleOf(&east, k, time.Date(2026, 1, 31, 20, 0, 0, 0, time.UTC)) // already February 1 in UTC+8
	if !p.From.Equal(time.Date(2026, 1, 31, 16, 0, 0, 0, time.UTC)) {
		t.Errorf("in the customer's zone: %v", p)
	}
}

// One product in two items is refused only when both would bill the same
// traffic; inbound and outbound apart, or a rate beside a volume, is a
// real contract. One saved before the rule bills with a warning.
func TestDoubleBilledItems(t *testing.T) {
	vol := tariff.Rule{ID: "v", Measure: tariff.Volume, Direction: tariff.Total, Unit: "gb", Round: tariff.Up,
		TierMode: tariff.Graduated, Tiers: []tariff.Tier{{Price: "1"}}, Exponent: 2}
	dir := func(d tariff.Direction) tariff.Rule { r := p95(tariff.Tier{Price: "1"}); r.Direction = d; return r }
	item := func(id string, r tariff.Rule) Item {
		return Item{ID: id, Name: "N", Objects: []string{"web"}, Combine: Pool, Rule: r}
	}
	has := func(string) bool { return true }
	for name, c := range map[string]struct {
		a, b tariff.Rule
		ok   bool
	}{
		"same rule twice": {dir(tariff.Total), dir(tariff.Total), false},
		"total and in":    {dir(tariff.Total), dir(tariff.In), false},
		"greater and out": {dir(tariff.Greater), dir(tariff.Out), false},
		"in and out":      {dir(tariff.In), dir(tariff.Out), true},
		"rate and volume": {dir(tariff.Total), vol, true},
		"volume twice":    {vol, vol, false},
	} {
		k := contractWith(item("a", c.a), item("b", c.b))
		if err := k.Validate(cust, has); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if dup := k.DoubleBilled(); (len(dup) == 0) != c.ok {
			t.Errorf("%s: %v", name, dup)
		}
	}
	k := contractWith(item("a", dir(tariff.Total)), item("b", dir(tariff.Total)))
	inv, err := Compute(cust, k, jan, &fakeSource{mbps: map[string]float64{"web": 10}, complete: true})
	if err != nil {
		t.Fatal(err)
	}
	if inv.Complete || len(inv.Warnings) == 0 || !strings.Contains(inv.Warnings[0], "web") {
		t.Errorf("a saved double-billing contract computed without a word: %+v", inv.Warnings)
	}
}
