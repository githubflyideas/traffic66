package store

import (
	"fmt"
	"time"
)

// hostHourTop is how many remote addresses an hour of r_host keeps for
// each role, the largest by wire bytes. The rest are folded into one row
// per role with the address '*', whose sums are exact, so no total
// changes. The addresses of our own networks are finite and never
// folded; the remote ones are not, and without a bound the table grows
// with every distinct address the internet sends.
const hostHourTop = 20000

// hostOther is the address of the folded rest of an hour in r_host.
const hostOther = "*"

// trimHostHour folds the remote addresses of hour h below the top
// hostHourTop of each role into the '*' rows. It runs once the hour is
// sealed and its partial rows compacted, and again on a later seal or
// recovery that touches the hour; an hour within the bound is left
// alone. s.wmu must be held.
func (s *Store) trimHostHour(h time.Time) error {
	h = h.UTC().Truncate(time.Hour)
	var n int64
	if err := s.DB.QueryRow(`SELECT count(*) FROM r_host WHERE ts = ? AND NOT internal AND ip <> ?`, h, hostOther).Scan(&n); err != nil {
		return fmt.Errorf("trim hosts: %w", err)
	}
	if n <= 2*hostHourTop {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return fmt.Errorf("trim hosts: %w", err)
	}
	defer tx.Rollback()
	steps := []struct {
		q    string
		args []any
	}{
		{`CREATE TEMP TABLE host_trim AS SELECT ts, ip, role, sum(bytes)::UBIGINT AS bytes, sum(wire)::UBIGINT AS wire,
			sum(pkts)::UBIGINT AS pkts, sum(flows)::UBIGINT AS flows,
			ip <> ? AND row_number() OVER (PARTITION BY role ORDER BY ip = ?, sum(wire) DESC) <= ? AS keep
			FROM r_host WHERE ts = ? AND NOT internal GROUP BY ts, ip, role`, []any{hostOther, hostOther, hostHourTop, h}},
		{`DELETE FROM r_host WHERE ts = ? AND NOT internal`, []any{h}},
		{`INSERT INTO r_host SELECT ts, ip, role, false, bytes, wire, pkts, flows FROM host_trim WHERE keep`, nil},
		{`INSERT INTO r_host SELECT ts, ?, role, false, sum(bytes)::UBIGINT, sum(wire)::UBIGINT, sum(pkts)::UBIGINT, sum(flows)::UBIGINT
			FROM host_trim WHERE NOT keep GROUP BY ts, role`, []any{hostOther}},
		{`DROP TABLE host_trim`, nil},
	}
	for _, st := range steps {
		if _, err := tx.Exec(st.q, st.args...); err != nil {
			return fmt.Errorf("trim hosts: %w", err)
		}
	}
	return tx.Commit()
}
