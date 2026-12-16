package store

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"
)

// The billing summaries: what the traffic statistics are answered
// from once the flow records of a range are gone.
//
// Billing judges every flow by both its ends — arriving at the set
// from outside it, sent by the set to outside it, or inside the set,
// where it counts once — and no summary by address keeps that: the
// per-address figures have already lost which flow a byte belonged
// to, and the inside traffic cannot be had back from them. The flow
// records keep it, but they are kept a week and a bill is written
// for a month, so the judgement's material is folded into r_bill as
// the minutes settle, under the same watermark as the conversation
// summaries: one row per hour and pair of addresses, the wire bytes
// of the flows between them, duplicates kept apart as the records
// keep them. The set itself is resolved when the bill is asked for,
// as it is against the records, so a product line edited today bills
// its whole history by its new membership, exactly as it did when
// the records answered.
//
// The fold, the seal's rebuild, the crash recovery and the upgrade
// backfill are the conversation summaries' own, shared: r_bill is
// written in the same transactions as r_conv, so the two can never
// disagree about which minutes are counted, and the billing figures
// of a range the summaries answer are the records' figures, neither
// more nor less.

var billSchema = []string{
	`CREATE TABLE IF NOT EXISTS r_bill (ts TIMESTAMP, dup BOOLEAN, src VARCHAR, dst VARCHAR, wire UBIGINT)`,
	// the addresses the inventory names (product VIPs, hosts) whose traffic
	// is kept by address whether or not an inventory network covers them
	`CREATE TABLE IF NOT EXISTS r_track (ip VARCHAR PRIMARY KEY)`,
}

// billKey is the meta key set once r_bill covers every flow file.
const billKey = "bill_v1"

// billStep is the width of the billing summaries' rows. The bill's 95th
// percentile is taken over five-minute points, the width bandwidth is
// commonly sold by; a row this wide can be added up to any wider bucket
// and not the other way round.
const billStep = 5 * time.Minute

// billOther stands for every address that is not ours in a billing row.
// A bill is judged by whether each end of a flow is in the billed set,
// and the set is made of our own addresses: what the other end is makes
// no difference, so it is not kept. Keeping it made the table as large
// as the number of (our address, remote address) pairs, which at 300G is
// tens of millions of rows an hour; without it the rows are one per
// address of ours and five minutes, and one per pair of addresses of
// ours. It sorts below every address key (see addrKeySQL), so no
// prefix of addresses contains it.
const billOther = "*"

// billInsert adds the flows in src (a table or subquery with the flow
// columns) to r_bill, one row per five minutes and pair of ends, where
// an end that is not ours is billOther. An address is ours when the
// pipeline found it inside the inventory's networks (cli_int, srv_int)
// or when the inventory names it (r_track). A flow with no end of ours
// carries nobody's bill and is left out. Partial rows are expected — the
// folder folds a few minutes at a time — and the queries sum them, as
// they do for the other summaries.
//
// An inventory with no networks of its own has nothing to call ours by
// but the addresses it names, and would lose the traffic of every
// address it does not name yet; the pipeline then puts trackAll in
// r_track and every address is kept, as before there was the rule.
func billInsert(src string) string {
	ours := func(end string) string {
		return fmt.Sprintf("((CASE WHEN %s = client THEN cli_int ELSE srv_int END) OR %s IN (SELECT ip FROM r_track) OR EXISTS (SELECT 1 FROM r_track WHERE ip = '%s'))", end, end, TrackAll)
	}
	so, do := ours("src"), ours("dst")
	return fmt.Sprintf(`INSERT INTO r_bill SELECT date_trunc('hour', ts) + to_minutes(%d * (minute(ts) // %d)), dup,
		CASE WHEN %s THEN src ELSE '%s' END, CASE WHEN %s THEN dst ELSE '%s' END,
		sum(CASE WHEN wire > %d THEN 0 ELSE wire END)::UBIGINT FROM %s WHERE %s OR %s GROUP BY ALL`,
		int(billStep.Minutes()), int(billStep.Minutes()), so, billOther, do, billOther, wrapLimit, src, so, do)
}

// TrackAll in the tracked list keeps every address in the billing
// summaries (see billInsert).
const TrackAll = "*"

