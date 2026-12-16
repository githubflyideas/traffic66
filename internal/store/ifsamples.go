package store

import (
	"fmt"
	"log"
	"time"
)

// The 5-minute interface samples: what an upstream link is billed from.
// The counters in ifc are read about once a minute and kept as long as
// the flow detail; a transit bill is a month of 5-minute figures, so the
// counters' deltas are spread over 5-minute buckets as the minutes settle
// and kept thirteen months, beside the billing samples.
//
// One row per interface and bucket: the bytes that came in and went out
// in it, and the seconds of the bucket the counters covered. A bucket the
// counters did not cover well (the poller was down, a counter reset) has
// a short cover and is not a measurement; the reader decides.

var if5Schema = []string{
	`CREATE TABLE IF NOT EXISTS r_if5 (ts TIMESTAMP, exporter VARCHAR, ifindex UINTEGER, in_b UBIGINT, out_b UBIGINT, cover USMALLINT)`,
}

// IfaceSample is one 5-minute bucket of an interface.
type IfaceSample struct {
	At    int64 // bucket start, unix milliseconds
	In    uint64
	Out   uint64
	Cover int // seconds of the bucket the counters covered
}

const if5Step = 5 * time.Minute

// ifStale is how long an interface's counters may have stopped before
// the fold stops reading back to where they stopped.
const ifStale = 24 * time.Hour

// foldIfaceSamples turns the counters of every interface into buckets
// for the 5-minute marks that have passed since the last fold.
func (s *Store) foldIfaceSamples(now time.Time) error {
	settled := now.UTC().Truncate(if5Step)
	s.wmu.Lock()
	defer s.wmu.Unlock()
	// where each interface's buckets stop
	done := map[string]time.Time{}
	rows, err := s.DB.Query(`SELECT exporter, ifindex, max(ts) FROM r_if5 GROUP BY 1, 2`)
	if err != nil {
		return err
	}
	var oldest time.Time
	for rows.Next() {
		var e string
		var i uint32
		var t time.Time
		if err := rows.Scan(&e, &i, &t); err != nil {
			rows.Close()
			return err
		}
		t = t.UTC().Add(if5Step)
		done[fmt.Sprintf("%s/%d", e, i)] = t
		// an interface whose counters stopped long ago (removed, shut)
		// does not hold every fold back to rescan from where it stopped
		if t.Before(settled.Add(-ifStale)) {
			continue
		}
		if oldest.IsZero() || t.Before(oldest) {
			oldest = t
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	if err := rows.Close(); err != nil {
		return err
	}
	// counters from before the oldest wanted bucket are read once more,
	// for the delta that crosses into it
	from := oldest.Add(-15 * time.Minute)
	switch {
	case oldest.IsZero() && len(done) > 0:
		from = settled.Add(-ifStale) // every interface has stopped
	case oldest.IsZero() || from.Before(now.UTC().AddDate(0, 0, -40)):
		from = now.UTC().AddDate(0, 0, -40)
	}
	if err := s.appIfc.Flush(); err != nil {
		return err
	}
	cr, err := s.DB.Query(`SELECT exporter, ifindex, ts, in_oct, out_oct FROM ifc WHERE ts >= ? AND ts < ? ORDER BY exporter, ifindex, ts`,
		from, settled.Add(15*time.Minute))
	if err != nil {
		return err
	}
	defer cr.Close()
	type bucketRow struct {
		ts      time.Time
		e       string
		i       uint32
		in, out float64
		cover   float64
	}
	var out []bucketRow
	var (
		curKey     string
		pt         time.Time
		pin, pout  uint64
		have       bool
		acc        map[int64]*bucketRow
		curE       string
		curI       uint32
		wanted     time.Time
		haveWanted bool
	)
	// a bucket is written once a reading at or after its end is in:
	// before that, the delta that crosses its end is still to come and
	// the bucket would be kept short of it for good
	emit := func() {
		for _, b := range acc {
			if end := b.ts.Add(if5Step); end.After(settled) || end.After(pt) {
				continue
			}
			out = append(out, *b)
		}
	}
	for cr.Next() {
		var e string
		var idx uint32
		var t time.Time
		var in, o uint64
		if err := cr.Scan(&e, &idx, &t, &in, &o); err != nil {
			return err
		}
		t = t.UTC()
		k := fmt.Sprintf("%s/%d", e, idx)
		if k != curKey {
			if curKey != "" {
				emit()
			}
			curKey, curE, curI, have = k, e, idx, false
			acc = map[int64]*bucketRow{}
			wanted, haveWanted = done[k]
			if !haveWanted {
				wanted = from
			}
		}
		if have && in >= pin && o >= pout && t.After(pt) && t.Sub(pt) < time.Hour {
			span := t.Sub(pt).Seconds()
			din, dout := float64(in-pin), float64(o-pout)
			for b := pt.Truncate(if5Step); b.Before(t); b = b.Add(if5Step) {
				if b.Before(wanted) {
					continue
				}
				lo, hi := maxT(b, pt), minT(b.Add(if5Step), t)
				ov := hi.Sub(lo).Seconds()
				if ov <= 0 {
					continue
				}
				r := acc[b.UnixNano()]
				if r == nil {
					r = &bucketRow{ts: b, e: curE, i: curI}
					acc[b.UnixNano()] = r
				}
				r.in += din * ov / span
				r.out += dout * ov / span
				r.cover += ov
			}
		}
		pt, pin, pout, have = t, in, o, true
	}
	if curKey != "" {
		emit()
	}
	if err := cr.Err(); err != nil {
		return err
	}
	if len(out) == 0 {
		return nil
	}
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	st, err := tx.Prepare(`INSERT INTO r_if5 VALUES (?, ?, ?, ?, ?, ?)`)
	if err != nil {
		return err
	}
	defer st.Close()
	for _, b := range out {
		cov := b.cover
		if cov > 300 {
			cov = 300
		}
		if _, err := st.Exec(b.ts, b.e, b.i, uint64(b.in+0.5), uint64(b.out+0.5), uint16(cov+0.5)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// IfaceSamples returns an interface's 5-minute buckets in [from, to),
// in time order.
func (s *Store) IfaceSamples(exporter string, ifindex uint32, from, to time.Time) ([]IfaceSample, error) {
	rows, err := s.DB.Query(`SELECT ts, in_b, out_b, cover FROM r_if5 WHERE exporter = ? AND ifindex = ? AND ts >= ? AND ts < ? ORDER BY ts`,
		exporter, ifindex, from.UTC(), to.UTC())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []IfaceSample
	for rows.Next() {
		var t time.Time
		var r IfaceSample
		var cov uint16
		if err := rows.Scan(&t, &r.In, &r.Out, &cov); err != nil {
			return nil, err
		}
		r.At, r.Cover = t.UTC().UnixMilli(), int(cov)
		out = append(out, r)
	}
	return out, rows.Err()
}

// foldIfaceTick folds the interface buckets once for each 5-minute mark.
func (s *Store) foldIfaceTick(now time.Time) {
	m := now.UTC().Truncate(if5Step)
	if !m.After(s.ifLast) {
		return
	}
	if err := s.foldIfaceSamples(now); err != nil {
		log.Printf("store: interface samples: %v", err)
		return
	}
	s.ifLast = m
}

// FoldInterfaceSamples folds the buckets that have ended by now; the
// background folder does this on its own, once for each 5-minute mark.
func (s *Store) FoldInterfaceSamples(now time.Time) error { return s.foldIfaceSamples(now) }
