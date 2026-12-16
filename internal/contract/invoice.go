package contract

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/tariff"
)

// Period is one billing cycle, [From, To).
type Period struct {
	From, To time.Time
}

// CycleOf is the billing cycle of contract k that contains t: it starts
// on the contract's cycle day, in the customer's zone, and lasts a month.
func CycleOf(c *Customer, k *Contract, t time.Time) Period {
	zone := time.FixedZone("", c.ZoneSec)
	day := k.CycleDay
	if day == 0 {
		day = 1
	}
	lt := t.In(zone)
	y, m := lt.Year(), lt.Month()
	if lt.Day() < day {
		m--
	}
	from := time.Date(y, m, day, 0, 0, 0, 0, zone)
	return Period{from.UTC(), from.AddDate(0, 1, 0).UTC()}
}

// Measured is what a Source answers: the usage and whether it covers the
// whole range asked for (the flow records may not reach back that far).
type Measured struct {
	Usage    *tariff.Usage
	Complete bool
}

// Source gives the measurements of products over a time. The objects are
// product names; the usage of several of them is their traffic summed,
// with traffic between two of them counted once.
type Source interface {
	Usage(objects []string, from, to time.Time) (*Measured, error)
}

// Line is one line of an invoice.
type Line struct {
	Kind        string `json:"kind"` // item, fee, adjust or tax
	Ref         string `json:"ref,omitempty"`
	Object      string `json:"object,omitempty"`
	Description string `json:"description"`
	Quantity    string `json:"quantity,omitempty"`
	Price       string `json:"price,omitempty"`
	Amount      int64  `json:"amount"` // smallest currency unit
	Note        string `json:"note,omitempty"`
}

// Invoice is what a contract comes to for one cycle. The amounts are whole
// smallest currency units, and the total is the sum of the lines.
type Invoice struct {
	Customer string    `json:"customer"`
	Contract string    `json:"contract"`
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	// ActiveFrom and ActiveTo are the part of the cycle the contract was
	// in force.
	ActiveFrom time.Time `json:"active_from"`
	ActiveTo   time.Time `json:"active_to"`
	// Fraction is the part of the cycle that was in force, as a decimal.
	Fraction string `json:"fraction"`
	Currency string `json:"currency"`
	Exponent int    `json:"exponent"`
	Lines    []Line `json:"lines"`
	Subtotal int64  `json:"subtotal"` // items and fees
	Adjusted int64  `json:"adjusted"` // after the adjustments, before tax
	Tax      int64  `json:"tax"`
	Total    int64  `json:"total"`
	// Complete is false when anything in it rests on measurements that do
	// not cover the cycle; Warnings say what. An invoice that is not
	// complete is not to be frozen.
	Complete bool     `json:"complete"`
	Warnings []string `json:"warnings,omitempty"`
}

