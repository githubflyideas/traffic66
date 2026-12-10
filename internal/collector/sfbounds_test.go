package collector

import (
	"net/netip"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
	"github.com/githubflyideas/traffic66/internal/flow"
)

type nopSink struct{}

func (nopSink) Submit([]flow.Record)             {}
func (nopSink) SubmitCounters([]flow.IfCounters) {}

// Agent, sub-agent and source numbers come from the datagram itself. A
// sender that invents them fills the tables only up to their caps, and
// listing the sources stays quick whatever the tables hold.
func TestSFlowTablesBounded(t *testing.T) {
	c := New(nopSink{})
	from := netip.MustParseAddr("192.0.2.7")
	hdr, flen := encode.Frame(netip.MustParseAddr("10.44.0.1"), netip.MustParseAddr("9.9.9.9"), 51000, 443, 6, 0, 1500, 0)
	now := time.Now()
	agent := netip.MustParseAddr("198.51.100.1")
	// many sub-agents of one agent
	for sub := uint32(0); sub < maxSubAgents+50; sub++ {
		c.Handle(encode.SFlow(agent, sub, 1, 5, []encode.SFlowSample{{Seq: 1, SourceID: 3, Rate: 100, Pool: 100, FrameLen: flen, Header: hdr}}, nil), from, now)
	}
	if n := len(c.sfAgents[agent].recent); n != maxSubAgents {
		t.Fatalf("%d sub-agents tracked, want %d", n, maxSubAgents)
	}
	// many sources: 64 samples a datagram, a new source id in each
	var seq uint32
	for len(c.sf) < maxSFSources && seq < maxSFSources {
		var ss []encode.SFlowSample
		for i := 0; i < 64; i++ {
			seq++
			ss = append(ss, encode.SFlowSample{Seq: seq, SourceID: seq, Rate: 100, Pool: 100 * seq, FrameLen: flen, Header: hdr})
		}
		c.Handle(encode.SFlow(agent, 0, seq, 5, ss, nil), from, now)
	}
	for i := 0; i < 10; i++ {
		seq++
		c.Handle(encode.SFlow(agent, 0, seq, 5, []encode.SFlowSample{{Seq: seq, SourceID: seq + 1e6, Rate: 100, Pool: 100 * seq, FrameLen: flen, Header: hdr}}, nil), from, now)
	}
	if len(c.sf) > maxSFSources {
		t.Fatalf("%d sources tracked, cap %d", len(c.sf), maxSFSources)
	}
	start := time.Now()
	var untracked uint64
	for _, s := range c.Sources() {
		untracked += s.Untracked
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("listing %d sources took %v", len(c.sf), d)
	}
	if untracked == 0 {
		t.Error("samples beyond the cap are not reported")
	}
}
