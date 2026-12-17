package store

import (
	"testing"
	"time"
)

// An hour of r_host keeps the largest remote addresses of each role and
// folds the rest into '*' rows with exact sums; our own addresses are
// never folded, and a second pass changes nothing.
func TestTrimHostHourKeepsTotals(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir(), Threads: 2, RawDays: 7, RollupDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.stopFold()
	h := time.Date(2026, 1, 1, 5, 0, 0, 0, time.UTC)
	// written as text: a time.Time is bound as a TIMESTAMPTZ, which the
	// cast to the column's TIMESTAMP shifts by the session's time zone
	hs := h.Format("2006-01-02 15:04:05")
	n := 2*hostHourTop + 3000
	for part := 0; part < 2; part++ {
		for _, role := range []int{1, 2} {
			if _, err := s.DB.Exec(`INSERT INTO r_host SELECT ?::TIMESTAMP, 'r' || i, ?, false, i + 1, i + 1, 1, 1 FROM range(?) t(i)`, hs, role, n); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := s.DB.Exec(`INSERT INTO r_host SELECT ?::TIMESTAMP, 'ours' || i, 1, true, 5, 5, 1, 1 FROM range(100) t(i)`, hs); err != nil {
			t.Fatal(err)
		}
	}
	sum := func() [4]int64 {
		var r [4]int64
		if err := s.DB.QueryRow(`SELECT sum(bytes)::BIGINT, sum(wire)::BIGINT, sum(pkts)::BIGINT, sum(flows)::BIGINT FROM r_host`).
			Scan(&r[0], &r[1], &r[2], &r[3]); err != nil {
			t.Fatal(err)
		}
		return r
	}
	before := sum()
	for i := 0; i < 2; i++ {
		s.wmu.Lock()
		err := s.trimHostHour(h)
		s.wmu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		if got := sum(); got != before {
			t.Fatalf("pass %d: totals %v, want %v", i, got, before)
		}
		var ext, stars, ours, top int64
		s.DB.QueryRow(`SELECT count(*) FILTER (NOT internal), count(*) FILTER (ip = '*'), count(*) FILTER (internal),
			count(*) FILTER (ip = 'r' || ?) FROM r_host`, n-1).Scan(&ext, &stars, &ours, &top)
		if ext != 2*hostHourTop+2 || stars != 2 || ours != 200 || top != 2 {
			t.Fatalf("pass %d: remote %d (want %d), '*' %d, ours %d (want 200), largest %d (want 2)", i, ext, 2*hostHourTop+2, stars, ours, top)
		}
	}
}
