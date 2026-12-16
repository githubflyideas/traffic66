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

// A bucket is not written until a reading past its end is in: polled
// off the mark, the delta that crosses the bucket's end would otherwise
// be lost to it for good.
func TestIfaceSampleWaitsForTheCrossingReading(t *testing.T) {
	st, err := Open(Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	poll := func(m int) {
		at := base.Add(time.Duration(m)*time.Minute + 30*time.Second)
		if err := st.AppendCounter(at, "10.0.0.1", 3, 1e9, uint64(m+1)*1_000_000, 0, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
	for m := 0; m <= 4; m++ { // the last reading is at 4:30, before the bucket ends
		poll(m)
	}
	if err := st.foldIfaceSamples(base.Add(5*time.Minute + 10*time.Second)); err != nil {
		t.Fatal(err)
	}
	if rows, _ := st.IfaceSamples("10.0.0.1", 3, base, base.Add(time.Hour)); len(rows) != 0 {
		t.Fatalf("a bucket was written before its end was read: %+v", rows)
	}
	for m := 5; m <= 11; m++ {
		poll(m)
	}
	if err := st.foldIfaceSamples(base.Add(10*time.Minute + 50*time.Second)); err != nil {
		t.Fatal(err)
	}
	rows, _ := st.IfaceSamples("10.0.0.1", 3, base, base.Add(time.Hour))
	if len(rows) != 2 {
		t.Fatalf("%d buckets: %+v", len(rows), rows)
	}
	// 0:30 to 5:00 is 4.5 minutes of 1 MB a minute; 5:00 to 10:00 is five
	if rows[0].In != 4_500_000 || rows[1].In != 5_000_000 || rows[1].Cover != 300 {
		t.Errorf("buckets %+v", rows)
	}
}

// An interface whose counters stopped days ago does not stop the others
// being folded, and is not read back to where it stopped.
func TestIfaceSampleStaleInterface(t *testing.T) {
	st, err := Open(Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for m := 0; m <= 10; m++ {
		st.AppendCounter(base.Add(time.Duration(m)*time.Minute), "10.0.0.1", 9, 1e9, uint64(m)*1000, 0, 0, 0)
	}
	if err := st.foldIfaceSamples(base.Add(11 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	later := base.Add(72 * time.Hour)
	for m := 0; m <= 10; m++ {
		st.AppendCounter(later.Add(time.Duration(m)*time.Minute), "10.0.0.1", 3, 1e9, uint64(m)*1000, 0, 0, 0)
	}
	if err := st.foldIfaceSamples(later.Add(11 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	if rows, _ := st.IfaceSamples("10.0.0.1", 3, later, later.Add(time.Hour)); len(rows) != 2 {
		t.Fatalf("live interface: %+v", rows)
	}
	if rows, _ := st.IfaceSamples("10.0.0.1", 9, base, later.Add(time.Hour)); len(rows) != 2 {
		t.Fatalf("stale interface: %+v", rows)
	}
}
