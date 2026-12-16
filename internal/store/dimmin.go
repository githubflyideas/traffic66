package store

import (
	"fmt"
	"strings"
	"sync/atomic"
	"time"
)

// Summaries by dimension, by the minute.
//
// r_dim holds, for each hour and each value of a dimension (application,
// port, country, protocol, direction, device, segment, encapsulation,
// VLAN, AS), what that value carried. It was kept by the hour, so a
// range that did not start and end on the hour could not be read from
// it without reading too much at either end, and the records answered
// instead: a scan of every record in the range for each table of the
// overview. The rows of the records are kept by the minute (a flow is
// cut into the minutes it covers, see pipeline.minuteSlices), so the
// same summaries kept by the minute answer any range exactly: the rows
// of [from, to) are the minutes from `from` on and before `to`, in the
// summaries as in the records.
//
// Minute rows go into the same table. From the moment this is switched
// on (EnableMinuteDims) the pipeline writes them by the minute and the
// rebuild does the same; the rows before that moment stay by the hour.
// dim_minute_from, in the meta table, is the first full hour from which
// every row of a dimension is a row of one minute. A range that starts
// at or after it is read exactly, from the minutes; any other range is
// read as before, by the whole hours that cover it, a sum that holds
// for rows of either kind, so the hours before the mark, and the hour
// the switch fell in, add up as they did.
//
// The last minutes of a range that ends now are not in the summaries
// yet (they are written once a minute, and the data of a minute keeps
// arriving for the settle delay). That part, from the moment settledTo
// gives for summaries, is read from the records, in the same way the
// rebuild computes the summaries, so a live range is complete to the
// second as it was.
//
// Minute rows are many more than hour rows, and the records they
// duplicate are kept only RawDays: retention folds the minute rows of
// the hours the records no longer cover into one row per hour, and moves
// the mark after them (compactDimMinutes).

// dimMinuteKey is the meta key of the first full hour of minute rows.
const dimMinuteKey = "dim_minute_from"

// minuteFrom caches the meta value, as unix nanoseconds; 0 when the
// summaries have never been switched to minutes.
type minuteMark struct{ ns atomic.Int64 }

func (m *minuteMark) get() time.Time {
	n := m.ns.Load()
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n).UTC()
}

func (m *minuteMark) set(t time.Time) {
	if t.IsZero() {
		m.ns.Store(0)
		return
	}
	m.ns.Store(t.UnixNano())
}

// loadMinuteMark reads the mark when the store is opened.
func (s *Store) loadMinuteMark() {
	if v := s.Meta(dimMinuteKey); v != "" {
		if t, err := time.Parse(time.RFC3339, v); err == nil {
			s.minuteDimFrom.set(t)
		}
	}
}

// MinuteDimsFrom is the first full hour from which the summaries by
// dimension are kept by the minute; zero before they were switched on.
func (s *Store) MinuteDimsFrom() time.Time { return s.minuteDimFrom.get() }

