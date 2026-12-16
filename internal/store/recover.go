package store

import (
	"database/sql"
	"fmt"
	"os"
	"time"
)

// The summaries r_ts, r_host and r_dim are added up in memory and written
// once a minute, while the flow rows are written every second. A stop
// without a shutdown (power cut, kill -9) loses the summaries of up to the
// last minute, and the ranges read from them (over six hours) would miss
// that traffic for good. The pipeline marks a clean stop; after any other
// stop the summaries of the recent hours are rebuilt from the flow rows.

// cleanKey is the meta key the pipeline sets on a clean stop.
const cleanKey = "rollups_clean"

// MarkClean records whether the summaries are complete: true after the
// last summaries were written on shutdown, false while running.
func (s *Store) MarkClean(clean bool) error {
	v := "0"
	if clean {
		v = "1"
	}
	return s.SetMeta(cleanKey, v)
}

// WasClean reports whether the last run stopped cleanly. A data directory
// with no flow rows at all counts as clean.
func (s *Store) WasClean() bool {
	if s.Meta(cleanKey) == "1" {
		return true
	}
	var n int64
	if err := s.DB.QueryRow(`SELECT count(*) FROM (SELECT 1 FROM hot LIMIT 1)`).Scan(&n); err != nil {
		return false
	}
	return n == 0 && len(s.segments()) == 0
}

func (s *Store) segments() []segment {
	s.segMu.RLock()
	defer s.segMu.RUnlock()
	return append([]segment(nil), s.segCache...)
}

// RebuildRecentRollups rebuilds the summaries of every hour that holds a
// row written recently: the rows not yet sealed, and those in a file
// sealed in the last ten minutes. It returns the first hour rebuilt (zero
// when there was nothing to rebuild). The device and interface summaries
// are written in the same transaction as the seal and need no rebuild;
// the sampled-interface marks (obsif, obsunk) cannot be rebuilt from the
// rows and are kept.
func (s *Store) RebuildRecentRollups(now time.Time) (time.Time, error) {
	var from time.Time
	var h sql.NullTime
	if err := s.DB.QueryRow(`SELECT min(ts) FROM hot`).Scan(&h); err != nil {
		return time.Time{}, fmt.Errorf("recover hot range: %w", err)
	}
	if h.Valid {
		from = h.Time.UTC()
	}
	for _, g := range s.segments() {
		if fi, err := os.Stat(g.path); err == nil && now.Sub(fi.ModTime()) < 10*time.Minute && (from.IsZero() || g.min.Before(from)) {
			from = g.min.UTC()
		}
	}
	if from.IsZero() {
		return from, nil
	}
	from = from.Truncate(time.Hour)
	defer s.resumeBuilds(s.pauseBuilds())
	s.wmu.Lock()
	defer s.wmu.Unlock()
	return from, s.rebuildUntil(from, now.Add(48*time.Hour), now)
}

// rebuildRange recomputes r_ts, r_host and r_dim for [from, to) from the
// flow records, the way the pipeline builds them (pipeline.rollup):
// duplicates left out, minutes for r_ts and for r_dim from the minute
// mark on (dimmin.go), hours for the rest. The rows counted per
// interface (obsif, obsunk) are kept. s.wmu must be held.
func (s *Store) rebuildRange(from, to time.Time) error {
	return s.rebuildUntil(from, to, time.Now())
}

