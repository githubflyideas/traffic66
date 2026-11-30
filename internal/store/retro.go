package store

import (
	"database/sql"
	"fmt"
	"strings"
	"time"
)

// Addresses calls fn with every distinct client and server address in the
// flow records of [from, to), duplicates of an export left out.
func (s *Store) Addresses(from, to time.Time, fn func(string)) error {
	src := s.Source(from, to)
	rows, err := s.DB.Query(fmt.Sprintf(`SELECT client FROM %[1]s WHERE ts >= ? AND ts < ? AND NOT dup
		UNION SELECT server FROM %[1]s WHERE ts >= ? AND ts < ? AND NOT dup`, src),
		from.UTC(), to.UTC(), from.UTC(), to.UTC())
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var a sql.NullString
		if err := rows.Scan(&a); err != nil {
			return err
		}
		if a.Valid && a.String != "" {
			fn(a.String)
		}
	}
	return rows.Err()
}

// Contact is the traffic between one client and one server over a range.
type Contact struct {
	Client string    `json:"client"`
	Server string    `json:"server"`
	Dir    int       `json:"dir"`
	CC     string    `json:"cc,omitempty"`
	Wire   uint64    `json:"wire"`
	Flows  uint64    `json:"flows"`
	First  time.Time `json:"first"`
	Last   time.Time `json:"last"`
}

// Contacts sums the flow records of [from, to) that have one of addrs as
// client or server, by client and server, the most traffic first.
func (s *Store) Contacts(from, to time.Time, addrs []string, limit int) ([]Contact, error) {
	if len(addrs) == 0 {
		return nil, nil
	}
	ph := strings.TrimSuffix(strings.Repeat("?,", len(addrs)), ",")
	args := []any{from.UTC(), to.UTC()}
	for _, a := range addrs {
		args = append(args, a)
	}
	for _, a := range addrs {
		args = append(args, a)
	}
	q := fmt.Sprintf(`SELECT client, server, CAST(any_value(dir) AS INTEGER), coalesce(any_value(peer_cc), ''),
		CAST(sum(wire) AS UBIGINT), CAST(sum(flows) AS UBIGINT), min(ts), max(ts)
		FROM %s WHERE ts >= ? AND ts < ? AND NOT dup AND (client IN (%s) OR server IN (%s))
		GROUP BY client, server ORDER BY sum(wire) DESC LIMIT %d`, s.Source(from, to), ph, ph, limit)
	rows, err := s.DB.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Contact
	for rows.Next() {
		var c Contact
		if err := rows.Scan(&c.Client, &c.Server, &c.Dir, &c.CC, &c.Wire, &c.Flows, &c.First, &c.Last); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