// Compute works out the invoice of contract k for the cycle p.
func Compute(c *Customer, k *Contract, p Period, src Source) (*Invoice, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	if err := k.Validate(c, nil); err != nil {
		return nil, err
	}
	if k.Disabled || c.Disabled {
		return nil, errors.New("the contract or the customer is disabled")
	}
	start, end, err := k.span(c.ZoneSec)
	if err != nil {
		return nil, err
	}
	a, b := p.From, p.To
	if start.After(a) {
		a = start
	}
	if !end.IsZero() && end.Before(b) {
		b = end
	}
	if !a.Before(b) {
		return nil, errors.New("the contract is not in force in this cycle")
	}
	frac := big.NewRat(int64(b.Sub(a)/time.Second), int64(p.To.Sub(p.From)/time.Second))
	inv := &Invoice{
		Customer: c.ID, Contract: k.ID, From: p.From, To: p.To, ActiveFrom: a, ActiveTo: b,
		Fraction: ratString(frac), Currency: c.Currency, Exponent: c.Exponent, Complete: true,
	}
	warn := func(f string, args ...any) {
		inv.Complete = false
		inv.Warnings = append(inv.Warnings, fmt.Sprintf(f, args...))
	}
	// A contract saved before this was refused still bills; it is
	// said, and the invoice is not complete, so it is not frozen unseen.
	for _, d := range k.DoubleBilled() {
		warn("%s", d)
	}
	add := func(l Line) error {
		if (l.Amount > 0 && inv.Subtotal > math.MaxInt64-l.Amount) || (l.Amount < 0 && inv.Subtotal < math.MinInt64-l.Amount) {
			return errors.New("amount does not fit")
		}
		inv.Lines = append(inv.Lines, l)
		return nil
	}
	full := frac.Cmp(big.NewRat(1, 1)) == 0
	scale := func(amount int64) (int64, error) {
		if full {
			return amount, nil
		}
		return tariff.Money(new(big.Rat).Mul(minorToMajor(amount, c.Exponent), frac), c.Exponent)
	}

	for i := range k.Items {
		it := &k.Items[i]
		groups := [][]string{it.Objects}
		if it.Combine == Separate {
			groups = groups[:0]
			for _, o := range it.Objects {
				groups = append(groups, []string{o})
			}
		}
		for _, objs := range groups {
			m, err := src.Usage(objs, a, b)
			if err != nil {
				return nil, fmt.Errorf("item %s: %w", it.ID, err)
			}
			who := strings.Join(objs, ", ")
			if !m.Complete {
				warn("%s (%s): the measurements do not cover the whole cycle", it.Name, who)
			}
			bill, err := tariff.Charge(&it.Rule, m.Usage)
			if err != nil {
				if strings.Contains(err.Error(), "no measurement") {
					warn("%s (%s): nothing was measured in the cycle", it.Name, who)
					continue
				}
				return nil, fmt.Errorf("item %s: %w", it.ID, err)
			}
			if bill.Samples < bill.Buckets {
				warn("%s (%s): measured over %d of %d intervals", it.Name, who, bill.Samples, bill.Buckets)
			}
			for _, l := range bill.Lines {
				amt := l.Amount
				note := ""
				if it.Prorate {
					if amt, err = scale(l.Amount); err != nil {
						return nil, err
					}
					if !full {
						note = "prorated " + ratString(frac)
					}
				}
				desc := it.Name
				if it.Combine == Separate {
					desc += " — " + who
				}
				if err := add(Line{Kind: "item", Ref: it.ID, Object: who, Description: desc,
					Quantity: l.Quantity + " " + it.Rule.Unit, Price: l.Price, Amount: amt,
					Note: strings.TrimSpace(figureNote(&it.Rule, bill) + " " + note)}); err != nil {
					return nil, err
				}
				inv.Subtotal += amt
			}
		}
	}

	for i := range k.Fees {
		f := &k.Fees[i]
		if f.Once && !(!start.Before(p.From) && start.Before(p.To)) {
			continue // billed in the cycle the contract started in
		}
		amt, _ := tariff.Decimal(f.Amount)
		x, err := tariff.Money(amt, c.Exponent)
		if err != nil {
			return nil, fmt.Errorf("fee %s: %w", f.ID, err)
		}
		note := ""
		if f.Prorate && !f.Once && !full {
			if x, err = scale(x); err != nil {
				return nil, err
			}
			note = "prorated " + ratString(frac)
		}
		if err := add(Line{Kind: "fee", Ref: f.ID, Description: f.Name, Amount: x, Note: note}); err != nil {
			return nil, err
		}
		inv.Subtotal += x
	}

	inv.Adjusted = inv.Subtotal
	for i := range k.Adjust {
		d := &k.Adjust[i]
		v, _ := signedDecimal(d.Value)
		var x int64
		var err error
		if d.Kind == "percent" {
			share := new(big.Rat).Mul(minorToMajor(inv.Subtotal, c.Exponent), new(big.Rat).Quo(v, big.NewRat(100, 1)))
			x, err = tariffMoneySigned(share, c.Exponent)
		} else {
			x, err = tariffMoneySigned(v, c.Exponent)
		}
		if err != nil {
			return nil, fmt.Errorf("adjustment %s: %w", d.ID, err)
		}
		inv.Lines = append(inv.Lines, Line{Kind: "adjust", Ref: d.ID, Description: d.Name, Amount: x})
		inv.Adjusted += x
	}
	if inv.Adjusted < 0 {
		return nil, errors.New("the adjustments are larger than the amount billed")
	}

	if c.TaxRate != "" {
		r, _ := tariff.Decimal(c.TaxRate)
		x, err := tariff.Money(new(big.Rat).Mul(minorToMajor(inv.Adjusted, c.Exponent), r), c.Exponent)
		if err != nil {
			return nil, err
		}
		inv.Tax = x
		inv.Lines = append(inv.Lines, Line{Kind: "tax", Description: "tax", Price: c.TaxRate, Amount: x})
	}
	inv.Total = inv.Adjusted + inv.Tax
	return inv, nil
}

// tariffMoneySigned is tariff.Money for an amount that may be negative:
// half up on the size, so a discount and a surcharge of the same size
// round alike.
func tariffMoneySigned(q *big.Rat, exp int) (int64, error) {
	if q.Sign() < 0 {
		x, err := tariff.Money(new(big.Rat).Neg(q), exp)
		return -x, err
	}
	return tariff.Money(q, exp)
}

// minorToMajor is an amount in smallest units as a major-unit rational.
func minorToMajor(a int64, exp int) *big.Rat {
	d := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(exp)), nil)
	return new(big.Rat).SetFrac(big.NewInt(a), d)
}

func ratString(q *big.Rat) string {
	s := q.FloatString(6)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}

// figureNote says what the quantity of an item line was taken from.
func figureNote(r *tariff.Rule, b *tariff.Bill) string {
	switch r.Measure {
	case tariff.Percentile:
		return fmt.Sprintf("p%s %s %s", r.Percentile, b.Figure, r.Unit)
	case tariff.Peak:
		return fmt.Sprintf("peak %s %s", b.Figure, r.Unit)
	case tariff.Average:
		return fmt.Sprintf("average %s %s", b.Figure, r.Unit)
	}
	return fmt.Sprintf("%s %s", b.Figure, r.Unit)
}
