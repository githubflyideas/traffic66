package store

import (
	"testing"
	"time"
)

// An hour of r_conv keeps its largest conversations and the flagged
// ones, and folds the rest into '*' rows whose sums are exact: no
// total changes. Trimming again changes nothing.
func TestTrimConvHourKeepsTotals(t *testing.T) {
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
	n := convHourTop + 5000
	// conversation i has wire i+1; every 1000th below the cut is flagged;
	// each one is split into two partial rows, as the folder writes them
	for part := 0; part < 2; part++ {
		if _, err := s.DB.Exec(`INSERT INTO r_conv SELECT ?::TIMESTAMP, 'x', false, 'c' || i, 's' || i, 0, 0, 443, 6, '', 'ZZ',
			CASE WHEN i % 1000 = 0 AND i < 5000 THEN 'bad' ELSE '' END, 0, false, false, i + 1, i + 1, 1, 1
			FROM range(?) t(i)`, hs, n); err != nil {
			t.Fatal(err)
		}
	}
	type tot struct{ b, w, p, f int64 }
	sum := func() tot {
		var r tot
		if err := s.DB.QueryRow(`SELECT sum(bytes)::BIGINT, sum(wire)::BIGINT, sum(pkts)::BIGINT, sum(flows)::BIGINT FROM r_conv`).
			Scan(&r.b, &r.w, &r.p, &r.f); err != nil {
			t.Fatal(err)
		}
		return r
	}
	before := sum()
	for i := 0; i < 2; i++ {
		s.wmu.Lock()
		err := s.trimConvHour(h)
		s.wmu.Unlock()
		if err != nil {
			t.Fatal(err)
		}
		if got := sum(); got != before {
			t.Fatalf("pass %d: totals %v, want %v", i, got, before)
		}
		var rows, stars, bad, top int64
		s.DB.QueryRow(`SELECT count(*), count(*) FILTER (client = '*'), count(*) FILTER (threat = 'bad'),
			count(*) FILTER (client = 'c' || ?) FROM r_conv`, n-1).Scan(&rows, &stars, &bad, &top)
		if rows > convHourTop+5+stars || stars == 0 || stars > 4 {
			t.Fatalf("pass %d: %d rows, %d of them '*'", i, rows, stars)
		}
		if bad != 5 || top != 1 {
			t.Fatalf("pass %d: flagged kept %d (want 5), largest kept %d (want 1)", i, bad, top)
		}
	}
}
