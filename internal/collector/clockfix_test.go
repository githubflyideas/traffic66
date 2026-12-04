package collector

import (
	"net/netip"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
	"github.com/githubflyideas/traffic66/internal/flow"
)

type grab struct{ recs []flow.Record }

func (g *grab) Submit(r []flow.Record)           { g.recs = append(g.recs, r...) }
func (g *grab) SubmitCounters([]flow.IfCounters) {}

// A device whose clock is a steady two hours fast has its times moved
// back by two hours once the offset is steady; a device next to it with
// the right clock is left alone, and a device that jumps about is not
// corrected by guesswork.
func TestSteadyClockOffsetIsTakenOff(t *testing.T) {
	g := &grab{}
	c := New(g)
	now := time.Now()
	slow := netip.MustParseAddr("192.0.2.10") // clock 2 h fast
	good := netip.MustParseAddr("192.0.2.11")
	send := func(from netip.Addr, off time.Duration, seq uint32) {
		at := now.Add(time.Duration(seq) * time.Second)
		hdr := at.Add(off)
		rec := encode.V5Record{Src: netip.MustParseAddr("10.0.0.1"), Dst: netip.MustParseAddr("10.0.0.2"),
			Packets: 1, Bytes: 100, First: 1000, Last: 2000, SrcPort: 1, DstPort: 2, Proto: 6}
		c.Handle(encode.V5(5000, uint32(hdr.Unix()), seq, 0, []encode.V5Record{rec}), from, at)
	}
	for seq := uint32(0); seq < 8; seq++ {
		send(slow, 2*time.Hour, seq)
		send(good, 0, seq)
	}
	var s0, g0 []flow.Record
	for _, r := range g.recs {
		if r.Exporter.Unmap() == slow {
			s0 = append(s0, r)
		} else {
			g0 = append(g0, r)
		}
	}
	if len(s0) != 8 || len(g0) != 8 {
		t.Fatalf("records: slow %d good %d, want 8 and 8", len(s0), len(g0))
	}
	// the last ones: steady by then, the end is within a few seconds
	// of the arrival, not two hours ahead (nor moved by the old rule)
	for _, r := range s0[len(s0)-3:] {
		if d := r.End.Sub(now); d < -time.Minute || d > time.Minute+8*time.Second {
			t.Errorf("fast device: end %v from arrival, want about the arrival", d)
		}
	}
	for _, s := range c.Sources() {
		if d := s.ClockFix + 2*time.Hour; s.Exporter == slow.String() && (d < -5*time.Second || d > 5*time.Second) {
			// ClockFix is minus the offset, so about -2h
			t.Errorf("fast device: ClockFix %v, want about -2h", s.ClockFix)
		}
		if s.Exporter == good.String() && s.ClockFix != 0 {
			t.Errorf("right device: ClockFix %v, want 0", s.ClockFix)
		}
	}
}
