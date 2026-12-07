package store

import (
	"fmt"
	"time"
)

// The pipeline writes the summaries by time, address and dimension once a
// minute, each write a partial row for the hour, and the queries sum the
// partial rows. A key seen in every minute of an hour therefore leaves up
// to sixty rows behind. compactSummaries folds the partial rows of the
// given hours into one row per key; the caller holds wmu, so no partial
// row is appended meanwhile. A row that arrives for one of those hours
// afterwards is simply one more partial row, summed like the others.
func (s *Store) compactSummaries(from, to time.Time) error {
	from, to = from.UTC().Truncate(time.Hour), to.UTC().Truncate(time.Hour)
	if !from.Before(to) {
		return nil
	}
	sum := func(c string) string {
		return fmt.Sprintf("CAST(least(sum(%s), 18446744073709551615::HUGEINT) AS UBIGINT)", c)
	}
	sums := sum("bytes") + ", " + sum("wire") + ", " + sum("pkts") + ", " + sum("flows")
	tables := []struct{ name, keys string }{
		{"r_ts", "ts, app"},
		{"r_host", "ts, ip, role, internal"},
		{"r_dim", "ts, dim, val"},
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, t := range tables {
		var rows, keys int64
		if err := tx.QueryRow(fmt.Sprintf(`SELECT count(*), count(DISTINCT (%s)) FROM %s WHERE ts >= ? AND ts < ?`, t.keys, t.name),
			from, to).Scan(&rows, &keys); err != nil {
			return err
		}
		if rows == keys {
			continue // one row per key already
		}
		stmts := []string{
			fmt.Sprintf(`CREATE TEMP TABLE compact_rows AS SELECT %s, %s FROM %s WHERE ts >= ? AND ts < ? GROUP BY %s`, t.keys, sums, t.name, t.keys),
			fmt.Sprintf(`DELETE FROM %s WHERE ts >= ? AND ts < ?`, t.name),
		}
		for _, q := range stmts {
			if _, err := tx.Exec(q, from, to); err != nil {
				return fmt.Errorf("compact %s: %w", t.name, err)
			}
		}
		if _, err := tx.Exec(fmt.Sprintf(`INSERT INTO %s SELECT * FROM compact_rows`, t.name)); err != nil {
			return fmt.Errorf("compact %s: %w", t.name, err)
		}
		if _, err := tx.Exec(`DROP TABLE compact_rows`); err != nil {
			return err
		}
	}
	return tx.Commit()
}
