package pipeline

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/store"
)

// minuteSetup: a pipeline whose summaries by dimension are kept by the
// minute from `from` on, fed by feed().
func minuteSetup(t *testing.T, from time.Time) (*Pipeline, *store.Store) {
	st, err := store.Open(store.Options{Dir: t.TempDir(), RawDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	inv := enrich.NewInventory()
	inv.Parse("net 203.0.113.0/28 DMZ\n")
	return New(Config{MinuteDimsFrom: from}, st, inv, enrich.NewASNDB(), enrich.NewThreats()), st
}

// feedMinutes: flows over the five hours before end, of every kind the
// summaries split by: protocols, ports, directions, two devices, a flow
// that covers several minutes, and the same flow seen by two devices.
func feedMinutes(p *Pipeline, end time.Time) {
	e1, e2 := netip.MustParseAddr("10.0.0.1"), netip.MustParseAddr("10.0.0.2")
	var recs []flow.Record
	for m := 1; m < 5*60; m++ {
		ts := end.Add(-time.Duration(m) * time.Minute)
		src := netip.AddrFrom4([4]byte{10, 1, byte(m % 3), byte(m % 7)})
		dst := netip.AddrFrom4([4]byte{198, 51, 100, byte(m % 5)})
		if m%4 == 0 {
			dst = netip.MustParseAddr("203.0.113.5")
		}
		if m%6 == 0 {
			src, dst = dst, src
		}
		dur := time.Duration(m%5) * 50 * time.Second
		r := flow.Record{Start: ts.Add(7 * time.Second), End: ts.Add(7*time.Second + dur), Src: src, Dst: dst, SrcPort: 50000,
			DstPort: uint16(443 + m%4), Proto: []uint8{6, 17, 1}[m%3], Bytes: uint64(1000 + 37*m), Packets: uint64(3 + m%11),
			SrcAS: uint32(64500+m%3) * uint32(min(m%7, 1)), DstAS: uint32(64600+m%4) * uint32(min(m%7, 1)), Mult: 1, SamplingKnown: true, Exporter: e1, Source: flow.SrcNetFlow9}
		recs = append(recs, r)
		if m%5 == 0 { // the same flow, reported by a second device
			r.Exporter = e2
			recs = append(recs, r)
		}
	}
	p.Ingest(recs)
}

// topKey: the whole result, as a set (rows that tie come in either order).
func topKey(r []store.TopRow, dim string) string {
	l := make([]string, 0, len(r))
	for _, x := range r {
		if dim == "asn" && x.Key == "0" { // the summaries keep no row for "no AS", before or after this
			continue
		}
		l = append(l, fmt.Sprintf("%s|%s|%d|%d|%d|%d", x.Key, x.Extra, x.Bytes, x.Wire, x.Pkts, x.Flows))
	}
	sort.Strings(l)
	return strings.Join(l, "\n")
}

var minuteDimNames = []string{"app", "port", "country", "proto", "dir", "exporter", "segment", "encap", "vlan", "asn"}

// compareMinuteDims: for each dimension the minute summaries answer the
// same as the records do (a negative filter that excludes nothing keeps
// the summaries out of it), for ranges that start and end anywhere.
func compareMinuteDims(t *testing.T, st *store.Store, ranges [][2]time.Time, wantMinute bool) {
	t.Helper()
	none := []store.Filter{{Field: "exporter", Neg: true, Value: "9.9.9.9"}}
	for _, rg := range ranges {
		for _, dim := range minuteDimNames {
			for _, by := range []string{"wire", "bytes", "pkts", "flows"} {
				q := store.Query{From: rg[0], To: rg[1]}
				got, err := st.TopNBy(q, dim, 1000, by)
				if err != nil {
					t.Fatal(err)
				}
				if dim == "asn" && wantMinute && !rg[0].Before(st.MinuteDimsFrom()) {
					for _, x := range got {
						if x.Key == "0" {
							t.Fatalf("a row for no AS in the summary read by the minute")
						}
					}
				}
				q.Filters = none
				want, err := st.TopNBy(q, dim, 1000, by)
				if err != nil {
					t.Fatal(err)
				}
				if topKey(got, dim) != topKey(want, dim) {
					t.Fatalf("%s by %s over %s..%s differs:\n%s\nwant (records):\n%s", dim, by,
						rg[0].Format("15:04:05"), rg[1].Format("15:04:05"), topKey(got, dim), topKey(want, dim))
				}
			}
		}
	}
}

func TestMinuteDimsAgreeWithRecords(t *testing.T) {
	end := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour).Add(17 * time.Minute) // settled, unaligned
	mark := end.Add(-5 * time.Hour)
	p, st := minuteSetup(t, mark)
	p.Recover(time.Now())
	feedMinutes(p, end)
	p.FlushRows()
	if err := st.Seal(end.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	p.FlushRollups()
	w := st.MinuteDimsFrom()
	if w.Before(mark) || w.After(mark.Add(time.Hour)) {
		t.Fatalf("mark %v", w)
	}
	from := w
	mins := func(a, b int) [2]time.Time {
		return [2]time.Time{from.Add(time.Duration(a) * time.Minute), from.Add(time.Duration(b) * time.Minute)}
	}
	r := [][2]time.Time{
		mins(0, 60), mins(7, 53), mins(61, 62), mins(13, 200), mins(0, 250),
		{from.Add(10*time.Minute + 20*time.Second), from.Add(95*time.Minute + 40*time.Second)},
	}
	compareMinuteDims(t, st, r, true)
	// the minute rows are what answered: at least one range reads them
	var n int
	st.DB.QueryRow(`SELECT count(*) FROM r_dim WHERE dim = 'app' AND ts >= ? AND date_part('minute', ts) <> 0`, from).Scan(&n)
	if n == 0 {
		t.Fatal("no minute rows were written")
	}
}

// A range that ends now: its last minutes are not in the summaries yet and
// are read from the records, so it is complete.
func TestMinuteDimsLiveEdge(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Minute)
	mark := now.Add(-4 * time.Hour)
	p, st := minuteSetup(t, mark)
	p.Recover(time.Now())
	feedMinutes(p, now.Add(time.Minute)) // the last row is the minute before now
	p.FlushRows()
	// the summaries are written for the minutes sealed so far only
	p.FlushRollups()
	w := st.MinuteDimsFrom()
	r := [][2]time.Time{
		{w.Add(5 * time.Minute), now.Add(30 * time.Second)},
		{w.Add(90 * time.Minute), now.Add(2 * time.Minute)},
		{now.Add(-20 * time.Minute), now.Add(time.Minute)},
	}
	compareMinuteDims(t, st, r, true)
}

// The rebuild after a crash keeps the minute rows: the same summaries as
// before, and the same answers.
func TestMinuteDimsRebuildKeepsMinutes(t *testing.T) {
	end := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour).Add(23 * time.Minute)
	p, st := minuteSetup(t, end.Add(-5*time.Hour))
	p.Recover(time.Now())
	feedMinutes(p, end)
	p.FlushRows()
	if err := st.Seal(end.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	p.FlushRollups()
	w := st.MinuteDimsFrom()
	// the minute rows from the mark, and the hours before it (the hour the
	// switch fell in holds rows of either kind, which add up the same)
	dump := func() string {
		var b strings.Builder
		for _, q := range []string{
			`SELECT ts, dim, val, sum(bytes), sum(wire), sum(pkts), sum(flows) FROM r_dim WHERE ts >= ? AND dim NOT IN ('obsif','obsunk') GROUP BY ALL ORDER BY ALL`,
			`SELECT date_trunc('hour', ts), dim, val, sum(bytes), sum(wire), sum(pkts), sum(flows) FROM r_dim WHERE ts < ? AND dim NOT IN ('obsif','obsunk') GROUP BY ALL ORDER BY ALL`,
		} {
			rows, err := st.DB.Query(q, w)
			if err != nil {
				t.Fatal(err)
			}
			for rows.Next() {
				var ts time.Time
				var d, v string
				var a, c, e, f uint64
				rows.Scan(&ts, &d, &v, &a, &c, &e, &f)
				fmt.Fprintln(&b, ts.UTC(), d, v, a, c, e, f)
			}
			rows.Close()
		}
		return b.String()
	}
	want := dump()
	if _, err := st.DB.Exec(`DELETE FROM r_dim WHERE ts >= ?`, w); err != nil {
		t.Fatal(err)
	}
	if dump() == want {
		t.Fatal("setup: nothing was lost")
	}
	if _, err := st.RebuildRecentRollups(end.Add(2 * time.Hour)); err != nil {
		t.Fatal(err)
	}
	if got := dump(); got != want {
		t.Fatalf("rebuilt summaries differ")
	}
	compareMinuteDims(t, st, [][2]time.Time{{w.Add(11 * time.Minute), w.Add(200 * time.Minute)}}, true)
}

// Retention folds the minute rows of hours the records no longer cover and
// moves the mark; ranges across it, before it and after it give what the
// records (while they are there) or the hours give.
func TestMinuteDimsCompaction(t *testing.T) {
	end := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour).Add(23 * time.Minute)
	p, st := minuteSetup(t, end.Add(-5*time.Hour))
	p.Recover(time.Now())
	feedMinutes(p, end)
	p.FlushRows()
	if err := st.Seal(end.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	p.FlushRollups()
	w := st.MinuteDimsFrom()
	// totals per hour and dimension before the fold
	hourly := func() string {
		rows, err := st.DB.Query(`SELECT date_trunc('hour', ts), dim, val, sum(bytes), sum(wire), sum(pkts), sum(flows) FROM r_dim WHERE dim NOT IN ('obsif','obsunk') GROUP BY ALL ORDER BY ALL`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var b strings.Builder
		for rows.Next() {
			var ts time.Time
			var d, v string
			var a, c, e, f uint64
			rows.Scan(&ts, &d, &v, &a, &c, &e, &f)
			fmt.Fprintln(&b, ts.UTC(), d, v, a, c, e, f)
		}
		return b.String()
	}
	before := hourly()
	cut := w.Add(2*time.Hour + 30*time.Minute)
	// the mark moves by what retention keeps: RawDays before now = cut
	hours := [][2]time.Time{{w, w.Add(time.Hour)}, {w.Add(time.Hour), w.Add(2 * time.Hour)}, {w, w.Add(2 * time.Hour)}}
	snap := func() string {
		var b strings.Builder
		for _, rg := range hours {
			for _, dim := range minuteDimNames {
				r, err := st.TopNBy(store.Query{From: rg[0], To: rg[1]}, dim, 1000, "wire")
				if err != nil {
					t.Fatal(err)
				}
				b.WriteString(topKey(r, dim) + "\n")
			}
		}
		return b.String()
	}
	hoursBefore := snap()
	if err := st.Retain(cut.AddDate(0, 0, 30)); err != nil {
		t.Fatal(err)
	}
	if snap() != hoursBefore {
		t.Fatal("whole hours before the mark changed with the fold")
	}
	if got := st.MinuteDimsFrom(); !got.Equal(w.Add(2 * time.Hour)) {
		t.Fatalf("mark %v want %v", got, w.Add(2*time.Hour))
	}
	if after := hourly(); after != before {
		t.Fatal("folding changed the totals of an hour")
	}
	var n int
	st.DB.QueryRow(`SELECT count(*) FROM r_dim WHERE dim = 'app' AND ts >= ? AND ts < ? AND date_part('minute', ts) <> 0`, w, w.Add(2*time.Hour)).Scan(&n)
	if n != 0 {
		rows, _ := st.DB.Query(`SELECT ts, dim, count(*) FROM r_dim WHERE ts >= ? AND ts < ? AND date_part('minute', ts) <> 0 GROUP BY ALL ORDER BY ALL LIMIT 5`, w, w.Add(2*time.Hour))
		for rows.Next() {
			var ts time.Time
			var d string
			var c int
			rows.Scan(&ts, &d, &c)
			t.Log(ts, d, c)
		}
		t.Fatalf("%d minute rows left before the mark (mark %v)", n, st.MinuteDimsFrom())
	}
	// ranges before, across and after the mark: whole hours before it are exact
	compareMinuteDims(t, st, [][2]time.Time{
		{w.Add(2*time.Hour + 7*time.Minute), w.Add(4*time.Hour + 33*time.Minute)},
	}, true)
}

// Data from before the switch is kept by the hour, as older versions wrote
// it. A range that starts before the mark is answered as it was, by the
// hours, and still agrees with the records.
func TestMinuteDimsRangeStartingBeforeTheMark(t *testing.T) {
	end := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour).Add(41 * time.Minute)
	p, st := minuteSetup(t, end.Add(-3*time.Hour))
	p.Recover(time.Now())
	feedMinutes(p, end)
	p.FlushRows()
	if err := st.Seal(end.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	p.FlushRollups()
	w := st.MinuteDimsFrom()
	// what an older version wrote: the rows before the mark, by the hour
	for _, q := range []string{
		`CREATE TEMP TABLE old_dim AS SELECT date_trunc('hour', ts) AS ts, dim, val, sum(bytes)::UBIGINT AS bytes, sum(wire)::UBIGINT AS wire,
			sum(pkts)::UBIGINT AS pkts, sum(flows)::UBIGINT AS flows FROM r_dim WHERE ts < ? AND dim NOT IN ('obsif','obsunk') GROUP BY ALL`,
		`DELETE FROM r_dim WHERE ts < ? AND dim NOT IN ('obsif','obsunk')`,
		`INSERT INTO r_dim SELECT * FROM old_dim`,
	} {
		if _, err := st.DB.Exec(q, w); err != nil {
			t.Fatal(err)
		}
	}
	compareMinuteDims(t, st, [][2]time.Time{
		{w.Add(-30 * time.Minute), w.Add(50 * time.Minute)},
		{w.Add(-time.Hour), w.Add(time.Hour)},
		{w.Add(-90 * time.Minute), w.Add(30 * time.Minute)},
		{w, w.Add(2 * time.Hour)},
	}, true)
}
