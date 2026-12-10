package store

import (
	"testing"
	"time"
)

// The partial summary rows of a sealed hour become one row per key, and
// every total stays what it was.
func TestSealCompactsSummaries(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	hour := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	// sixty one-minute writes for the same host and dimension, as the
	// pipeline makes them
	for m := 0; m < 60; m++ {
		ts := map[TSKey]*Counters{{TS: hour.Add(time.Duration(m) * time.Minute), App: "https"}: {Bytes: 10, Wire: 12, Pkts: 1, Flows: 1}}
		host := map[HostKey]*Counters{
			{TS: hour, IP: "10.0.0.5", Role: 1, Internal: true}:     {Bytes: 10, Wire: 12, Pkts: 1, Flows: 1},
			{TS: hour, IP: "203.0.113.9", Role: 2, Internal: false}: {Bytes: 10, Wire: 12, Pkts: 1, Flows: 1},
		}
		dim := map[DimKey]*Counters{{TS: hour, Dim: "country", Val: "JP"}: {Bytes: 10, Wire: 12, Pkts: 1, Flows: 1}}
		if err := s.AppendRollups(ts, host, dim); err != nil {
			t.Fatal(err)
		}
	}
	// a flow row in that hour, so the seal has something to seal
	if err := s.AppendRows([]Row{{TS: hour.Add(time.Minute), Src: "10.0.0.5", Dst: "203.0.113.9", Client: "10.0.0.5", Server: "203.0.113.9",
		Bytes: 10, Wire: 12, Pkts: 1, Flows: 1, Exporter: "10.0.0.1", Dir: DirOutbound}}); err != nil {
		t.Fatal(err)
	}
	count := func(q string) (n int64) {
		if err := s.DB.QueryRow(q).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}
	before := count(`SELECT sum(wire) FROM r_host`)
	if n := count(`SELECT count(*) FROM r_host`); n != 120 {
		t.Fatalf("%d host rows before the seal, want 120", n)
	}
	if err := s.Seal(time.Now()); err != nil {
		t.Fatal(err)
	}
	if n := count(`SELECT count(*) FROM r_host`); n != 2 {
		t.Errorf("%d host rows after the seal, want 2", n)
	}
	if n := count(`SELECT count(*) FROM r_dim WHERE dim = 'country'`); n != 1 {
		t.Errorf("%d country rows after the seal, want 1", n)
	}
	if n := count(`SELECT count(*) FROM r_ts`); n != 60 {
		t.Errorf("%d time rows after the seal, want 60 (one per minute)", n)
	}
	if after := count(`SELECT sum(wire) FROM r_host`); after != before {
		t.Errorf("host bytes %d after, %d before", after, before)
	}
	if w := count(`SELECT sum(wire) FROM r_dim WHERE dim = 'country'`); w != 720 {
		t.Errorf("country bytes %d, want 720", w)
	}
}