func (s *Store) rebuildUntil(from, to, now time.Time) error {
	src := fmt.Sprintf("(SELECT * FROM %s WHERE ts >= ? AND ts < ? AND NOT dup)", s.Source(from, to))
	sum := func(c string) string {
		return fmt.Sprintf("sum(CASE WHEN %s > %d THEN 0 ELSE %s END)::UBIGINT", c, wrapLimit, c)
	}
	sums := sum("bytes") + ", " + sum("wire") + ", " + sum("pkts") + ", " + sum("flows")
	var dims string
	for i, d := range viewDims {
		ok := "true"
		if d[0] == "asn" {
			ok = "peer_asn <> 0"
		}
		if i > 0 {
			dims += ", "
		}
		dims += fmt.Sprintf(`{'d': '%s', 'v': %s, 'ok': %s}`, d[0], d[1], ok)
	}
	// the summaries by dimension are by the minute from the mark on
	// (dimmin.go), by the hour before it
	dimTS := `date_trunc('hour', ts)`
	if w := s.minuteDimFrom.get(); !w.IsZero() {
		dimTS = `CASE WHEN ts >= TIMESTAMP '` + w.Format("2006-01-02 15:04:05") + `' THEN date_trunc('minute', ts) ELSE date_trunc('hour', ts) END`
	}
	stmts := []string{
		`DELETE FROM r_ts WHERE ts >= ? AND ts < ?`,
		`DELETE FROM r_host WHERE ts >= ? AND ts < ?`,
		`DELETE FROM r_dim WHERE ts >= ? AND ts < ? AND dim NOT IN ('obsif', 'obsunk')`,
		`INSERT INTO r_ts SELECT ts, app, ` + sums + ` FROM ` + src + ` GROUP BY ALL`,
		`INSERT INTO r_host SELECT date_trunc('hour', ts), client, 1, cli_int, ` + sums + ` FROM ` + src + ` GROUP BY ALL`,
		`INSERT INTO r_host SELECT date_trunc('hour', ts), server, 2, srv_int, ` + sums + ` FROM ` + src + ` GROUP BY ALL`,
		`INSERT INTO r_dim SELECT ` + dimTS + `, d.d, d.v, ` + sums + ` FROM (
			SELECT *, unnest(list_filter([` + dims + `], x -> x.ok)) AS d FROM ` + src + `) GROUP BY ALL`,
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q, from.UTC(), to.UTC()); err != nil {
			tx.Rollback()
			return fmt.Errorf("rebuild summaries: %w", err)
		}
	}
	// The conversation summaries of these hours go with them: they are
	// folded from the hot table under a watermark, and a stop the
	// watermark did not survive in step with the seal is repaired by
	// rebuilding the hours from the records, duplicates kept as their
	// own groups, as the fold keeps them.
	if _, err := tx.Exec(`DELETE FROM r_conv WHERE ts >= ?`, from.UTC()); err != nil {
		tx.Rollback()
		return fmt.Errorf("rebuild summaries: %w", err)
	}
	srcAll := fmt.Sprintf("(SELECT * FROM %s WHERE ts >= ? AND ts < ?)", s.Source(from, to))
	if _, err := tx.Exec(convInsert(srcAll), from.UTC(), to.UTC()); err != nil {
		tx.Rollback()
		return fmt.Errorf("rebuild summaries: %w", err)
	}
	// The billing summaries of these hours go with them, folded in
	// the same transaction: a bill written over a rebuilt range must
	// not lose the traffic the rebuild restored.
	if _, err := tx.Exec(`DELETE FROM r_bill WHERE ts >= ? AND ts < ?`, from.UTC(), to.UTC()); err != nil {
		tx.Rollback()
		return fmt.Errorf("rebuild summaries: %w", err)
	}
	if _, err := tx.Exec(billInsert(srcAll), from.UTC(), to.UTC()); err != nil {
		tx.Rollback()
		return fmt.Errorf("rebuild summaries: %w", err)
	}
	// The next fold owns all rows at or after the committed watermark.
	end := s.foldWatermark()
	if end.After(now) {
		end = now
	}
	if end.After(to) {
		end = to
	}
	if end.After(from) {
		srcLit := fmt.Sprintf("(SELECT * FROM %s WHERE ts >= %s AND ts < %s)",
			s.Source(from, end), tsLiteral(from), tsLiteral(end))
		if err := s.sampleHistory(tx, srcLit, from, end, true); err != nil {
			tx.Rollback()
			return fmt.Errorf("recover billing samples: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	// the recovered hours are bounded like every other, the complete ones
	// only: an hour still being folded is bounded when it is done (s.wmu
	// is held)
	for h := from.UTC().Truncate(time.Hour); !h.Add(time.Hour).After(to.UTC()); h = h.Add(time.Hour) {
		if err := s.trimConvHour(h); err != nil {
			return err
		}
		if err := s.trimHostHour(h); err != nil {
			return err
		}
	}
	return nil
}
