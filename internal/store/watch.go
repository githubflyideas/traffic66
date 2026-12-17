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
		return nil, badParam("unknown cause %q", by)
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

// SilentExporters names the devices that carried at least a hundredth of
// all traffic in the same hours a week before [from, to) and sent nothing
// in [from, to): a device that went quiet, whose share of the traffic is
// missing from the window but not from the week it is compared with. A
// fall in the window then says nothing about the traffic itself. Once the
// week before is without the device too, the two compare alike again.
func (s *Store) SilentExporters(from, to time.Time) ([]string, error) {
	const week = 7 * 24 * time.Hour
	wf, wt := hourRange(from.Add(-week), to.Add(-week))
	rows, err := s.DB.Query(`SELECT val FROM r_dim WHERE dim = 'exporter' AND ts >= ? AND ts < ? GROUP BY val
		HAVING sum(wire) >= 0.01 * (SELECT sum(wire) FROM r_dim WHERE dim = 'exporter' AND ts >= ? AND ts < ?)`, wf, wt, wf, wt)
	if err != nil {
		return nil, err
	}
	var before []string
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			rows.Close()
			return nil, err
		}
		before = append(before, e)
	}
	rows.Close()
	if err := rows.Err(); err != nil || len(before) == 0 {
		return nil, err
	}
	rows, err = s.DB.Query(fmt.Sprintf(`SELECT DISTINCT exporter FROM %s WHERE ts >= ? AND ts < ?`, s.Source(from, to)), from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := map[string]bool{}
	for rows.Next() {
		var e string
		if err := rows.Scan(&e); err != nil {
			return nil, err
		}
		now[e] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []string
	for _, e := range before {
		if !now[e] {
			out = append(out, e)
		}
	}
	sort.Strings(out)
	return out, nil
}

// HostPeaks is, for each of the addresses that carried any traffic in
// [from, to), the most it carried in one hour of it, in bits per second
// on the wire, sent and received together. It reads the hourly summaries
// by address, so a week of many addresses is one query.
func (s *Store) HostPeaks(from, to time.Time, addrs []netip.Addr) (map[string]float64, error) {
	out := map[string]float64{}
	names := addrNames(addrs)
	if len(names) == 0 {
		return out, nil
	}
	list, one := billingInList(names)
	args := append([]any{from.UTC(), to.UTC()}, one...)
	rows, err := s.DB.Query(`SELECT ip, max(w) FROM (SELECT ip, ts, CAST(sum(wire) AS DOUBLE) AS w FROM r_host
		WHERE ts >= ? AND ts < ? AND ip IN `+list+` GROUP BY ip, ts) GROUP BY ip`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var ip string
		var w float64
		if err := rows.Scan(&ip, &w); err != nil {
			return nil, err
		}
		out[ip] = w * 8 / 3600
	}
	return out, rows.Err()
}
