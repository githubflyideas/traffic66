package store

import (
	"testing"
	"time"
)

func TestIfaceSamples(t *testing.T) {
	st, err := Open(Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	// a poll a minute, 1,000,000 bytes in and 500,000 out a minute; the
	// counter resets at minute 17 and the poller is silent from 21 to 25
	var in, out uint64
	for m := 0; m <= 40; m++ {
		switch {
		case m == 17:
			in, out = 0, 0
		case m >= 21 && m < 25:
			in += 1_000_000
			out += 500_000
			continue
		default:
			in += 1_000_000
			out += 500_000
		}
		if err := st.AppendCounter(base.Add(time.Duration(m)*time.Minute), "10.0.0.1", 3, 1e9, in, out, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	now := base.Add(41 * time.Minute)
	if err := st.foldIfaceSamples(now); err != nil {
		t.Fatal(err)
	}
	rows, err := st.IfaceSamples("10.0.0.1", 3, base, base.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	// buckets at 0, 5, ..., 35 have ended by minute 40
	if len(rows) != 8 {
		t.Fatalf("%d buckets: %+v", len(rows), rows)
	}
	// an ordinary bucket: five minutes of the steady rate, fully covered
	if r := rows[1]; r.In != 5_000_000 || r.Out != 2_500_000 || r.Cover != 300 {
		t.Errorf("steady bucket %+v", r)
	}
	// the bucket with the counter reset and the silence is not covered whole
	if r := rows[3]; r.Cover >= 300 {
		t.Errorf("a bucket with a counter reset reads as fully covered: %+v", r)
	}
	// folding again adds nothing, and a later fold continues from where this stopped
	if err := st.foldIfaceSamples(now); err != nil {
		t.Fatal(err)
	}
	again, _ := st.IfaceSamples("10.0.0.1", 3, base, base.Add(time.Hour))
	if len(again) != len(rows) {
		t.Fatalf("a second fold changed %d buckets to %d", len(rows), len(again))
	}
}
