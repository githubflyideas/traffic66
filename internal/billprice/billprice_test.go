package billprice

import (
	"math"
	"strings"
	"testing"
)

func mustParse(t *testing.T, f map[string]string) *Config {
	t.Helper()
	c, err := Parse(f)
	if err != nil {
		t.Fatalf("Parse(%v): %v", f, err)
	}
	if c == nil {
		t.Fatalf("Parse(%v): nil config", f)
	}
	return c
}

func TestParseDefaults(t *testing.T) {
	c := mustParse(t, map[string]string{"billing": "95", "commit": "300Mbps", "price": "3000/Mbps"})
	if c.Dir != "max" || c.Commit != 300e6 || c.Price != 3000 {
		t.Fatalf("95 defaults: %+v", c)
	}
	c = mustParse(t, map[string]string{"billing": "volume", "included": "1TB", "price": "10/GB"})
	if c.Dir != "sum" || c.Included != 1e12 {
		t.Fatalf("volume defaults: %+v", c)
	}
	c, err := Parse(map[string]string{"vip": "203.0.113.5"})
	if c != nil || err != nil {
		t.Fatalf("unpriced line: %v %v", c, err)
	}
}

func TestParseRefusals(t *testing.T) {
	for _, tc := range []struct {
		f    map[string]string
		want string
	}{
		{map[string]string{"billing": "95th", "price": "1/Mbps"}, "billing=95"},
		{map[string]string{"billing": "volume", "dir": "both", "price": "1/GB"}, "dir=sum"},
		{map[string]string{"billing": "volume", "dir": "inbound", "price": "1/GB"}, "dir=in"},
		{map[string]string{"billing": "volume", "price": "10"}, "price=10/GB"},
		{map[string]string{"billing": "95", "price": "10/GB"}, "price=10/Mbps"},
		{map[string]string{"billing": "95", "included": "1TB", "price": "1/Mbps"}, "commit="},
		{map[string]string{"billing": "volume", "commit": "300Mbps", "price": "1/GB"}, "included="},
		{map[string]string{"billing": "volume", "tiers": "50TB:8,10TB:10"}, "bands must rise"},
		{map[string]string{"billing": "volume", "tiers": "*:6,10TB:10"}, "comes last"},
		{map[string]string{"billing": "95", "tiers": "10TB:10"}, "not a rate"},
		{map[string]string{"billing": "volume", "tiers": "100Mbps:10"}, "not a volume"},
		{map[string]string{"price": "10/GB"}, "billing= is missing"},
		{map[string]string{"billing": "95"}, "needs a price"},
	} {
		_, err := Parse(tc.f)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Parse(%v): err %v, want mention of %q", tc.f, err, tc.want)
		}
	}
}

func TestCharge95(t *testing.T) {
	c := mustParse(t, map[string]string{"billing": "95", "commit": "300Mbps", "price": "3000/Mbps"})
	// 95th above the commit: commit at base, overage at the price
	ch := c.ChargeOf(Usage{Rate95: 412e6})
	if ch.Overage != 112 || ch.Amount != 412*3000 {
		t.Fatalf("above commit: %+v", ch)
	}
	// below the commit: the commit is paid whatever happens
	ch = c.ChargeOf(Usage{Rate95: 198e6})
	if ch.Overage != 0 || ch.Amount != 300*3000 {
		t.Fatalf("below commit: %+v", ch)
	}
}

func TestCharge95Tiers(t *testing.T) {
	c := mustParse(t, map[string]string{"billing": "95", "commit": "300Mbps",
		"tiers": "100Mbps:3000,*:2000"})
	// overage 150 Mbps: first 100 at 3000, next 50 at 2000;
	// commit at the first tier's price
	ch := c.ChargeOf(Usage{Rate95: 450e6})
	want := 300.0*3000 + 100*3000 + 50*2000
	if ch.Amount != want {
		t.Fatalf("tiered 95: amount %v, want %v", ch.Amount, want)
	}
}

func TestChargeVolumeDirections(t *testing.T) {
	u := Usage{InBytes: 2e12, OutBytes: 5e12, Bytes: 6.5e12}
	for dir, want := range map[string]uint64{
		"in": 2e12, "out": 5e12, "sum": 6.5e12, "max": 5e12,
	} {
		c := mustParse(t, map[string]string{"billing": "volume", "dir": dir, "price": "10/GB"})
		if got := c.BillableBytes(u); got != want {
			t.Errorf("dir=%s: billable %d, want %d", dir, got, want)
		}
	}
}

func TestChargeVolumeIncludedAndTiers(t *testing.T) {
	c := mustParse(t, map[string]string{"billing": "volume", "included": "1TB",
		"tiers": "10TB:10,50TB:8,*:6"})
	// 13 TB billable, 1 TB included: 12 TB of overage —
	// first 10 TB at 10/GB, next 2 TB at 8/GB
	ch := c.ChargeOf(Usage{Bytes: 13e12})
	want := 10000.0*10 + 2000*8
	if ch.Overage != 12000 || ch.Amount != want {
		t.Fatalf("tiered volume: %+v, want amount %v", ch, want)
	}
	// inside the allowance: nothing
	ch = c.ChargeOf(Usage{Bytes: 0.5e12})
	if ch.Amount != 0 || ch.Overage != 0 {
		t.Fatalf("inside allowance: %+v", ch)
	}
	// past the last band: 61 TB overage = 10@10 + 40@8 + 11@6 (TB)
	ch = c.ChargeOf(Usage{Bytes: 62e12})
	want = 10000.0*10 + 40000*8 + 11000*6
	if ch.Amount != want {
		t.Fatalf("past last band: amount %v, want %v", ch.Amount, want)
	}
}

// A known sample column: 100 five-minute samples whose max-direction
// rates are 1..100 Mbps. The top 5 are set aside; the 95th is 95.
func TestPercentile95Known(t *testing.T) {
	var samples []Sample
	for i := 1; i <= 100; i++ {
		// rate i Mbps over 300 s, all outbound: bytes = i*1e6*300/8
		samples = append(samples, Sample{At: int64(i) * 300000, Out: uint64(i) * 37500000})
	}
	rate, dropped := Percentile95(samples, "max", 300)
	if rate != 95e6 {
		t.Fatalf("95th: %v, want 95 Mbps", rate)
	}
	if len(dropped) != 5 || dropped[0].At != 96*300000 || dropped[4].At != 100*300000 {
		t.Fatalf("dropped: %v", dropped)
	}
}

// dir=max reads each sample's higher side; dir=sum counts inside once.
func TestSampleRateDirections(t *testing.T) {
	s := Sample{In: 300, Out: 600, Inside: 100}
	if got := s.Rate("max", 300); got != 16 { // 600 B over 300 s
		t.Fatalf("max rate %v", got)
	}
	if got := s.Rate("sum", 300); got != 800*8.0/300 {
		t.Fatalf("sum rate %v", got)
	}
	if got := s.Rate("in", 300); got != 8 {
		t.Fatalf("in rate %v", got)
	}
	// a sample whose in is the higher side wins under max
	s2 := Sample{In: 900, Out: 100}
	if got := s2.Rate("max", 300); math.Abs(got-24) > 1e-9 {
		t.Fatalf("max in-side rate %v", got)
	}
}
