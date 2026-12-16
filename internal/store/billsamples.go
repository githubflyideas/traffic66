package store

import (
	"database/sql"
	"fmt"
	"log"
	"net/netip"
	"sort"
	"time"
)

// The 5-minute billing samples: what a true 95th percentile is taken
// over. The industry figure is one rate sample every five minutes,
// the highest 5% set aside; the hourly summaries cannot give it back
// (a wider bucket is a flatter peak), so the samples are materialised
// as the minutes settle — but only for objects the operator priced
// (a product line or pool with billing fields on its inventory line).
// An unpriced installation stores none of this.
//
// One row per object and 5-minute bucket: bytes arriving at the set,
// bytes it sent, and the bytes that stayed inside it, judged by both
// ends of each flow as the billing summaries judge them, so
// in + out − inside is the bucket's total with inside counted once.
// A folded idle bucket has a zero row. A missing row is a gap.
//
// Membership is judged when the bucket folds, not when the bill is
// asked for: a line edited today keeps the samples its old membership
// made, and the new membership prices from the edit on. That is the
// opposite of the hourly summaries, deliberately — a 95th percentile
// over a month whose membership changed mid-month is two figures,
// and the samples say which bytes belonged to which.
//
// Storage: 288 rows a day, 8,640 a month, about 105,000 a year per
// priced object, each row a timestamp, a name and three counters.
// Retention keeps 13 months, so a year-ago bill can still be
// re-derived; the disk guard may take the oldest months sooner.

var bill5Schema = []string{
	`CREATE TABLE IF NOT EXISTS r_bill5 (ts TIMESTAMP, object VARCHAR, in_b UBIGINT, out_b UBIGINT, inside_b UBIGINT)`,
}

// SampleRow is one 5-minute bucket of a priced object.
type SampleRow struct {
	At     int64 // bucket start, unix milliseconds
	In     uint64
	Out    uint64
	Inside uint64
}

// SetBillingObjects tells the store which objects are priced, keyed
// "product:<name>" or "pool:<name>", so their 5-minute samples are
// materialised from here on. An object seen for the first time is
// backfilled from the flow records that remain (the detail
// retention, a week by default): a price written today still gets a
// 95th percentile for the part of the month the records cover, and
// the completeness marks say where it starts. Samples already made
// are never rewritten by a membership edit.
func (s *Store) SetBillingObjects(objs map[string][]netip.Addr) {
	s.billMu.Lock()
	old := s.billObjs
	s.billObjs = objs
	s.billMu.Unlock()
	var fresh []string
	for k := range objs {
		if _, ok := old[k]; !ok {
			fresh = append(fresh, k)
		}
	}
	if len(fresh) == 0 {
		return
	}
	sort.Strings(fresh)
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if err := s.appHot.Flush(); err != nil {
		log.Printf("store: billing samples: %v", err)
		return
	}
	from := s.DetailStart()
	if from.IsZero() {
		return
	}
	to := time.Now().UTC()
	src := fmt.Sprintf("(SELECT * FROM %s WHERE ts >= %s AND ts < %s)", s.Source(from, to), tsLiteral(from), tsLiteral(to))
	for _, k := range fresh {
		var n int64
		if err := s.DB.QueryRow(`SELECT count(*) FROM r_bill5 WHERE object = ?`, k).Scan(&n); err != nil || n > 0 {
			continue
		}
		if err := s.insertSamples(s.DB, k, objs[k], src, from, to); err != nil {
			log.Printf("store: billing samples of %s: %v", k, err)
		}
	}
}

func (s *Store) billingObjects() map[string][]netip.Addr {
	s.billMu.RLock()
	defer s.billMu.RUnlock()
	return s.billObjs
}

// insertSamples folds the flow rows of src in [from, to) into the
// object's 5-minute buckets. src carries no placeholders of its own
// (times go in as literals), so the argument count is this
// function's alone. Every bucket of the range gets a row,
// zero where nothing flowed: a missing bucket then means the fold
// never ran (the service was down), not that the line was idle, and
// the reader can count the gaps honestly. Partial rows are expected
// — the folder folds a few minutes at a time — and the reader sums
// them; a bucket folded in two parts keeps its zero part harmless.
func (s *Store) insertSamples(db interface {
	Exec(string, ...any) (sql.Result, error)
}, key string, addrs []netip.Addr, src string, from, to time.Time) error {
	if len(addrs) == 0 || !to.After(from) {
		return nil
	}
	names := make([]string, len(addrs))
	for i, a := range addrs {
		names[i] = a.Unmap().String()
	}
	sort.Strings(names)
	inList, one := billingInList(names)
	// a first fold's watermark is the zero time, and a backfill
	// reaches only as far as the records do: buckets are never
	// generated for more than forty days at a time, so zero rows
	// from before the data existed cannot drag a percentile down
	if from.Before(to.AddDate(0, 0, -40)) {
		from = to.AddDate(0, 0, -40)
	}
	first := from.UTC().Truncate(5 * time.Minute)
	last := to.UTC().Add(-time.Nanosecond).Truncate(5 * time.Minute)
	sqlq := fmt.Sprintf(`INSERT INTO r_bill5
		WITH buckets AS (SELECT unnest(generate_series(?::TIMESTAMP, ?::TIMESTAMP, INTERVAL 5 MINUTE)) AS ts),
		agg AS (SELECT time_bucket(INTERVAL '300 seconds', ts) AS ts,
			sum(CASE WHEN dst IN %s THEN wire ELSE 0 END)::UBIGINT AS in_b,
			sum(CASE WHEN src IN %s THEN wire ELSE 0 END)::UBIGINT AS out_b,
			sum(CASE WHEN src IN %s AND dst IN %s THEN wire ELSE 0 END)::UBIGINT AS inside_b
			FROM %s WHERE ts >= ? AND ts < ? AND NOT dup AND (src IN %s OR dst IN %s)
			GROUP BY 1)
		SELECT b.ts, ?, coalesce(a.in_b, 0), coalesce(a.out_b, 0), coalesce(a.inside_b, 0)
		FROM buckets b LEFT JOIN agg a ON a.ts = b.ts`,
		inList, inList, inList, inList, src, inList, inList)
	args := []any{first, last}
	for i := 0; i < 4; i++ {
		args = append(args, one...)
	}
	args = append(args, from.UTC(), to.UTC())
	args = append(args, one...)
	args = append(args, one...)
	args = append(args, key)
	_, err := db.Exec(sqlq, args...)
	if err != nil {
		return fmt.Errorf("billing samples: %w", err)
	}
	return nil
}

