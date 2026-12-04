package store

import (
	"fmt"
	"net/netip"
	"sort"
	"time"
)

// What the volume rules (detect/volume.go) ask of the store beyond the
// billing figures: how many sampled flow rows a range rests on, who the
// traffic of an address set was with, and the billing series at a width
// of the caller's choosing.

// BillingStep is Billing with every bucket step wide (at least a minute),
// whatever the span, so that a rule can slide a window over a long range
// without the buckets growing with it. A range the billing summaries
// answer is bucketed by the hour at finest, as Billing does.
func (s *Store) BillingStep(q Query, addrs []netip.Addr, step time.Duration) (*Billing, error) {
	if step < time.Minute {
		step = time.Minute
	}
	return s.billingAt(q, addrs, step)
}

func addrNames(addrs []netip.Addr) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range addrs {
		n := a.Unmap().String()
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out
}

// WatchSamples is how many sampled flow rows the addresses' traffic in
// [q.From, q.To) rests on: the number that says whether a rate worked
// out from them is more than a few packets multiplied up. It reads the
// flow records, so it is zero for a range they no longer cover.
func (s *Store) WatchSamples(q Query, addrs []netip.Addr) (uint64, error) {
	names := addrNames(addrs)
	if len(names) == 0 {
		return 0, nil
	}
	list, one := billingInList(names)
	args := []any{q.From.UTC(), q.To.UTC()}
	args = append(args, one...)
	args = append(args, one...)
	var n uint64
	err := s.DB.QueryRow(fmt.Sprintf(`SELECT CAST(count(*) AS UBIGINT) FROM %s
		WHERE ts >= ? AND ts < ? AND (src IN %s OR dst IN %s) AND NOT dup`, s.Source(q.From, q.To), list, list), args...).Scan(&n)
	return n, err
}

// Cause is one party or service the traffic of an address set was with.
type Cause struct {
	Key   string  `json:"key"` // the peer's address, or the service port
	CC    string  `json:"cc,omitempty"`
	Bytes float64 `json:"bytes"` // on the wire, in the range asked
}

// WatchCauses ranks, by bytes on the wire in [q.From, q.To), who the
// addresses exchanged traffic with ("peer", the other end of each flow)
// or on which service ("port"), without the traffic inside the set. It
// reads the flow records. limit 0 means 200.
func (s *Store) WatchCauses(q Query, addrs []netip.Addr, by string, limit int) ([]Cause, error) {
	names := addrNames(addrs)
	if len(names) == 0 {
		return nil, nil
	}
	if limit <= 0 {
		limit = 200
	}
	list, one := billingInList(names)
	var key, cc string
	switch by {
	case "peer":
		key, cc = fmt.Sprintf("CASE WHEN dst IN %s THEN src ELSE dst END", list), "any_value(peer_cc)"
	case "port":
		key, cc = "CAST(svc_port AS VARCHAR)", "''"
	default:
		return nil, fmt.Errorf("unknown cause %q", by)
	}
	args := []any{}
	if by == "peer" {
		args = append(args, one...)
	}
	args = append(args, q.From.UTC(), q.To.UTC())
	args = append(args, one...)
	args = append(args, one...)
	args = append(args, one...)
	args = append(args, one...)
	rows, err := s.DB.Query(fmt.Sprintf(`SELECT %s AS k, %s, CAST(sum(wire) AS DOUBLE) AS w FROM %s
		WHERE ts >= ? AND ts < ? AND (src IN %s OR dst IN %s) AND NOT (src IN %s AND dst IN %s) AND NOT dup
		GROUP BY 1 ORDER BY w DESC LIMIT %d`, key, cc, s.Source(q.From, q.To), list, list, list, list, limit), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Cause
	for rows.Next() {
		var c Cause
		if err := rows.Scan(&c.Key, &c.CC, &c.Bytes); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ActiveMinutes says, for each minute of [from, to), whether any flow at
// all was received in it — from anyone. A minute nothing arrived in is a
// collector or a link that was down, which a rate worked out for one
// address cannot tell from the address going quiet. It reads the flow
// records, so a minute they no longer cover reads as inactive.
func (s *Store) ActiveMinutes(from, to time.Time) ([]bool, error) {
	from = from.UTC().Truncate(time.Minute)
	n := int(to.UTC().Sub(from) / time.Minute)
	out := make([]bool, max(n, 0))
	if n <= 0 {
		return out, nil
	}
	rows, err := s.DB.Query(fmt.Sprintf(`SELECT DISTINCT date_trunc('minute', ts) FROM %s WHERE ts >= ? AND ts < ?`, s.Source(from, to)), from, to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var t time.Time
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		if i := int(t.UTC().Sub(from) / time.Minute); i >= 0 && i < n {
			out[i] = true
		}
	}
	return out, rows.Err()
}
