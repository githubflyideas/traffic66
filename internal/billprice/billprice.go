// Package billprice is the pricing model of a billing object: how its
// traffic becomes an amount. Two methods, the industry's two:
//
//   - 95: the 95th-percentile rate of 5-minute samples, a commit floor,
//     and the part above the commit billed per Mbps;
//   - volume: total bytes with an included allowance, the part above
//     it billed per GB.
//
// Either takes a direction: in, out, sum (in + out, inside traffic
// counted once) or max. For the 95th percentile max is the mainstream
// reading — each sample counts the higher of in and out, and the
// percentile is taken over that column — and it is the default. For
// volume the default is sum, the figure the billing page has always
// shown.
//
// Prices may be tiered: bands of the billable quantity above the
// commit or the allowance, each band at its own price. The commit
// itself is billed at the base price.
//
// The configuration is written on the object's inventory line:
//
//	billing=95 commit=300Mbps price=3000/Mbps dir=max
//	billing=volume included=1TB price=10/GB dir=sum
//	tiers=10TB:10,50TB:8,*:6        (volume: bands of the overage, in GB)
//	tiers=100Mbps:3000,*:2000       (95: bands of the overage, in Mbps)
//
// An object with no billing fields is not priced: its volume and its
// 95th percentile are shown, its amount is not guessed.
package billprice

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// Tier is one price band of the billable quantity above the commit or
// the included allowance. UpTo is in GB for volume and in Mbps for the
// 95th percentile; the last band may be open (Last).
type Tier struct {
	UpTo  float64 `json:"up_to,omitempty"`
	Last  bool    `json:"last,omitempty"`
	Price float64 `json:"price"`
}

// Config is one object's pricing, as written on its inventory line.
type Config struct {
	Method   string  `json:"method"` // "95" or "volume"
	Dir      string  `json:"dir"`    // "in", "out", "sum" or "max"
	Commit   float64 `json:"commit_bps,omitempty"`
	Included uint64  `json:"included_bytes,omitempty"`
	Price    float64 `json:"price,omitempty"` // per Mbps (95) or per GB (volume)
	Tiers    []Tier  `json:"tiers,omitempty"`
}

// BasePrice is the price of the commit itself: price= when written,
// else the first tier's price.
func (c *Config) BasePrice() float64 {
	if c.Price > 0 {
		return c.Price
	}
	if len(c.Tiers) > 0 {
		return c.Tiers[0].Price
	}
	return 0
}

// PriceText writes the pricing the way the inventory line does, for
// exports and the page: "3000/Mbps", "10/GB", or the tiers.
func (c *Config) PriceText() string {
	unit := "/GB"
	if c.Method == "95" {
		unit = "/Mbps"
	}
	if len(c.Tiers) > 0 {
		parts := make([]string, len(c.Tiers))
		for i, t := range c.Tiers {
			up := "*"
			if !t.Last {
				if c.Method == "95" {
					up = num(t.UpTo) + "Mbps"
				} else {
					up = num(t.UpTo) + "GB"
				}
			}
			parts[i] = up + ":" + num(t.Price)
		}
		return "tiers=" + strings.Join(parts, ",") + unit
	}
	return num(c.Price) + unit
}