// foldSamples folds the hot rows of [from, to) into every priced
// object's buckets, in the folder's transaction. s.wmu must be held.
func (s *Store) foldSamples(tx *sql.Tx, from, to time.Time) error {
	objs := s.billingObjects()
	if len(objs) == 0 {
		return nil
	}
	// a first fold's watermark is the zero time: buckets start where
	// the data does, not forty days of zeros before it
	if ds := s.DetailStart(); !ds.IsZero() && from.Before(ds) {
		from = ds
	}
	src := fmt.Sprintf("(SELECT * FROM hot WHERE ts >= %s AND ts < %s)", tsLiteral(from), tsLiteral(to))
	for key, addrs := range objs {
		if err := s.insertSamples(tx, key, addrs, src, from, to); err != nil {
			return err
		}
	}
	return nil
}

// rebuildSampleHours rebuilds the priced objects' buckets of every
// hour in [from, to] from the flow records, beside rebuildBillHours:
// a record that arrived after its minute folded is counted by the
// rebuild, as the summaries are. s.wmu must be held.
func (s *Store) rebuildSampleHours(from, to time.Time) error {
	objs := s.billingObjects()
	if len(objs) == 0 {
		return nil
	}
	for h := from.UTC().Truncate(time.Hour); !h.After(to.UTC().Truncate(time.Hour)); h = h.Add(time.Hour) {
		src := fmt.Sprintf("(SELECT * FROM %s WHERE ts >= %s AND ts < %s)",
			s.Source(h, h.Add(time.Hour)), tsLiteral(h), tsLiteral(h.Add(time.Hour)))
		tx, err := s.DB.Begin()
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`DELETE FROM r_bill5 WHERE ts >= ? AND ts < ?`, h, h.Add(time.Hour)); err != nil {
			tx.Rollback()
			return fmt.Errorf("rebuild billing samples: %w", err)
		}
		for key, addrs := range objs {
			if err := s.insertSamples(tx, key, addrs, src, h, h.Add(time.Hour)); err != nil {
				tx.Rollback()
				return err
			}
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// BillingSettled is the moment up to which the billing samples are
// final: the fold watermark. A bucket ending after it may still grow.
func (s *Store) BillingSettled() time.Time { return s.foldWatermark() }

// BillingSamples returns the object's 5-minute buckets in [from, to),
// partial rows summed, in time order.
func (s *Store) BillingSamples(key string, from, to time.Time) ([]SampleRow, error) {
	rows, err := s.DB.Query(`SELECT ts, sum(in_b)::UBIGINT, sum(out_b)::UBIGINT, sum(inside_b)::UBIGINT
		FROM r_bill5 WHERE object = ? AND ts >= ? AND ts < ? GROUP BY 1 ORDER BY 1`,
		key, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SampleRow
	for rows.Next() {
		var t time.Time
		var r SampleRow
		if err := rows.Scan(&t, &r.In, &r.Out, &r.Inside); err != nil {
			return nil, err
		}
		r.At = t.UTC().UnixMilli()
		out = append(out, r)
	}
	return out, rows.Err()
}

// DropOldestSampleMonth deletes the oldest calendar month of billing
// samples and reports the rows it took: the disk guard's last resort,
// after the flow files, so the samples are inside the guard's floor
// like everything else the store keeps.
func (s *Store) DropOldestSampleMonth() (int64, error) {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	var t sql.NullTime
	if err := s.DB.QueryRow(`SELECT min(ts) FROM r_bill5`).Scan(&t); err != nil || !t.Valid {
		return 0, err
	}
	from := time.Date(t.Time.Year(), t.Time.Month(), 1, 0, 0, 0, 0, time.UTC)
	r, err := s.DB.Exec(`DELETE FROM r_bill5 WHERE ts >= ? AND ts < ?`, from, from.AddDate(0, 1, 0))
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	if n > 0 {
		s.DB.Exec(`CHECKPOINT`)
	}
	return n, nil
}

// sampleHistory rebuilds every priced object's samples in [from, to)
// from the flow rows of src, in the caller's transaction. With replace
// the rows already there are deleted first, in the same transaction,
// so a failed rebuild leaves the old samples standing.
func (s *Store) sampleHistory(tx *sql.Tx, src string, from, to time.Time, replace bool) error {
	if replace {
		if _, err := tx.Exec(`DELETE FROM r_bill5 WHERE ts >= ? AND ts < ?`, from.UTC(), to.UTC()); err != nil {
			return err
		}
	}
	for key, addrs := range s.billingObjects() {
		if err := s.insertSamples(tx, key, addrs, src, from, to); err != nil {
			return err
		}
	}
	return nil
}
