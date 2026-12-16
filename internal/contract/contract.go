// Package contract is what an operator bills a customer for: who the
// customer is, what the contract says for which period, and the invoice
// that comes out of it.
//
// It is built on three things that already exist. An object a contract
// bills is a product of the inventory (a named set of VIPs and networks;
// an address belongs to one product, so no traffic is counted into two
// bills). How a measured figure becomes money is a tariff.Rule (measure,
// direction, percentile, rounding, tiers, minimum). And the measurements
// come from the billing summaries of the store, through the Source
// interface, so this package has no database, no files and no clock: the
// same contract on the same measurements gives the same invoice.
//
// What the contract adds is the arrangement around a rule:
//
//   - an Item bills one or more objects with one rule, pooled (their
//     traffic summed, then the figure taken once) or separately (a figure
//     and a line for each object);
//   - a Fee is a fixed charge, monthly or once;
//   - an Adjust is a discount or a surcharge, by percentage or by amount;
//   - the customer's tax rate is applied once, last;
//   - a contract that starts or ends inside a cycle is measured over the
//     days it was in force, and its items and monthly fees can be
//     prorated by those days.
//
// A commitment with an overage price needs no extra concept: it is a
// rule with a minimum quantity and graduated tiers.
package contract

import (
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/tariff"
)

// Limits that keep a malformed document from costing anything.
const (
	MaxItems   = 32
	MaxObjects = 64 // objects in one item
	MaxFees    = 32
	MaxAdjust  = 32
	maxName    = 128
)