func num(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// Fields are the inventory keys this package reads.
var Fields = map[string]bool{
	"billing": true, "commit": true, "included": true,
	"price": true, "dir": true, "tiers": true,
}

// Parse reads the billing fields of one inventory line. It reports
// whether any billing field was present at all; a line with none is
// unpriced, which is a choice, not an error. A field that cannot mean
// anything is refused plainly; a near spelling is refused with the
// spelling that works, never silently reinterpreted.
func Parse(f map[string]string) (*Config, error) {
	present := false
	for k := range f {
		if Fields[k] {
			present = true
		}
	}
	if !present {
		return nil, nil
	}
	c := &Config{}
	switch m := strings.ToLower(f["billing"]); m {
	case "95":
		c.Method, c.Dir = "95", "max"
	case "volume":
		c.Method, c.Dir = "volume", "sum"
	case "":
		return nil, fmt.Errorf("billing= is missing: write billing=95 or billing=volume")
	case "95th", "p95", "percentile":
		return nil, fmt.Errorf("billing=%s is not a method; did you mean billing=95?", m)
	case "vol", "total", "transfer":
		return nil, fmt.Errorf("billing=%s is not a method; did you mean billing=volume?", m)
	default:
		return nil, fmt.Errorf("billing=%s is not a method: write billing=95 or billing=volume", m)
	}
	if d := strings.ToLower(f["dir"]); d != "" {
		switch d {
		case "in", "out", "sum", "max":
			c.Dir = d
		case "both", "total":
			return nil, fmt.Errorf("dir=%s is ambiguous; did you mean dir=sum (in + out) or dir=max (the higher of the two)?", d)
		case "inbound":
			return nil, fmt.Errorf("dir=%s; did you mean dir=in?", d)
		case "outbound":
			return nil, fmt.Errorf("dir=%s; did you mean dir=out?", d)
		default:
			return nil, fmt.Errorf("dir=%s is not a direction: write dir=in, dir=out, dir=sum or dir=max", d)
		}
	}
	if err := c.parseAmounts(f); err != nil {
		return nil, err
	}
	if c.Price == 0 && len(c.Tiers) == 0 {
		if c.Method == "95" {
			return nil, fmt.Errorf("billing=95 needs a price: write price=3000/Mbps or tiers=100Mbps:3000,*:2000")
		}
		return nil, fmt.Errorf("billing=volume needs a price: write price=10/GB or tiers=10TB:10,*:6")
	}
	return c, nil
}

func (c *Config) parseAmounts(f map[string]string) error {
	if v := f["commit"]; v != "" {
		if c.Method != "95" {
			return fmt.Errorf("commit= belongs to billing=95; volume takes included=")
		}
		bps, err := ParseRate(v)
		if err != nil {
			return fmt.Errorf("commit=%s: %v", v, err)
		}
		c.Commit = bps
	}
	if v := f["included"]; v != "" {
		if c.Method != "volume" {
			return fmt.Errorf("included= belongs to billing=volume; the 95th percentile takes commit=")
		}
		n, err := ParseBytes(v)
		if err != nil {
			return fmt.Errorf("included=%s: %v", v, err)
		}
		c.Included = n
	}
	if v := f["price"]; v != "" {
		p, err := c.parsePrice(v)
		if err != nil {
			return err
		}
		c.Price = p
	}
	if v := f["tiers"]; v != "" {
		tiers, err := c.parseTiers(v)
		if err != nil {
			return err
		}
		c.Tiers = tiers
	}
	return nil
}

// parsePrice reads price=<amount>/<unit>. The unit must be the
// method's own; a bare number is refused with the unit it needs.
func (c *Config) parsePrice(v string) (float64, error) {
	amt, unit, ok := strings.Cut(v, "/")
	want := "GB"
	if c.Method == "95" {
		want = "Mbps"
	}
	if !ok {
		return 0, fmt.Errorf("price=%s has no unit; did you mean price=%s/%s?", v, v, want)
	}
	if !strings.EqualFold(unit, want) {
		return 0, fmt.Errorf("price=%s: billing=%s is priced per %s; did you mean price=%s/%s?",
			v, c.Method, want, amt, want)
	}
	p, err := parseAmount(amt)
	if err != nil {
		return 0, fmt.Errorf("price=%s: %v", v, err)
	}
	return p, nil
}

func parseAmount(v string) (float64, error) {
	x, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(x) || math.IsInf(x, 0) || x <= 0 {
		return 0, fmt.Errorf("not a positive amount")
	}
	return x, nil
}

// parseTiers reads tiers=<band>:<price>[,<band>:<price>...]. A band is
// the top of its slice of the overage — 10TB, 500GB for volume;
// 100Mbps, 1Gbps for the 95th — and the last band may be * for
// everything above. Bands must rise; a band written in the other
// method's unit is refused with the unit it needs.
func (c *Config) parseTiers(v string) ([]Tier, error) {
	var tiers []Tier
	prev := 0.0
	parts := strings.Split(v, ",")
	for i, part := range parts {
		band, price, ok := strings.Cut(part, ":")
		if !ok || band == "" || price == "" {
			return nil, fmt.Errorf("tiers=%s: write bands as tiers=10TB:10,50TB:8,*:6", v)
		}
		p, err := parseAmount(price)
		if err != nil {
			return nil, fmt.Errorf("tiers=%s: %v", v, err)
		}
		t := Tier{Price: p}
		if band == "*" {
			if i != len(parts)-1 {
				return nil, fmt.Errorf("tiers=%s: the * band takes everything above it, so it comes last", v)
			}
			t.Last = true
		} else {
			up, err := c.parseBand(band)
			if err != nil {
				return nil, fmt.Errorf("tiers=%s: %v", v, err)
			}
			if up <= prev {
				return nil, fmt.Errorf("tiers=%s: bands must rise; %s does not pass the band before it", v, band)
			}
			prev, t.UpTo = up, up
		}
		tiers = append(tiers, t)
	}
	if len(tiers) == 0 {
		return nil, fmt.Errorf("tiers=%s: no bands", v)
	}
	return tiers, nil
}

// parseBand reads one band top in the method's unit, returned in GB
// (volume) or Mbps (95).
func (c *Config) parseBand(band string) (float64, error) {
	if c.Method == "95" {
		bps, err := ParseRate(band)
		if err != nil {
			return 0, fmt.Errorf("band %s is not a rate; write bands like 100Mbps or 1Gbps, or *", band)
		}
		return bps / 1e6, nil
	}
	n, err := ParseBytes(band)
	if err != nil {
		return 0, fmt.Errorf("band %s is not a volume; write bands like 10TB or 500GB, or *", band)
	}
	return float64(n) / 1e9, nil
}

// ParseRate reads a rate: 300Mbps, 1Gbps, 500k, 300M, or plain bits
// per second. Decimal, as the page counts.
func ParseRate(v string) (float64, error) {
	s := v
	mul := 1.0
	for _, u := range []struct {
		suffix string
		mul    float64
	}{
		{"gbps", 1e9}, {"mbps", 1e6}, {"kbps", 1e3},
		{"g", 1e9}, {"m", 1e6}, {"k", 1e3}, {"bps", 1},
	} {
		if strings.HasSuffix(strings.ToLower(s), u.suffix) {
			mul, s = u.mul, s[:len(s)-len(u.suffix)]
			break
		}
	}
	x, err := parseAmount(s)
	if err != nil || x*mul > 1e13 {
		return 0, fmt.Errorf("not a rate; write it like 300Mbps or 1Gbps")
	}
	return x * mul, nil
}

// ParseBytes reads a volume: 1TB, 500GB, 100MB, or plain bytes.
// Decimal, as the page counts: GB is 10^9 bytes.
func ParseBytes(v string) (uint64, error) {
	s := v
	mul := 1.0
	for _, u := range []struct {
		suffix string
		mul    float64
	}{
		{"tb", 1e12}, {"gb", 1e9}, {"mb", 1e6}, {"kb", 1e3},
		{"t", 1e12}, {"g", 1e9}, {"m", 1e6}, {"k", 1e3}, {"b", 1},
	} {
		if strings.HasSuffix(strings.ToLower(s), u.suffix) {
			mul, s = u.mul, s[:len(s)-len(u.suffix)]
			break
		}
	}
	x, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(x) || math.IsInf(x, 0) || x < 0 || x*mul > 9e18 {
		return 0, fmt.Errorf("not a volume; write it like 1TB or 500GB")
	}
	return uint64(math.Round(x * mul)), nil
}

// Usage is what one window counted, in the figures both methods read.
type Usage struct {
	InBytes  uint64
	OutBytes uint64
	Bytes    uint64  // in + out, inside traffic counted once
	Rate95   float64 // bits per second, by the config's direction
}

// Charge is the priced result of one window.
type Charge struct {
	Method string `json:"method"`
	Dir    string `json:"dir"`
	// Billable is the quantity the price was applied to beyond the
	// commit or allowance: Mbps of overage (95) or GB (volume).
	Overage float64 `json:"overage"`
	Amount  float64 `json:"amount"`
	// Rate95 and Commit echo the 95th figures; BillableBytes the
	// volume figure by direction, before the allowance.
	Rate95        float64 `json:"rate95_bps,omitempty"`
	Commit        float64 `json:"commit_bps,omitempty"`
	BillableBytes uint64  `json:"billable_bytes,omitempty"`
	Included      uint64  `json:"included_bytes,omitempty"`
	PriceText     string  `json:"price_text"`
}

// BillableBytes is the volume figure by direction.
func (c *Config) BillableBytes(u Usage) uint64 {
	switch c.Dir {
	case "in":
		return u.InBytes
	case "out":
		return u.OutBytes
	case "max":
		return max(u.InBytes, u.OutBytes)
	default: // sum
		return u.Bytes
	}
}

// tiered prices qty (GB or Mbps of overage) through the bands; with
// no tiers the flat price applies.
func (c *Config) tiered(qty float64) float64 {
	if len(c.Tiers) == 0 {
		return qty * c.Price
	}
	amount, prev := 0.0, 0.0
	for _, t := range c.Tiers {
		if qty <= prev {
			break
		}
		top := qty
		if !t.Last && t.UpTo < top {
			top = t.UpTo
		}
		amount += (top - prev) * t.Price
		prev = top
	}
	return amount
}

// ChargeOf prices one window's usage.
func (c *Config) ChargeOf(u Usage) Charge {
	ch := Charge{Method: c.Method, Dir: c.Dir, PriceText: c.PriceText()}
	if c.Method == "95" {
		ch.Rate95, ch.Commit = u.Rate95, c.Commit
		over := math.Max(0, u.Rate95-c.Commit) / 1e6 // Mbps
		ch.Overage = over
		ch.Amount = c.Commit/1e6*c.BasePrice() + c.tiered(over)
		return ch
	}
	billable := c.BillableBytes(u)
	ch.BillableBytes, ch.Included = billable, c.Included
	over := 0.0
	if billable > c.Included {
		over = float64(billable-c.Included) / 1e9 // GB
	}
	ch.Overage = over
	ch.Amount = c.tiered(over)
	return ch
}

// Sample is one 5-minute bucket of a billing object.
type Sample struct {
	At     int64 // bucket start, unix milliseconds
	In     uint64
	Out    uint64
	Inside uint64
}

// Rate is the sample's rate by direction, bits per second over the
// bucket width. Inside traffic sits in both In and Out; sum counts
// it once, max reads each side as it stands.
func (s Sample) Rate(dir string, secs float64) float64 {
	in, out := float64(s.In), float64(s.Out)
	var b float64
	switch dir {
	case "in":
		b = in
	case "out":
		b = out
	case "max":
		b = math.Max(in, out)
	default: // sum
		b = in + out - float64(s.Inside)
	}
	if b < 0 {
		b = 0
	}
	return b * 8 / secs
}

// Percentile95 is the billing percentile of the samples: sorted by
// rate, the highest 5% of the samples are set aside — the burst the
// method forgives — and the next one down is the figure. It also
// returns the set-aside samples (newest last), so the page can say
// which periods were forgiven. Nearest-rank, the same reading the
// hourly figure has always used.
func Percentile95(samples []Sample, dir string, secs float64) (float64, []Sample) {
	if len(samples) == 0 {
		return 0, nil
	}
	sorted := append([]Sample(nil), samples...)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].Rate(dir, secs) < sorted[j].Rate(dir, secs)
	})
	k := int(math.Ceil(0.95*float64(len(sorted)))) - 1
	if k < 0 {
		k = 0
	}
	dropped := append([]Sample(nil), sorted[k+1:]...)
	sort.Slice(dropped, func(i, j int) bool { return dropped[i].At < dropped[j].At })
	return sorted[k].Rate(dir, secs), dropped
}