// SetTracked replaces the set of addresses the billing summaries keep by
// address besides the ones inside the inventory's networks: the VIPs and
// hosts the inventory names. It takes effect for traffic folded from now
// on; what was folded before stays as it was folded.
func (s *Store) SetTracked(addrs []string) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM r_track`); err != nil {
		tx.Rollback()
		return err
	}
	seen := map[string]bool{}
	for _, a := range addrs {
		if a == "" || seen[a] {
			continue
		}
		seen[a] = true
		if _, err := tx.Exec(`INSERT INTO r_track VALUES (?)`, a); err != nil {
			tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// bill5Key is the meta key of the moment from which r_bill rows are five
// minutes wide. Rows from before it are what the version that kept the
// hour and every pair of addresses wrote: an hour wide, the remote ends in
// them. A range that reaches back before the mark is read by the hour.
const bill5Key = "bill5_from"

// bill5From is the mark, zero when every row is five minutes wide.
func (s *Store) bill5From() time.Time {
	n := s.bill5.Load()
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n).UTC()
}

func (s *Store) setBill5From(t time.Time) error {
	if t.Before(time.Unix(86400, 0)) {
		t = time.Time{}
	}
	if err := s.SetMeta(bill5Key, t.UTC().Format(time.RFC3339)); err != nil {
		return err
	}
	if t.IsZero() {
		s.bill5.Store(0)
	} else {
		s.bill5.Store(t.UnixNano())
	}
	return nil
}

// loadBill5 reads the mark at Open. A store that has billing rows and no
// mark was written by the hourly version: the mark is the next hour, the
// first one every row of which is a five-minute row.
func (s *Store) loadBill5() error {
	if m := s.Meta(bill5Key); m != "" {
		t, _ := time.Parse(time.RFC3339, m)
		return s.setBill5From(t)
	}
	var mark time.Time
	if !s.billStart().IsZero() {
		mark = time.Now().UTC().Truncate(time.Hour).Add(time.Hour)
	}
	return s.setBill5From(mark)
}

// billFineStep is the width of the buckets a billing query reads and its
// 95th percentile is taken over: five minutes, or an hour where the
// summaries are an hour wide (see bill5Key). The records have the minutes.
func (s *Store) billFineStep(q Query, summary bool) time.Duration {
	if summary && q.From.Before(s.bill5From()) {
		return time.Hour
	}
	return billStep
}

// billStart is the earliest hour the billing summaries reach back
// to, zero while there are none. The rows are five minutes wide; the
// hour they are in is what a range is answered from.
func (s *Store) billStart() time.Time {
	var t sql.NullTime
	if err := s.DB.QueryRow(`SELECT date_trunc('hour', min(ts)) FROM r_bill`).Scan(&t); err != nil || !t.Valid {
		return time.Time{}
	}
	return t.Time.UTC()
}

// rebuildBillHours rebuilds r_bill for every hour in [from, to] from
// the flow records, deleting what is there first. Sealing calls it
// for the hours it touched, beside rebuildConvHours: a record that
// arrived after its minute was folded is in the file the seal wrote,
// and the rebuild is what counts it. s.wmu must be held, and the
// segments must be loaded.
func (s *Store) rebuildBillHours(from, to time.Time) error {
	for h := from.UTC().Truncate(time.Hour); !h.After(to.UTC().Truncate(time.Hour)); h = h.Add(time.Hour) {
		if _, err := s.DB.Exec(`DELETE FROM r_bill WHERE ts >= ? AND ts < ?`, h, h.Add(time.Hour)); err != nil {
			return fmt.Errorf("rebuild billing summaries: %w", err)
		}
		src := fmt.Sprintf("(SELECT * FROM %s WHERE ts >= %s AND ts < %s)",
			s.Source(h, h.Add(time.Hour)), tsLiteral(h), tsLiteral(h.Add(time.Hour)))
		if _, err := s.DB.Exec(billInsert(src)); err != nil {
			return fmt.Errorf("rebuild billing summaries: %w", err)
		}
	}
	return s.rebuildSampleHours(from, to)
}

// buildBill fills r_bill from the flow files sealed before it
// existed, once per data directory, a file at a time like buildConv,
// and folds the hot rows behind the watermark with them: the folder
// folds from the watermark on and will not see those again, while
// the seal rebuilds their hours from the records either way. Until
// it is done, billing reads the flow records, as it did before there
// was a summary.
func (s *Store) buildBill(ctx context.Context) {
	defer func() {
		s.vmu.Lock()
		s.bStop = nil
		s.vmu.Unlock()
		s.bg.Done()
	}()
	// Start over, with sealing held off while the list is taken, the
	// way buildConv does: the files sealed from here on are folded
	// by the seal itself.
	s.wmu.Lock()
	if _, err := s.DB.Exec(`DELETE FROM r_bill`); err != nil {
		s.wmu.Unlock()
		log.Printf("store: billing summaries: %v", err)
		return
	}
	s.segMu.RLock()
	segs := append([]segment(nil), s.segCache...)
	s.segMu.RUnlock()
	w := s.foldWatermark()
	s.wmu.Unlock()
	t0 := time.Now()
	for _, g := range segs {
		if ctx.Err() != nil {
			return
		}
		if _, err := os.Stat(g.path); err != nil {
			continue
		}
		src := "(SELECT * FROM read_parquet('" + sqlPath(g.path) + "'))"
		if _, err := s.DB.Exec(billInsert(src)); err != nil {
			if ctx.Err() == nil {
				log.Printf("store: billing summaries of %s: %v", g.path, err)
			}
			return
		}
	}
	if !w.IsZero() {
		src := fmt.Sprintf("(SELECT * FROM hot WHERE ts < %s)", tsLiteral(w))
		if _, err := s.DB.Exec(billInsert(src)); err != nil {
			if ctx.Err() == nil {
				log.Printf("store: billing summaries of the hot table: %v", err)
			}
			return
		}
	}
	if err := s.SetMeta(billKey, time.Now().UTC().Format(time.RFC3339)); err != nil {
		log.Printf("store: billing summaries: %v", err)
		return
	}
	// everything in r_bill was just built from the records: five minutes
	if err := s.setBill5From(time.Time{}); err != nil {
		log.Printf("store: billing summaries: %v", err)
		return
	}
	s.billReady.Store(true)
	if len(segs) > 0 {
		log.Printf("store: summarised %d flow files for billing in %s", len(segs), time.Since(t0).Round(time.Second))
	}
}

// startBill builds the billing summaries of the flow files in the
// background.
func (s *Store) startBill() {
	ctx, stop := context.WithCancel(context.Background())
	s.vmu.Lock()
	s.bStop = stop
	s.vmu.Unlock()
	s.bg.Add(1)
	go s.buildBill(ctx)
}