var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// Customer is who is billed.
type Customer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Currency string `json:"currency"`           // ISO 4217, for the invoice's header
	Exponent int    `json:"exponent"`           // decimal places of the smallest unit: 2 for dollars and yuan
	TaxRate  string `json:"tax_rate,omitempty"` // a decimal fraction, "0.06"; "" for none
	ZoneSec  int    `json:"tz_seconds"`         // the zone cycles and days are cut in
	Note     string `json:"note,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// Combine says how an item's objects are measured together.
type Combine string

const (
	// Pool sums the objects' traffic, bucket by bucket, and takes the
	// figure once: a customer buying one pool of bandwidth.
	Pool Combine = "pool"
	// Separate takes a figure for each object and bills each on its own
	// line: a customer buying each service by itself.
	Separate Combine = "separate"
)

// Item bills objects by a rule.
type Item struct {
	ID      string      `json:"id"`
	Name    string      `json:"name"`
	Objects []string    `json:"objects"`
	Combine Combine     `json:"combine"`
	Rule    tariff.Rule `json:"rule"`
	// Prorate scales the item's lines by the part of the cycle the
	// contract was in force. Not for a volume rule: what was used was
	// used, whatever part of the month it was in.
	Prorate bool `json:"prorate,omitempty"`
}

// Fee is a fixed charge.
type Fee struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Amount string `json:"amount"` // major unit, a decimal string
	// Once bills it in the first cycle of the contract only (a set-up
	// fee); otherwise it is billed every cycle.
	Once    bool `json:"once,omitempty"`
	Prorate bool `json:"prorate,omitempty"`
}

// Adjust is a discount or a surcharge on the subtotal of the items and
// fees, before tax. A negative value is a discount.
type Adjust struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Kind  string `json:"kind"`  // "percent" or "amount"
	Value string `json:"value"` // "-10" is ten percent off; for an amount, in the major unit
}

// Contract is what is agreed for one customer over a time.
type Contract struct {
	ID       string `json:"id"`
	Customer string `json:"customer"`
	Name     string `json:"name"`
	// Start is the first day billed and End the first day not billed
	// ("" for no end), as dates in the customer's zone.
	Start string `json:"start"`
	End   string `json:"end,omitempty"`
	// CycleDay is the day of the month a cycle starts, 1 to 28; 0 means 1.
	CycleDay int      `json:"cycle_day,omitempty"`
	Items    []Item   `json:"items"`
	Fees     []Fee    `json:"fees,omitempty"`
	Adjust   []Adjust `json:"adjust,omitempty"`
	Disabled bool     `json:"disabled,omitempty"`
}

func validID(s string) bool { return idPattern.MatchString(s) }

func validText(s string) bool {
	return s != "" && len(s) <= maxName && !strings.ContainsAny(s, "\x00\r\n")
}

func parseDate(s string, zone int) (time.Time, error) {
	t, err := time.ParseInLocation("2006-01-02", s, time.FixedZone("", zone))
	if err != nil {
		return time.Time{}, fmt.Errorf("%q is not a date (YYYY-MM-DD)", s)
	}
	return t.UTC(), nil
}

// Validate says whether the customer's data can be used.
func (c *Customer) Validate() error {
	switch {
	case !validID(c.ID):
		return fmt.Errorf("customer id %q: letters, digits, . _ - only", c.ID)
	case !validText(c.Name):
		return errors.New("customer name is empty or too long")
	case c.Exponent < 0 || c.Exponent > 4:
		return errors.New("exponent must be 0 to 4")
	case c.ZoneSec < -14*3600 || c.ZoneSec > 14*3600:
		return errors.New("time zone out of range")
	}
	if c.TaxRate != "" {
		r, err := tariff.Decimal(c.TaxRate)
		if err != nil || r.Cmp(big.NewRat(1, 1)) > 0 {
			return fmt.Errorf("tax rate %q: a decimal fraction up to 1", c.TaxRate)
		}
	}
	return nil
}

// Validate says whether the contract can be billed to customer c,
// against the objects the inventory has.
func (k *Contract) Validate(c *Customer, hasObject func(string) bool) error {
	if !validID(k.ID) {
		return fmt.Errorf("contract id %q: letters, digits, . _ - only", k.ID)
	}
	if k.Customer != c.ID {
		return errors.New("the contract names another customer")
	}
	if !validText(k.Name) {
		return errors.New("contract name is empty or too long")
	}
	start, err := parseDate(k.Start, c.ZoneSec)
	if err != nil {
		return fmt.Errorf("start: %w", err)
	}
	if k.End != "" {
		end, err := parseDate(k.End, c.ZoneSec)
		if err != nil {
			return fmt.Errorf("end: %w", err)
		}
		if !end.After(start) {
			return errors.New("the contract ends before it starts")
		}
	}
	if k.CycleDay < 0 || k.CycleDay > 28 {
		return errors.New("cycle day must be 1 to 28")
	}
	if len(k.Items) == 0 && len(k.Fees) == 0 {
		return errors.New("a contract bills nothing")
	}
	if len(k.Items) > MaxItems || len(k.Fees) > MaxFees || len(k.Adjust) > MaxAdjust {
		return errors.New("too many items, fees or adjustments")
	}
	seen := map[string]bool{}
	use := func(id string) error {
		if !validID(id) {
			return fmt.Errorf("id %q: letters, digits, . _ - only", id)
		}
		if seen[id] {
			return fmt.Errorf("id %q is used twice in the contract", id)
		}
		seen[id] = true
		return nil
	}
	for i := range k.Items {
		it := &k.Items[i]
		if err := use(it.ID); err != nil {
			return err
		}
		if !validText(it.Name) {
			return fmt.Errorf("item %s: name is empty or too long", it.ID)
		}
		if len(it.Objects) == 0 || len(it.Objects) > MaxObjects {
			return fmt.Errorf("item %s: 1 to %d objects", it.ID, MaxObjects)
		}
		dup := map[string]bool{}
		for _, o := range it.Objects {
			if dup[o] {
				return fmt.Errorf("item %s: object %q twice", it.ID, o)
			}
			dup[o] = true
			if hasObject != nil && !hasObject(o) {
				return fmt.Errorf("item %s: no product %q in the inventory", it.ID, o)
			}
		}
		if it.Combine != Pool && it.Combine != Separate {
			return fmt.Errorf("item %s: combine is pool or separate", it.ID)
		}
		if err := it.Rule.Validate(); err != nil {
			return fmt.Errorf("item %s: %w", it.ID, err)
		}
		if it.Rule.Exponent != c.Exponent {
			return fmt.Errorf("item %s: the rule's exponent is %d, the customer's currency has %d", it.ID, it.Rule.Exponent, c.Exponent)
		}
		if it.Prorate && it.Rule.Measure == tariff.Volume {
			return fmt.Errorf("item %s: a volume is not prorated", it.ID)
		}
	}
	for i := range k.Fees {
		f := &k.Fees[i]
		if err := use(f.ID); err != nil {
			return err
		}
		if !validText(f.Name) {
			return fmt.Errorf("fee %s: name is empty or too long", f.ID)
		}
		if _, err := tariff.Decimal(f.Amount); err != nil {
			return fmt.Errorf("fee %s: %w", f.ID, err)
		}
	}
	for i := range k.Adjust {
		a := &k.Adjust[i]
		if err := use(a.ID); err != nil {
			return err
		}
		if !validText(a.Name) {
			return fmt.Errorf("adjustment %s: name is empty or too long", a.ID)
		}
		if a.Kind != "percent" && a.Kind != "amount" {
			return fmt.Errorf("adjustment %s: kind is percent or amount", a.ID)
		}
		if _, err := signedDecimal(a.Value); err != nil {
			return fmt.Errorf("adjustment %s: %w", a.ID, err)
		}
	}
	return nil
}

// signedDecimal reads a decimal with an optional leading minus.
func signedDecimal(s string) (*big.Rat, error) {
	neg := strings.HasPrefix(s, "-")
	r, err := tariff.Decimal(strings.TrimPrefix(s, "-"))
	if err != nil {
		return nil, err
	}
	if neg {
		r.Neg(r)
	}
	return r, nil
}

// span is the interval [from, to) the contract is in force, with the
// customer's zone; to is the zero time for no end.
func (k *Contract) span(zone int) (from, to time.Time, err error) {
	if from, err = parseDate(k.Start, zone); err != nil {
		return
	}
	if k.End != "" {
		to, err = parseDate(k.End, zone)
	}
	return
}

// CheckOverlap refuses a set of contracts in which one object is billed
// by two contracts at the same time, whoever the customers are: it would
// be counted into both bills. Disabled contracts are left out.
func CheckOverlap(cs []*Customer, ks []*Contract) error {
	zone := map[string]int{}
	for _, c := range cs {
		zone[c.ID] = c.ZoneSec
	}
	type use struct {
		k        *Contract
		from, to time.Time
	}
	by := map[string][]use{}
	for _, k := range ks {
		if k.Disabled {
			continue
		}
		from, to, err := k.span(zone[k.Customer])
		if err != nil {
			return fmt.Errorf("contract %s: %w", k.ID, err)
		}
		seen := map[string]bool{}
		for _, it := range k.Items {
			for _, o := range it.Objects {
				if !seen[o] {
					seen[o] = true
					by[o] = append(by[o], use{k, from, to})
				}
			}
		}
	}
	objs := make([]string, 0, len(by))
	for o := range by {
		objs = append(objs, o)
	}
	sort.Strings(objs)
	for _, o := range objs {
		us := by[o]
		for i := range us {
			for j := i + 1; j < len(us); j++ {
				a, b := us[i], us[j]
				if overlaps(a.from, a.to, b.from, b.to) {
					return fmt.Errorf("%q is billed by contracts %s and %s at the same time", o, a.k.ID, b.k.ID)
				}
			}
		}
	}
	return nil
}

// overlaps reports whether [f1,t1) and [f2,t2) share time; a zero end is
// no end.
func overlaps(f1, t1, f2, t2 time.Time) bool {
	return (t2.IsZero() || f1.Before(t2)) && (t1.IsZero() || f2.Before(t1))
}

// DoubleBilled lists the objects two items of the contract would bill
// for the same traffic: the same kind of measure (a rate, or a volume)
// over directions that overlap. In and out are apart, so one item may
// bill a product's inbound and another its outbound; a rate and a
// volume are apart, so a committed bandwidth and a volume charge may
// sit on one product. Anything else would count the bytes twice.
func (k *Contract) DoubleBilled() []string {
	var out []string
	for i := range k.Items {
		for j := i + 1; j < len(k.Items); j++ {
			a, b := &k.Items[i], &k.Items[j]
			if (a.Rule.Measure == tariff.Volume) != (b.Rule.Measure == tariff.Volume) {
				continue
			}
			if da, db := a.Rule.Direction, b.Rule.Direction; (da == tariff.In && db == tariff.Out) || (da == tariff.Out && db == tariff.In) {
				continue
			}
			for _, o := range a.Objects {
				if slices.Contains(b.Objects, o) {
					out = append(out, fmt.Sprintf("%q is billed for the same traffic by items %s and %s", o, a.ID, b.ID))
				}
			}
		}
	}
	return out
}
