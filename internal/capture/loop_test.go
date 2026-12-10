package capture

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
)

// errSource fails every read until closed, like an interface that went away.
type errSource struct{ reads atomic.Int32 }

func (e *errSource) Read([]byte, func([]byte, int)) error {
	e.reads.Add(1)
	return errors.New("interface went down")
}
func (e *errSource) Close() error   { return nil }
func (e *errSource) Method() string { return "err" }
func (e *errSource) Drops() uint64  { return 7 }

// A failing source is reported through Err, not dropped silently, and the
// loop keeps retrying (slowly) rather than spinning.
func TestReadErrorIsReported(t *testing.T) {
	src := &errSource{}
	c := &Capture{src: src, sink: &sliceSink{}, table: map[key]*entry{}}
	if c.Err() != "" {
		t.Fatal("a new capture reports an error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go c.readLoop(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && c.Err() == "" {
		time.Sleep(5 * time.Millisecond)
	}
	if c.Err() != "interface went down" {
		t.Fatalf("Err() = %q", c.Err())
	}
	time.Sleep(300 * time.Millisecond)
	if n := src.reads.Load(); n > 2 {
		t.Fatalf("%d reads in 300ms after an error: the loop spins", n)
	}
}

// Frames that are not IP are counted as packets but make no flow; once
// the table is full, new flows are counted as dropped instead of growing it.
func TestNonIPAndTableFull(t *testing.T) {
	syn, synLen := encode.Frame(capA, capB, 5000, 443, 6, 0, 40, 0x02)
	junk := make([]byte, 60) // EtherType 0: not IP
	src := &fakeSource{frames: [][]byte{junk, syn}, wires: []int{60, int(synLen)}, done: make(chan struct{})}
	c := &Capture{src: src, sink: &sliceSink{}, table: map[key]*entry{}}
	for i := 0; i < maxEntries; i++ {
		c.table[key{sport: uint16(i), dport: uint16(i >> 16), proto: 17}] = &entry{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	go c.readLoop(ctx)
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && c.Packets.Load() < 2 {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	src.Close()
	if c.Packets.Load() != 2 {
		t.Fatalf("packets %d", c.Packets.Load())
	}
	if c.Dropped.Load() != 1 {
		t.Fatalf("dropped %d, want the one flow that did not fit", c.Dropped.Load())
	}
	if c.Active() != maxEntries {
		t.Fatalf("table grew to %d", c.Active())
	}
}

// The source's drop counter is copied on each expiry tick.
func TestExpireLoopCopiesDrops(t *testing.T) {
	c := &Capture{src: &errSource{}, sink: &sliceSink{}, table: map[key]*entry{}}
	ctx, cancel := context.WithCancel(context.Background())
	go c.expireLoop(ctx)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && c.Dropped.Load() == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	if c.Dropped.Load() != 7 {
		t.Fatalf("Dropped = %d, want the source's 7", c.Dropped.Load())
	}
}

func TestStartUnknownInterface(t *testing.T) {
	if _, err := Start(context.Background(), "no-such-iface-t66", &sliceSink{}); err == nil {
		t.Fatal("capture started on an interface that does not exist")
	}
}
