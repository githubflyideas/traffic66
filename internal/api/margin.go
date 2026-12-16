package api

import (
	"net/http"
	"sort"
	"time"

	"github.com/githubflyideas/traffic66/internal/billing"
	"github.com/githubflyideas/traffic66/internal/contract"
)

// marginRow is one customer's revenue for a cycle, the part of the cost
// the customer's traffic carries, and what is left.
type marginRow struct {
	Customer  string  `json:"customer"`
	Name      string  `json:"name"`
	Currency  string  `json:"currency"`
	Exponent  int     `json:"exponent"`
	Revenue   int64   `json:"revenue"`
	Cost      int64   `json:"cost"`
	Margin    int64   `json:"margin"`
	Bytes     float64 `json:"bytes"`
	Share     float64 `json:"share"`
	Complete  bool    `json:"complete"`
	Contracts int     `json:"contracts"`
}

type marginOut struct {
	At       string `json:"at"`
	Currency string `json:"currency"`
	Exponent int    `json:"exponent"`
	Revenue  int64  `json:"revenue"`
	Cost     int64  `json:"cost"`
	Margin   int64  `json:"margin"`
	// Unallocated is the cost no customer's traffic carried.
	Unallocated int64       `json:"unallocated"`
	Rows        []marginRow `json:"rows"`
	// Other lists what could not be added in: amounts in another
	// currency than the cost's, and contracts that could not be worked out.
	Other []string `json:"other,omitempty"`
}

// bytesOf is the traffic an invoice's measurements carry, in and out
// added together, from the 5-minute rates.
func bytesOf(pts []billing.Points) float64 {
	var sum float64
	for _, p := range pts {
		for _, v := range p.Total {
			if v >= 0 {
				sum += v * float64(p.Step) / 8
			}
		}
	}
	return sum
}

// margin answers GET /api/cost/margin?at=: for the cycle of each
// contract that contains the day, the revenue of the customers' invoices
// against the cost of the suppliers', the cost shared out by the traffic
// each customer carried. Amounts are added in the currency of the
// first supplier; another currency is listed and left out, not converted.
func (s *Server) margin(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("at")
	at, err := parseAt(q, 0)
	if err != nil {
		writeErrMsg(w, http.StatusBadRequest, "bad_request", atMsg)
		return
	}
	out := marginOut{At: at.Format("2006-01-02"), Rows: []marginRow{}}
	var totalCost int64
	for _, k := range s.Cost.Contracts() {
		if k.Disabled {
			continue
		}
		inv, _, err := s.Cost.Preview(k.ID, atIn(q, at, s.Cost.ZoneOf(k.ID)), s.costSource())
		if err != nil {
			continue // not in force in this cycle
		}
		if out.Currency == "" {
			out.Currency, out.Exponent = inv.Currency, inv.Exponent
		}
		if inv.Currency != out.Currency {
			out.Other = append(out.Other, "cost "+k.ID+" "+inv.Currency)
			continue
		}
		totalCost += inv.Total
	}
	byCust := map[string]*marginRow{}
	var traffic float64
	var custContracts = s.custContracts()
	for _, k := range custContracts {
		if k.Disabled {
			continue
		}
		inv, pts, err := s.Cust.Preview(k.ID, atIn(q, at, s.Cust.ZoneOf(k.ID)), s.custSource())
		if err != nil {
			continue
		}
		if out.Currency == "" {
			out.Currency, out.Exponent = inv.Currency, inv.Exponent
		}
		if inv.Currency != out.Currency {
			out.Other = append(out.Other, "revenue "+k.ID+" "+inv.Currency)
			continue
		}
		row := byCust[k.Customer]
		if row == nil {
			c, _ := s.Cust.Customer(k.Customer)
			row = &marginRow{Customer: k.Customer, Name: c.Name, Currency: inv.Currency, Exponent: inv.Exponent, Complete: true}
			byCust[k.Customer] = row
		}
		row.Revenue += inv.Total
		row.Contracts++
		row.Complete = row.Complete && inv.Complete
		b := bytesOf(pts)
		row.Bytes += b
		traffic += b
	}
	for _, row := range byCust {
		if traffic > 0 {
			row.Share = row.Bytes / traffic
		}
		row.Cost = int64(float64(totalCost)*row.Share + 0.5)
		row.Margin = row.Revenue - row.Cost
		out.Revenue += row.Revenue
		out.Rows = append(out.Rows, *row)
	}
	var allocated int64
	for _, row := range out.Rows {
		allocated += row.Cost
	}
	out.Unallocated = totalCost - allocated
	out.Cost = totalCost
	out.Margin = out.Revenue - out.Cost
	sort.Slice(out.Rows, func(i, j int) bool { return out.Rows[i].Margin < out.Rows[j].Margin })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) custContracts() []contract.Contract {
	if s.Cust == nil {
		return nil
	}
	return s.Cust.Contracts()
}

// atIn is the instant q names for a contract whose zone is zoneSec: a
// day is the contract's own date; anything else is at as read.
func atIn(q string, at time.Time, zoneSec int) time.Time {
	if t, err := parseAt(q, zoneSec); err == nil && q != "" {
		return t
	}
	return at
}
