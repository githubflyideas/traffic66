package pipeline

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/store"
)

func oneFlow(exp netip.Addr, end time.Time) flow.Record {
	return flow.Record{Start: end, End: end, Src: netip.MustParseAddr("192.168.1.9"), Dst: netip.MustParseAddr("198.51.100.9"),
		SrcPort: 50000, DstPort: 443, Proto: 6, Bytes: 1000, Packets: 1, L2: true, Mult: 1, SamplingKnown: true,
		Exporter: exp, Source: flow.SrcSFlow, Direction: 255}
}

func wireOf(t *testing.T, st *store.Store, exp string, around time.Time) uint64 {
	t.Helper()
	tot, err := st.Totals(store.Query{From: around.Add(-time.Hour), To: around.Add(time.Hour), Filters: []store.Filter{{Field: "exporter", Value: exp}}})
	if err != nil {
		t.Fatal(err)
	}
	return tot.Wire
}

// Deleting data reaches the writes queued and not done yet: otherwise the
// writer puts back what was just deleted.
func TestForgetReachesQueuedWrites(t *testing.T) {
	p, st := setup(t)
	now := time.Now().UTC().Truncate(time.Minute)
	exp := netip.MustParseAddr("10.0.0.7")
	p.Ingest([]flow.Record{oneFlow(exp, now.Add(-30*time.Minute))})
	p.mu.Lock()
	p.queueRows()
	p.queueRollups()
	p.mu.Unlock()
	p.Ingest([]flow.Record{oneFlow(exp, now)})
	p.Forget(now.Add(-time.Minute))
	p.FlushRows()
	p.FlushRollups()
	if w := wireOf(t, st, "10.0.0.7", now); w != 1000 {
		t.Errorf("after deleting all before %s: %d bytes stored, want the 1000 of the flow after it", now.Add(-time.Minute), w)
	}
}

// Run writes beside the intake; when it stops, everything taken in is
// written, in full, and nothing is invented or dropped.
func TestRunWritesEverything(t *testing.T) {
	p, st := setup(t)
	now := time.Now().UTC().Truncate(time.Minute)
	a := netip.MustParseAddr("10.0.0.1")
	for range cap(p.in) {
		p.Submit([]flow.Record{oneFlow(a, now)})
	}
	p.Submit([]flow.Record{oneFlow(a, now)}) // the queue is full: dropped and counted
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	for p.Records.Load() < uint64(cap(p.in)) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	if w, want := wireOf(t, st, "10.0.0.1", now), uint64(cap(p.in))*1000; w != want {
		t.Errorf("%d bytes stored, want %d: the records taken in, no more, no less", w, want)
	}
	// the flow records too, not only the summaries the totals come from
	var rows int
	if err := st.DB.QueryRow(`SELECT count(*) FROM hot`).Scan(&rows); err != nil || rows != cap(p.in) {
		t.Errorf("%d flow rows stored (%v), want %d", rows, err, cap(p.in))
	}
	var sum uint64
	if err := st.DB.QueryRow(`SELECT coalesce(sum(wire), 0)::UBIGINT FROM r_ts`).Scan(&sum); err != nil || sum != uint64(cap(p.in))*1000 {
		t.Errorf("minute summaries: %d bytes (%v), want %d", sum, err, cap(p.in)*1000)
	}
	if d := p.Dropped.Load(); d != 1 {
		t.Errorf("dropped %d, want 1", d)
	}
}
