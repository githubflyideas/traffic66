package collector

import (
	"net/netip"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
)

func agentN(i int) netip.Addr {
	return netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)})
}

// The agent address is in the datagram. One sender naming agent after agent
// cannot take the table from a real agent: it may speak for at most
// maxAgentsPerSource of them, and agents that sent nothing give their place up.
func TestSFlowAgentTableCannotBeTakenOver(t *testing.T) {
	c := New(nopSink{})
	hdr, flen := encode.Frame(netip.MustParseAddr("10.44.0.1"), netip.MustParseAddr("9.9.9.9"), 51000, 443, 6, 0, 1500, 0)
	sample := []encode.SFlowSample{{Seq: 1, SourceID: 3, Rate: 100, Pool: 100, FrameLen: flen, Header: hdr}}
	now := time.Now()
	attacker := netip.MustParseAddr("192.0.2.66")
	for i := 0; i < maxAgents+500; i++ {
		c.Handle(encode.SFlow(agentN(i), 0, 1, 5, sample, nil), attacker, now)
	}
	if n := len(c.sfAgents); n != maxAgentsPerSource {
		t.Fatalf("one sender holds %d agents, want %d", n, maxAgentsPerSource)
	}
	// many senders whose datagrams carry no sample fill the table, and a
	// real agent still gets in
	for i := 0; len(c.sfAgents) < maxAgents; i++ {
		from := netip.AddrFrom4([4]byte{198, 18, byte(i >> 8), byte(i)})
		c.Handle(encode.SFlow(agentN(100000+i), 0, 1, 5, nil, nil), from, now)
	}
	real := netip.MustParseAddr("203.0.113.9")
	c.Handle(encode.SFlow(real, 0, 1, 5, sample, nil), real, now)
	if c.sfAgents[real] == nil {
		t.Fatal("a real agent was refused by a table full of agents that sent nothing")
	}
	if c.SFEvicted == 0 {
		t.Error("nothing was given up")
	}
	// a table full of agents that do send keeps them, until one goes quiet
	for c.sfQuiet.Len() > 0 {
		ag := c.sfQuiet.Front().Value.(*sfAgent)
		c.Handle(encode.SFlow(ag.addr, 0, 2, 5, sample, nil), ag.from, now)
	}
	late := netip.MustParseAddr("203.0.113.10")
	c.Handle(encode.SFlow(late, 0, 1, 5, sample, nil), late, now.Add(time.Second))
	if c.sfAgents[late] != nil {
		t.Fatal("an agent sending data was given up for a new one")
	}
	later := now.Add(agentQuietIdle + time.Minute)
	c.sfAgents[real].lastSeen = later // the real agent goes on; the rest went quiet
	c.Handle(encode.SFlow(late, 0, 1, 5, sample, nil), late, later)
	if c.sfAgents[late] == nil {
		t.Fatal("no place given up by an agent silent for longer than agentQuietIdle")
	}
	if c.sfAgents[real] == nil {
		t.Fatal("the agent still sending was given up")
	}
	// the per-source counts follow the table
	total := 0
	for _, n := range c.sfPerFrom {
		total += n
	}
	if total != len(c.sfAgents) {
		t.Fatalf("per-source counts add up to %d, table holds %d", total, len(c.sfAgents))
	}
	c.Tick(later.Add(agentIdle + time.Hour))
	if len(c.sfAgents) != 0 || len(c.sfPerFrom) != 0 || c.sfQuiet.Len() != 0 {
		t.Fatalf("after expiry: %d agents, %d sources, %d quiet", len(c.sfAgents), len(c.sfPerFrom), c.sfQuiet.Len())
	}
}

func BenchmarkSFlowNewAgentWhenFull(b *testing.B) {
	c := New(nopSink{})
	now := time.Now()
	for i := 0; len(c.sfAgents) < maxAgents; i++ {
		from := netip.AddrFrom4([4]byte{198, 18, byte(i >> 8), byte(i)})
		c.Handle(encode.SFlow(agentN(i), 0, 1, 5, nil, nil), from, now)
	}
	dg := make([][]byte, 4096)
	for i := range dg {
		dg[i] = encode.SFlow(agentN(200000+i), 0, 1, 5, nil, nil)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.Handle(dg[i%len(dg)], netip.AddrFrom4([4]byte{192, 0, byte(i >> 8), byte(i)}), now)
	}
	b.ReportMetric(float64(c.SFEvicted)/float64(b.N), "evicted/op")
}
