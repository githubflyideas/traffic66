package api

import (
	"math"
	"net/netip"
	"time"

	"github.com/githubflyideas/traffic66/internal/billprice"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Pricing an object: the amount behind the AWS-style headline. The
// configuration stands on the inventory line (billprice); this file
// settles which objects are priced entities — a pool, or a product
// line standing in no pool — runs the one counting (billingFor) plus
// the 5-minute samples where the method is the 95th percentile, and
// prices the window, the window before it, and the month-end
// forecast. A member of a pool is never priced on its own row: the
// pool's amount is the bill, and counting both would bill twice.

// chargeOut is one priced window as the page and the export read it.
type chargeOut struct {
	billprice.Charge
	Pool string `json:"pool,omitempty"` // the pool this object is billed through
	// the 5-minute sample basis of a 95th figure: how many buckets
	// the window should hold, how many it does, and the periods the
	// percentile set aside. Absent when the figure fell back to the
	// hourly buckets (p95_step says which).
	Samples         int     `json:"samples,omitempty"`
	SamplesExpected int     `json:"samples_expected,omitempty"`
	Dropped         []int64 `json:"dropped,omitempty"` // bucket starts, unix ms
}

// pricedEntity is one bill: a pool, or a product line in no pool,
// with its pricing. Members of a pool are not entities.
type pricedEntity struct {
	obj    billingObject
	config *billprice.Config
	key    string // the samples key, "product:<name>" or "pool:<name>"
}

func (s *Server) pricedEntities() []pricedEntity {
	var out []pricedEntity
	for _, p := range s.Inv.Pools() {
		out = append(out, pricedEntity{
			obj:    billingObject{Kind: "pool", Name: p.Name, Addrs: p.Addrs},
			config: p.Billing, key: "pool:" + p.Name})
	}
	for _, p := range s.Inv.Products() {
		if p.Billing == nil {
			continue
		}
		if _, inPool := s.Inv.PoolOfProduct(p.Name); inPool {
			continue
		}
		out = append(out, pricedEntity{
			obj:    billingObject{Kind: "product", Name: p.Name, Addrs: p.VIPs},
			config: p.Billing, key: "product:" + p.Name})
	}
	return out
}

// entityCharge prices one entity over one window. out is the
// window's counting, already run by the caller where it has it.
func (s *Server) entityCharge(e pricedEntity, q store.Query, out *billingOut) (*chargeOut, error) {
	if out == nil {
		var err error
		out, err = s.billingFor(e.obj, q)
		if err != nil {
			return nil, err
		}
	}
	usage := billprice.Usage{InBytes: out.InBytes, OutBytes: out.OutBytes, Bytes: out.Bytes}
	co := &chargeOut{}
	if e.config.Method == "95" {
		rate, dropped, present, expected, err := s.rate95(e, q, out)
		if err != nil {
			return nil, err
		}
		usage.Rate95 = rate
		co.Samples, co.SamplesExpected = present, expected
		// the count is the fact; a month of timestamps is not, so
		// the list is capped and Samples/SamplesExpected carry the rest
		for _, d := range dropped {
			if len(co.Dropped) >= 64 {
				break
			}
			co.Dropped = append(co.Dropped, d.At)
		}
	}
	co.Charge = e.config.ChargeOf(usage)
	return co, nil
}

// rate95 is the entity's 95th-percentile rate by its direction: over
// the 5-minute samples where they exist, else over the hourly
// buckets of the counting itself, labelled by the row's p95_step
// either way. Buckets from before the data starts are not samples —
// zeros that mean "not recorded" would drag the figure down — and
// buckets still filling are not settled yet.
func (s *Server) rate95(e pricedEntity, q store.Query, out *billingOut) (rate float64, dropped []billprice.Sample, present, expected int, err error) {
	settledEnd := q.To
	if out.SettledTo > 0 {
		settledEnd = time.UnixMilli(out.SettledTo).UTC()
	}
	rows, err := s.Store.BillingSamples(e.key, q.From, settledEnd)
	if err != nil {
		return 0, nil, 0, 0, err
	}
	// a sample row is itself the evidence its bucket was folded:
	// samples outlive the flow detail (13 months against a week), so
	// the detail's start must not cut them away
	samples := make([]billprice.Sample, len(rows))
	for i, r := range rows {
		samples[i] = billprice.Sample{At: r.At, In: r.In, Out: r.Out, Inside: r.Inside}
	}
	if len(samples) == 0 {
		return dirPercentile95(out, e.config.Dir), nil, 0, 0, nil
	}
	rate, dropped = billprice.Percentile95(samples, e.config.Dir, 300)
	expected = int(settledEnd.Sub(q.From) / (5 * time.Minute))
	if expected < len(samples) {
		expected = len(samples)
	}
	return rate, dropped, len(samples), expected, nil
}

// dirPercentile95 is the hourly fallback: the percentile of the
// settled buckets read by direction. The buckets carry in, out and
// total rates; max reads the higher side of each bucket, as the
// samples do.
func dirPercentile95(out *billingOut, dir string) float64 {
	settledMs := out.To
	if out.SettledTo > 0 {
		settledMs = out.SettledTo
	}
	stepMs := out.Step * 1000
	var vals []float64
	for i := range out.Times {
		if stepMs > 0 && out.Times[i]+stepMs > settledMs {
			continue
		}
		if out.DataFrom > 0 && out.Times[i]+stepMs <= out.DataFrom {
			continue
		}
		switch dir {
		case "in":
			vals = append(vals, out.In[i])
		case "out":
			vals = append(vals, out.Out[i])
		case "max":
			vals = append(vals, math.Max(out.In[i], out.Out[i]))
		default:
			vals = append(vals, out.Total[i])
		}
	}
	if len(vals) == 0 {
		return 0
	}
	return percentile95(vals)
}

// summaryAmounts is the AWS-style headline over the priced entities:
// the accrued amount of the window, the window before it, and the
// month-end forecast — volume projected at the window's daily rate,
// the 95th held at its current figure, as the prototype settled.
// All three are nil when nothing in scope is priced: no amount is
// guessed for an unpriced installation.
type summaryAmounts struct {
	Amount   *float64
	Prev     *float64
	Forecast *float64
	byKey    map[string]*chargeOut // entity key -> this window's charge
	prevBy   map[string]*chargeOut
}

func (s *Server) summaryAmounts(p overviewParams, prev store.Query) (*summaryAmounts, error) {
	ents := s.pricedEntities()
	if p.ro != nil {
		// a read-only account sees its bound object's amount, and
		// only that: a bound line standing in a pool has no amount
		// of its own, and the pool's would show other members' bills
		ents = nil
		for _, e := range s.pricedEntities() {
			if e.obj.Kind == p.ro.Kind && e.obj.Name == p.ro.Object {
				ents = append(ents, e)
			}
		}
	}
	sa := &summaryAmounts{byKey: map[string]*chargeOut{}, prevBy: map[string]*chargeOut{}}
	if len(ents) == 0 {
		return sa, nil
	}
	amount, prevAmount, forecast := 0.0, 0.0, 0.0
	for _, e := range ents {
		co, err := s.entityCharge(e, p.q, nil)
		if err != nil {
			return nil, err
		}
		sa.byKey[e.key] = co
		amount += co.Amount
		forecast += forecastOf(e, co, p.q)
		pco, err := s.entityCharge(e, prev, nil)
		if err != nil {
			return nil, err
		}
		sa.prevBy[e.key] = pco
		prevAmount += pco.Amount
	}
	sa.Amount, sa.Prev, sa.Forecast = &amount, &prevAmount, &forecast
	return sa, nil
}

// forecastOf projects one entity's amount to the window's end. A
// finished window forecasts itself. Volume grows at the rate it has
// grown; the 95th percentile is held at its current figure, because
// projecting a percentile is inventing peaks.
func forecastOf(e pricedEntity, co *chargeOut, q store.Query) float64 {
	now := time.Now().UTC()
	if !now.Before(q.To) || !now.After(q.From) {
		return co.Amount
	}
	if e.config.Method == "95" {
		return co.Amount
	}
	elapsed := now.Sub(q.From).Seconds() / q.To.Sub(q.From).Seconds()
	if elapsed <= 0 || elapsed >= 1 {
		return co.Amount
	}
	projected := billprice.Usage{
		Bytes: uint64(float64(co.BillableBytes) / elapsed),
	}
	// BillableBytes is already by direction; price it as sum over a
	// usage carrying only that figure
	cfg := *e.config
	cfg.Dir = "sum"
	return cfg.ChargeOf(projected).Amount
}

// rowCharge settles one overview row's pricing presentation: its own
// charge when it is a priced entity, its pool's name when it is
// billed through one, and for a single IP the object it belongs to
// and that object's method — the IP's own amount is not invented.
func (s *Server) rowCharge(row *billingRow, sa *summaryAmounts) {
	switch row.Kind {
	case "pool":
		row.Charge = sa.byKey["pool:"+row.Name]
	case "product":
		if pool, ok := s.Inv.PoolOfProduct(row.Name); ok {
			row.Pool = pool.Name
			row.Method, row.Dir = pool.Billing.Method, pool.Billing.Dir
			return
		}
		if co := sa.byKey["product:"+row.Name]; co != nil {
			row.Charge = co
		}
	case "vip":
		if a, err := netip.ParseAddr(row.Name); err == nil {
			if prod, ok := s.Inv.ProductOf(a); ok {
				row.Belongs = prod.Name
				if pool, inPool := s.Inv.PoolOfProduct(prod.Name); inPool {
					row.Pool = pool.Name
					row.Method, row.Dir = pool.Billing.Method, pool.Billing.Dir
				} else if prod.Billing != nil {
					row.Method, row.Dir = prod.Billing.Method, prod.Billing.Dir
				}
			}
		}
	}
	if row.Charge != nil {
		row.Method, row.Dir = row.Charge.Method, row.Charge.Dir
		if row.Charge.Method == "95" && row.Charge.Samples > 0 {
			row.P95Bps, row.P95Step = row.Charge.Rate95, 300
		}
	}
}
