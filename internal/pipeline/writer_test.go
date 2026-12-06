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

// Records that find the queue full are carried by the next records of
// their exporter, so the exporter's total stays right; an exporter with
// nothing after them gets nothing from another.
func TestDroppedRecordsAreCarried(t *testing.T) {
	p, st := setup(t)
	now := time.Now().UTC().Truncate(time.Minute)
	a, b := netip.MustParseAddr("10.0.0.1"), netip.MustParseAddr("10.0.0.2")
	for range cap(p.in) {
		p.Submit([]flow.Record{oneFlow(a, now)})
	}
	p.Submit([]flow.Record{oneFlow(a, now), oneFlow(a, now), oneFlow(a, now), oneFlow(a, now), oneFlow(a, now)})
	p.Submit([]flow.Record{oneFlow(b, now)})
	if d := p.Dropped.Load(); d != 6 {
		t.Fatalf("dropped %d, want 6", d)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	for p.Records.Load() < uint64(cap(p.in)) {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
	if w, want := wireOf(t, st, "10.0.0.1", now), uint64(cap(p.in)+5)*1000; w != want {
		t.Errorf("exporter a: %d bytes stored, want %d (its dropped records carried)", w, want)
	}
	if w := wireOf(t, st, "10.0.0.2", now); w != 0 {
		t.Errorf("exporter b: %d bytes stored from another exporter's records", w)
	}
	if c := p.Carried.Load(); c != 5 {
		t.Errorf("carried %d, want 5", c)
	}
}

// A debt is given up after debtLife: an exporter heard from again much
// later is not credited with traffic from before.
func TestOldDebtIsGivenUp(t *testing.T) {
	p, _ := setup(t)
	exp := netip.MustParseAddr("10.0.0.1")
	now := time.Now()
	p.owe([]flow.Record{oneFlow(exp, now), oneFlow(exp, now)})
	recs := []flow.Record{oneFlow(exp, now)}
	p.carry(recs, now.Add(debtLife+time.Second))
	if recs[0].Mult != 1 || p.Carried.Load() != 0 {
		t.Errorf("an old debt was carried: mult %v, carried %d", recs[0].Mult, p.Carried.Load())
	}
	p.owe([]flow.Record{oneFlow(exp, now)})
	if p.carry(recs, time.Now()); recs[0].Mult != 2 {
		t.Errorf("a fresh debt of one: mult %v, want 2", recs[0].Mult)
	}
}