// EnableMinuteDims switches the summaries by dimension to minutes from
// the first full hour at or after from, unless that was done before. The
// caller writes minute rows from now on (the pipeline does); until the
// hour comes the rows of the hour in progress are of either kind, which
// the hourly reading adds up correctly.
func (s *Store) EnableMinuteDims(from time.Time) error {
	if !s.minuteDimFrom.get().IsZero() {
		return nil
	}
	h := from.UTC().Truncate(time.Hour)
	if h.Before(from.UTC()) {
		h = h.Add(time.Hour)
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if err := s.SetMeta(dimMinuteKey, h.Format(time.RFC3339)); err != nil {
		return err
	}
	s.minuteDimFrom.set(h)
	return nil
}

// minuteDims says whether the summaries answer q by the minute, and from
// when the records must be read for the end of the range: a range that
// starts at or after the mark, with nothing narrowing it, and that has
// settled for at least a minute. tail is the moment from which the
// records answer (q.To when the whole range is in the summaries).
func (s *Store) minuteDims(q Query) (tail time.Time, ok bool) {
	w := s.minuteDimFrom.get()
	if w.IsZero() || q.From.UTC().Before(w) || q.IncludeDup {
		return time.Time{}, false
	}
	if v, vok := q.view(); !vok || v.key != "" {
		return time.Time{}, false
	}
	tail = settledTo(q.To, true).UTC()
	if tail.After(q.To) {
		tail = q.To.UTC()
	}
	// the summaries hold whole minutes
	tail = tail.Truncate(time.Minute)
	if !tail.After(q.From.UTC()) {
		return time.Time{}, false
	}
	return tail, true
}

// dimExpr is the SQL expression, over flow rows, that gives the value a
// summary row of the dimension is made of; it is the one the rebuild uses.
func dimExpr(dim string) (expr, cond string, ok bool) {
	for _, d := range viewDims {
		if d[0] == dim {
			cond = "true"
			if dim == "asn" {
				cond = "peer_asn <> 0"
			}
			return d[1], cond, true
		}
	}
	return "", "", false
}

// topMinute is topRollup for a dimension read by the minute: the rows of
// [q.From, tail) from the summaries, those of [tail, q.To) from the
// records, grouped together.
func (s *Store) topMinute(q Query, dim string, tail time.Time, limit int, order string) ([]TopRow, error) {
	expr, cond, ok := dimExpr(dim)
	if !ok {
		return nil, fmt.Errorf("no summary by %q", dim)
	}
	sum := func(c string) string {
		return fmt.Sprintf("CAST(CASE WHEN sum(%s) > 18446744073709551615::HUGEINT THEN 18446744073709551615::HUGEINT ELSE sum(%s) END AS UBIGINT)", c, c)
	}
	args := []any{q.From.UTC(), tail, dim}
	union := `SELECT val, bytes, wire, pkts, flows FROM r_dim WHERE ts >= ? AND ts < ? AND dim = ?`
	if tail.Before(q.To.UTC()) {
		where, wargs, err := (Query{From: tail, To: q.To.UTC(), Filters: q.Filters, IncludeDup: q.IncludeDup, ZoneOffset: q.ZoneOffset}).where()
		if err != nil {
			return nil, err
		}
		union += fmt.Sprintf(` UNION ALL SELECT %s, bytes, wire, pkts, flows FROM %s WHERE %s AND %s`,
			expr, s.Source(tail, q.To.UTC()), where, cond)
		args = append(args, wargs...)
	}
	sqlq := fmt.Sprintf(`SELECT val, %s, %s, %s, %s, false FROM (%s) AS u(val, bytes, wire, pkts, flows) GROUP BY 1 ORDER BY %s LIMIT %d`,
		sum("bytes"), sum("wire"), sum("pkts"), sum("flows"), union, order, limit)
	rows, err := s.DB.Query(sqlq, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TopRow
	for rows.Next() {
		var t TopRow
		if err := rows.Scan(&t.Key, &t.Bytes, &t.Wire, &t.Pkts, &t.Flows, &t.Int); err != nil {
			return nil, err
		}
		if dim == "port" || dim == "asn" {
			if i := strings.IndexByte(t.Key, '\t'); i >= 0 {
				t.Key, t.Extra = t.Key[:i], t.Key[i+1:]
			}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// compactDimMinutes folds the minute rows of the hours before cut into
// one row per hour and moves the mark to cut, in one transaction. The
// records of those hours are gone (cut is the start of what retention
// keeps), so a range there is answered by whole hours anyway, as the
// ranges before the mark are. cut is rounded down to an hour; nothing
// happens when it is not after the mark. s.wmu must be held.
func (s *Store) compactDimMinutes(cut time.Time) error {
	w := s.minuteDimFrom.get()
	cut = cut.UTC().Truncate(time.Hour)
	if w.IsZero() || !cut.After(w) {
		return nil
	}
	// The mark moves first. A query that started before this reads the
	// minutes it was told were there; one that starts now reads the hours
	// before the mark by whole hours, which holds for rows of either kind,
	// so it is right before the rows are folded, while they are, and after.
	// If the fold fails the mark in memory is ahead of the one in the meta
	// table, which only means those hours are read by the hour until the
	// next start, as they would be.
	s.minuteDimFrom.set(cut)
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	for _, q := range []string{
		`CREATE TEMP TABLE dim_fold AS SELECT date_trunc('hour', ts) AS ts, dim, val,
			sum(bytes)::UBIGINT AS bytes, sum(wire)::UBIGINT AS wire, sum(pkts)::UBIGINT AS pkts, sum(flows)::UBIGINT AS flows
			FROM r_dim WHERE ts >= ? AND ts < ? AND dim NOT IN ('obsif', 'obsunk') GROUP BY ALL`,
		`DELETE FROM r_dim WHERE ts >= ? AND ts < ? AND dim NOT IN ('obsif', 'obsunk')`,
		`INSERT INTO r_dim SELECT * FROM dim_fold`,
		`DROP TABLE dim_fold`,
	} {
		args := []any{}
		if strings.Contains(q, "?") {
			args = []any{w, cut}
		}
		if _, err := tx.Exec(q, args...); err != nil {
			tx.Rollback()
			return fmt.Errorf("fold minute summaries: %w", err)
		}
	}
	if _, err := tx.Exec(`INSERT INTO meta VALUES (?, ?) ON CONFLICT (k) DO UPDATE SET v = excluded.v`, dimMinuteKey, cut.Format(time.RFC3339)); err != nil {
		tx.Rollback()
		return fmt.Errorf("fold minute summaries: %w", err)
	}
	return tx.Commit()
}
