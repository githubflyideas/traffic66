package store

import (
	"fmt"
	"sort"
	"strings"
	"testing"
	"time"
)

// billDump is r_bill canonicalised: partial rows of one pair of
// addresses summed, so two stores that folded the same records in
// different chunks compare equal exactly when their summaries agree.
func billDump(t *testing.T, s *Store) string {
	t.Helper()
	rows, err := s.DB.Query(`SELECT ts, dup, src, dst, sum(wire) FROM r_bill GROUP BY ALL`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var lines []string
	for rows.Next() {
		var ts time.Time
		var dup bool
		var src, dst string
		var w uint64
		if err := rows.Scan(&ts, &dup, &src, &dst, &w); err != nil {
			t.Fatal(err)
		}
		lines = append(lines, fmt.Sprintf("%s|%v|%s|%s|%d", ts.Format("2006-01-02 15:04"), dup, src, dst, w))
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

// The billing summaries a store ends up with must not depend on how
// the work was split between the folder and the seals: folded a few
// minutes at a time as the data settled, folded by the seals alone,
// or folded in one pass over the hot table, the summaries of the
// same records are the same rows — a bill is written from them.
func TestBillFoldAndSealAgree(t *testing.T) {
	base := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	rows := foldFixture(base)
	end := base.Add(6 * time.Hour)

	one := openFoldStore(t)
	defer one.Close()
	if err := one.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	tx, err := one.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if err := one.foldTx(tx, time.Time{}, end); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	want := billDump(t, one)
	if want == "" {
		t.Fatal("one fold produced no billing summaries")
	}

	sealed := openFoldStore(t)
	defer sealed.Close()
	if err := sealed.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	for _, now := range []time.Time{base.Add(2 * time.Hour), base.Add(4 * time.Hour), end} {
		if err := sealed.Seal(now); err != nil {
			t.Fatal(err)
		}
	}
	if got := billDump(t, sealed); got != want {
		t.Fatalf("seal-only summaries differ from one fold:\n%s\n---\n%s", got, want)
	}

	both := openFoldStore(t)
	defer both.Close()
	if err := both.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	for _, now := range []time.Time{base.Add(time.Hour), base.Add(2 * time.Hour)} {
		if err := both.foldOnce(now); err != nil {
			t.Fatal(err)
		}
		if err := both.foldOnce(now); err != nil { // again: a no-op
			t.Fatal(err)
		}
	}
	if err := both.Seal(base.Add(3 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := both.foldOnce(base.Add(5 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := both.Seal(end); err != nil {
		t.Fatal(err)
	}
	if got := billDump(t, both); got != want {
		t.Fatalf("fold+seal summaries differ from one fold:\n%s\n---\n%s", got, want)
	}
}

// A record that arrives after its minute was folded is counted when
// its hour is sealed, in the billing summaries as in the
// conversation ones: the seal rebuilds the hours it touches from
// the records.
func TestBillCountsLateRowsAtSeal(t *testing.T) {
	base := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	s := openFoldStore(t)
	defer s.Close()
	rows := foldFixture(base)
	if err := s.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	if err := s.foldOnce(base.Add(2 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	late := rows[0]
	late.Wire, late.Bytes = 7777, 5555
	wireOf := func() uint64 {
		var w uint64
		err := s.DB.QueryRow(`SELECT coalesce(sum(wire), 0) FROM r_bill
			WHERE ts = ? AND src = ? AND dst = ? AND dup = ?`,
			late.TS.Truncate(billStep), keyOf(late.Src, late.CliInt), keyOf(late.Dst, late.SrvInt), late.Dup).Scan(&w)
		if err != nil {
			t.Fatal(err)
		}
		return w
	}
	before := wireOf()
	if err := s.AppendRows([]Row{late}); err != nil {
		t.Fatal(err)
	}
	if err := s.foldOnce(base.Add(3 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := wireOf(); got != before {
		t.Fatalf("the fold counted a late record: wire %d, want %d (it is counted at the seal)", got, before)
	}
	if err := s.Seal(base.Add(6 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := wireOf(); got != before+7777 {
		t.Fatalf("the seal did not count the late record: wire %d, want %d", got, before+7777)
	}
}

// An installation from before the billing summaries existed: its
// flow files are summarised by the backfill at the first open, the
// whole of them, and the folder then takes up from the watermark
// without counting anything twice.
func TestBillBackfillCoversFiles(t *testing.T) {
	dir := t.TempDir()
	base := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	rows := foldFixture(base)

	// build the "old" installation with the current code, then take
	// the billing summaries and their mark away again
	old, err := Open(Options{Dir: dir, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	old.stopFold()
	if err := old.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	if err := old.Seal(base.Add(6 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	want := billDump(t, old)
	if _, err := old.DB.Exec(`DELETE FROM r_bill`); err != nil {
		t.Fatal(err)
	}
	if _, err := old.DB.Exec(`DELETE FROM meta WHERE k = ?`, billKey); err != nil {
		t.Fatal(err)
	}
	if err := old.Close(); err != nil {
		t.Fatal(err)
	}

	s2, err := Open(Options{Dir: dir, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s2.Close()
	s2.stopFold()
	for i := 0; i < 200 && !s2.billReady.Load(); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	if !s2.billReady.Load() {
		t.Fatal("the backfill did not finish")
	}
	if got := billDump(t, s2); got != want {
		t.Fatalf("backfilled summaries differ from the sealed ones:\n%s\n---\n%s", got, want)
	}
	if bs := s2.billStart(); !bs.Equal(base) {
		t.Fatalf("billing summaries reach back to %v, want %v", bs, base)
	}
	// folding on from the watermark counts nothing twice
	if err := s2.foldOnce(base.Add(6 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := billDump(t, s2); got != want {
		t.Fatalf("folding after the backfill counted rows twice:\n%s\n---\n%s", got, want)
	}
}

// keyOf is how a billing row names an end: itself when it is ours,
// billOther when it is not.
func keyOf(a string, ours bool) string {
	if ours {
		return a
	}
	return billOther
}

// A billing row names the ends that are ours and stands billOther for
// the rest, so the table is as wide as our addresses and not as wide as
// the number of remote addresses that talked to them: a thousand
// different remote users of one VIP are the same two rows. An address
// the inventory names is ours too, inside a network or not; a flow
// between two addresses that are not ours is not kept at all.
func TestBillKeepsOnlyOurEnds(t *testing.T) {
	base := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	s := openFoldStore(t)
	defer s.Close()
	vip, named, stranger := "203.0.113.10", "203.0.113.20", "203.0.113.30"
	if err := s.SetTracked([]string{named}); err != nil {
		t.Fatal(err)
	}
	var rows []Row
	mk := func(i int, src, dst string, cliInt, srvInt bool) Row {
		return Row{TS: base.Add(time.Duration(i) * time.Millisecond), Src: src, Dst: dst, Client: src, Server: dst,
			CliInt: cliInt, SrvInt: srvInt, Bytes: 100, Wire: 100, Pkts: 1, Flows: 1, Exporter: "10.0.0.1", Dir: DirTransit}
	}
	for i := 0; i < 1000; i++ {
		u := fmt.Sprintf("198.51.%d.%d", i/250, i%250+1)
		rows = append(rows, mk(i, u, vip, false, true), mk(i, vip, u, true, false))
	}
	rows = append(rows,
		mk(1, "198.51.100.1", named, false, false),    // named by the inventory, in no network
		mk(2, "198.51.100.1", stranger, false, false), // nobody's
		mk(3, "198.51.100.1", "198.51.100.2", false, false))
	if err := s.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	if err := s.foldOnce(base.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got := billDump(t, s)
	want := strings.Join([]string{
		"2026-01-05 12:00|false|*|203.0.113.10|100000",
		"2026-01-05 12:00|false|*|203.0.113.20|100",
		"2026-01-05 12:00|false|203.0.113.10|*|100000",
	}, "\n")
	if got != want {
		t.Fatalf("billing rows:\n%s\nwant:\n%s", got, want)
	}
}

// With TrackAll in the list (an inventory with no networks), every
// address is kept by name, as before the rule.
func TestBillTrackAllKeepsEveryAddress(t *testing.T) {
	base := time.Date(2026, 1, 5, 12, 0, 0, 0, time.UTC)
	s := openFoldStore(t)
	defer s.Close()
	if err := s.SetTracked([]string{TrackAll}); err != nil {
		t.Fatal(err)
	}
	r := Row{TS: base, Src: "198.51.100.1", Dst: "203.0.113.30", Client: "198.51.100.1", Server: "203.0.113.30",
		Bytes: 100, Wire: 100, Pkts: 1, Flows: 1, Exporter: "10.0.0.1", Dir: DirTransit}
	if err := s.AppendRows([]Row{r}); err != nil {
		t.Fatal(err)
	}
	if err := s.foldOnce(base.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got, want := billDump(t, s), "2026-01-05 12:00|false|198.51.100.1|203.0.113.30|100"; got != want {
		t.Fatalf("billing rows:\n%s\nwant:\n%s", got, want)
	}
}

// A store written by the hourly version has billing rows an hour wide and
// no mark. Opened by this one it gets the next hour as the mark: a range
// that reaches back before it is read by the hour, one after it by five
// minutes; and a fresh store has no mark, every row five minutes wide.
func TestBillMarkSeparatesTheHourlyRows(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(Options{Dir: dir, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	if !s.bill5From().IsZero() {
		t.Fatalf("a fresh store has the mark %v", s.bill5From())
	}
	old := time.Now().UTC().Add(-72 * time.Hour).Truncate(time.Hour)
	if _, err := s.DB.Exec(`INSERT INTO r_bill VALUES (?, false, '203.0.113.10', '198.51.100.7', 5000)`, old); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`DELETE FROM meta WHERE k = ?`, bill5Key); err != nil {
		t.Fatal(err)
	}
	s.Close()
	s, err = Open(Options{Dir: dir, Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mark := s.bill5From()
	if want := time.Now().UTC().Truncate(time.Hour).Add(time.Hour); !mark.Equal(want) {
		t.Fatalf("mark %v, want %v", mark, want)
	}
	before := Query{From: old, To: old.Add(time.Hour)}
	after := Query{From: mark, To: mark.Add(time.Hour)}
	if got := s.billFineStep(before, true); got != time.Hour {
		t.Errorf("a range before the mark reads %v, want 1h", got)
	}
	if got := s.billFineStep(after, true); got != 5*time.Minute {
		t.Errorf("a range after the mark reads %v, want 5m", got)
	}
	if got := s.billFineStep(before, false); got != 5*time.Minute {
		t.Errorf("the records have the minutes: %v, want 5m", got)
	}
}

// Deleting the billing data from before the mark deletes every hourly
// row, so the mark goes and every range is read by five minutes.
func TestPurgeBillingClearsTheMark(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	mark := time.Now().UTC().Truncate(time.Hour)
	if err := s.setBill5From(mark); err != nil {
		t.Fatal(err)
	}
	if _, err := s.PurgeBilling(mark.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if !s.bill5From().Equal(mark) {
		t.Fatal("a purge that left hourly rows cleared the mark")
	}
	if _, err := s.PurgeBilling(mark); err != nil {
		t.Fatal(err)
	}
	if !s.bill5From().IsZero() {
		t.Fatalf("mark %v left after every hourly row was deleted", s.bill5From())
	}
}
