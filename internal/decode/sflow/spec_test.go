package sflow

import (
	"encoding/binary"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"
)

// These datagrams are written field by field from the sFlow version 5
// specification, not with the encode package, so that the decoder is
// checked against the format rather than against our own writer of it.
// Each test is a shape real agents send.

type xdr []byte

func (x xdr) u32(v uint32) xdr      { return binary.BigEndian.AppendUint32(x, v) }
func (x xdr) u64(v uint64) xdr      { return binary.BigEndian.AppendUint64(x, v) }
func (x xdr) addr(a netip.Addr) xdr { return append(x, a.AsSlice()...) }

// opaque is a length-prefixed, 4-aligned block (a sample or a record).
func (x xdr) opaque(format uint32, body xdr) xdr {
	x = x.u32(format).u32(uint32(len(body)))
	x = append(x, body...)
	for len(x)%4 != 0 {
		x = append(x, 0)
	}
	return x
}

func datagram(agent netip.Addr, samples ...xdr) []byte {
	x := xdr{}.u32(5)
	if agent.Is4() {
		x = x.u32(1)
	} else {
		x = x.u32(2)
	}
	x = x.addr(agent).u32(0).u32(77).u32(1000).u32(uint32(len(samples)))
	for _, s := range samples {
		x = append(x, s...)
	}
	return x
}

// compactFlow is a flow_sample (format 1); in and out are the raw words.
func compactFlow(seq, source, rate, in, out uint32, records ...xdr) xdr {
	b := xdr{}.u32(seq).u32(source).u32(rate).u32(rate * seq).u32(0).u32(in).u32(out).u32(uint32(len(records)))
	for _, r := range records {
		b = append(b, r...)
	}
	return xdr{}.opaque(1, b)
}

// expandedFlow is a flow_sample_expanded (format 3): every field its own word.
func expandedFlow(seq, srcType, srcIndex, rate, inFmt, in, outFmt, out uint32, records ...xdr) xdr {
	b := xdr{}.u32(seq).u32(srcType).u32(srcIndex).u32(rate).u32(rate * seq).u32(0).u32(inFmt).u32(in).u32(outFmt).u32(out).u32(uint32(len(records)))
	for _, r := range records {
		b = append(b, r...)
	}
	return xdr{}.opaque(3, b)
}

// ipv4Header is a 20-byte IPv4 header and a TCP port pair.
func ipv4Header(src, dst netip.Addr, sport, dport uint16, totalLen uint16) []byte {
	h := []byte{0x45, 0, byte(totalLen >> 8), byte(totalLen), 0, 0, 0x40, 0, 64, 6, 0, 0}
	h = append(h, src.AsSlice()...)
	h = append(h, dst.AsSlice()...)
	h = binary.BigEndian.AppendUint16(h, sport)
	h = binary.BigEndian.AppendUint16(h, dport)
	return append(h, make([]byte, 16)...) // the rest of the TCP header
}

// rawHeader is a sampled_header record (1).
func rawHeaderRec(proto, frameLen uint32, hdr []byte) xdr {
	b := xdr{}.u32(proto).u32(frameLen).u32(0).u32(uint32(len(hdr)))
	b = append(b, hdr...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return xdr{}.opaque(1, b)
}

var (
	agent4 = netip.MustParseAddr("192.0.2.10")
	agent6 = netip.MustParseAddr("2001:db8::10")
	hostA  = netip.MustParseAddr("10.1.1.1")
	hostB  = netip.MustParseAddr("198.51.100.7")
)

func decode(t *testing.T, b []byte) *Datagram {
	t.Helper()
	d, err := Decode(b, time.Unix(1700000000, 0))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// A router samples at layer 3: the header is an IP packet (header
// protocol 11) and its length counts IP bytes, not frames.
func TestLayer3Header(t *testing.T) {
	d := decode(t, datagram(agent4, compactFlow(1, 5, 1000, 5, 6,
		rawHeaderRec(11, 1500, ipv4Header(hostA, hostB, 40000, 443, 1500)))))
	r := d.Flows[0].Record
	if !d.Flows[0].Decoded || r.Src != hostA || r.Dst != hostB || r.SrcPort != 40000 || r.DstPort != 443 || r.Proto != 6 {
		t.Fatalf("decoded %v: %+v", d.Flows[0].Decoded, r)
	}
	if r.L2 || r.Bytes != 1500 || r.Mult != 1000 || r.Exporter != agent4 {
		t.Errorf("an IP-layer sample must stay IP bytes: L2 %v bytes %d mult %v exporter %v", r.L2, r.Bytes, r.Mult, r.Exporter)
	}
}

// A header of a protocol the decoder does not read (here 802.5 token
// ring) is not decoded, so the collector does not count a sample whose
// addresses it does not know.
func TestUnknownHeaderProtocolIsNotDecoded(t *testing.T) {
	d := decode(t, datagram(agent4, compactFlow(1, 5, 1000, 5, 6, rawHeaderRec(4, 200, make([]byte, 40)))))
	if d.Flows[0].Decoded {
		t.Errorf("token ring header decoded: %+v", d.Flows[0].Record)
	}
}

// Agents with 32-bit interface numbers send the expanded sample. Its
// interface fields are a format word and a value word, and format 1
// (discarded) carries a reason, not an interface.
func TestExpandedSample(t *testing.T) {
	hdr := ipv4Header(hostA, hostB, 40000, 443, 1500)
	d := decode(t, datagram(agent6,
		expandedFlow(9, 0, 70000, 2048, 0, 70000, 0, 70001, rawHeaderRec(11, 1500, hdr)),
		expandedFlow(10, 0, 70000, 2048, 0, 70000, 1, 258, rawHeaderRec(11, 1500, hdr))))
	if d.Agent != agent6 || len(d.Flows) != 2 {
		t.Fatalf("agent %v, %d flows", d.Agent, len(d.Flows))
	}
	a, b := d.Flows[0], d.Flows[1]
	if a.Seq != 9 || a.Rate != 2048 || a.Record.InIf != 70000 || a.Record.OutIf != 70001 || a.Record.Exporter != agent6 {
		t.Errorf("first sample: %+v", a)
	}
	if b.Record.InIf != 70000 || b.Record.OutIf != 0 {
		t.Errorf("a discarded packet claims egress interface %d", b.Record.OutIf)
	}
	if a.SourceID != b.SourceID {
		t.Errorf("one data source, two ids: %d %d", a.SourceID, b.SourceID)
	}
}

// Two data sources are two sequences of sample numbers: the collector
// measures losses and the effective rate per source. A source index is 32
// bits in the expanded sample, and switches number interfaces up there:
// NX-OS gives Ethernet1/1 0x1a000000, Ethernet1/2 0x1a000200 and
// port-channel1 0x16000000. The record keeps the whole index, the interface
// the flow was sampled on.
func TestExpandedSourcesStayApart(t *testing.T) {
	hdr := ipv4Header(hostA, hostB, 40000, 443, 1500)
	d := decode(t, datagram(agent4,
		expandedFlow(1, 0, 0x1a000000, 1000, 0, 1, 0, 2, rawHeaderRec(11, 1500, hdr)),
		expandedFlow(1, 0, 0x1a000200, 1000, 0, 1, 0, 2, rawHeaderRec(11, 1500, hdr)),
		expandedFlow(1, 0, 0x16000000, 1000, 0, 1, 0, 2, rawHeaderRec(11, 1500, hdr)),
		expandedFlow(1, 1, 0x16000000, 1000, 0, 1, 0, 2, rawHeaderRec(11, 1500, hdr))))
	seen := map[uint64]bool{}
	for i, want := range []uint64{0x1a000000, 0x1a000200, 0x16000000, 1<<32 | 0x16000000} {
		f := d.Flows[i]
		if f.SourceID != want || f.Record.Observation != want {
			t.Errorf("sample %d: source %#x, observation %#x, want %#x", i, f.SourceID, f.Record.Observation, want)
		}
		if seen[f.SourceID] {
			t.Errorf("sample %d shares the source id %#x: two sequences would be read as one", i, f.SourceID)
		}
		seen[f.SourceID] = true
	}
	// the compact sample packs type and index in one word: 8 and 24 bits
	d = decode(t, datagram(agent4,
		compactFlow(1, 5, 1000, 5, 6, rawHeaderRec(11, 1500, hdr)),
		compactFlow(1, 1<<24|5, 1000, 5, 6, rawHeaderRec(11, 1500, hdr))))
	if a, b := d.Flows[0].Record.Observation, d.Flows[1].Record.Observation; a != 5 || b != 1<<32|5 {
		t.Errorf("compact sources: %#x %#x, want 0x5 0x100000005", a, b)
	}
}

// Vendor samples and records (enterprise not 0) and standard records the
// decoder does not use are skipped by their length; what follows them is
// still read.
func TestSkipsWhatItDoesNotUse(t *testing.T) {
	vendor := xdr{}.opaque(9<<12|1, xdr{}.u32(1).u32(2).u32(3)) // an enterprise 9 sample
	mpls := xdr{}.opaque(1006, xdr{}.u32(1).u32(2).u32(3).u32(4).u32(5))
	vendorRec := xdr{}.opaque(4413<<12|5, xdr{}.u32(0xdeadbeef))
	// enterprise 9's record 1001 is not the standard switch record 1001
	lookAlike := xdr{}.opaque(9<<12|1001, xdr{}.u32(0x123).u32(0).u32(0x123).u32(0))
	hdr := ipv4Header(hostA, hostB, 40000, 22, 60)
	d := decode(t, datagram(agent4, vendor,
		compactFlow(3, 7, 512, 1, 2, mpls, vendorRec, lookAlike, rawHeaderRec(11, 60, hdr), mpls)))
	if len(d.Flows) != 1 || !d.Flows[0].Decoded || d.Flows[0].Record.DstPort != 22 || d.Flows[0].Rate != 512 || d.Flows[0].Record.VLAN != 0 {
		t.Fatalf("%+v", d.Flows)
	}
}

// Some agents send the addresses as an IPv4 or IPv6 data record instead
// of a header. When both come, the header wins: it is what the packet was.
func TestIPDataRecords(t *testing.T) {
	v4 := xdr{}.opaque(3, xdr{}.u32(576).u32(17).addr(hostA).addr(hostB).u32(5353).u32(53).u32(0).u32(0x20))
	a6, b6 := netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("2001:db8::2")
	v6 := xdr{}.opaque(4, xdr{}.u32(1280).u32(6).addr(a6).addr(b6).u32(50000).u32(443).u32(0x12).u32(0))
	d := decode(t, datagram(agent4,
		compactFlow(1, 5, 100, 1, 2, v4),
		compactFlow(2, 5, 100, 1, 2, v6),
		compactFlow(3, 5, 100, 1, 2, rawHeaderRec(11, 1500, ipv4Header(hostA, hostB, 1, 2, 1500)), v4)))
	r := d.Flows[0].Record
	if !d.Flows[0].Decoded || r.Src != hostA || r.Dst != hostB || r.Proto != 17 || r.SrcPort != 5353 || r.DstPort != 53 || r.Bytes != 576 || r.TOS != 0x20 {
		t.Errorf("IPv4 data: %+v", r)
	}
	r = d.Flows[1].Record
	if !d.Flows[1].Decoded || r.Src != a6 || r.Dst != b6 || r.Proto != 6 || r.DstPort != 443 || r.Bytes != 1280 || r.TCPFlags != 0x12 {
		t.Errorf("IPv6 data: %+v", r)
	}
	r = d.Flows[2].Record
	if r.Proto != 6 || r.DstPort != 2 || r.Bytes != 1500 {
		t.Errorf("the data record overrode the header: %+v", r)
	}
}

// The extended gateway record of a BGP router gives the source AS and the
// destination AS, the last of the AS path; with no path the destination
// is the router's own AS.
func TestGatewayAS(t *testing.T) {
	path := xdr{}.u32(1).u32(3).u32(64500).u32(64501).u32(64502) // one AS_SEQUENCE of three
	gw4 := xdr{}.u32(1).addr(netip.MustParseAddr("192.0.2.1")).u32(65000).u32(64999).u32(64998).u32(1)
	gw4 = append(gw4, path...)
	gw4 = gw4.u32(0).u32(0) // no communities, localpref 0
	gw6 := xdr{}.u32(2).addr(netip.MustParseAddr("2001:db8::1")).u32(65000).u32(64777).u32(0).u32(0).u32(0).u32(0)
	hdr := rawHeaderRec(11, 1500, ipv4Header(hostA, hostB, 1, 443, 1500))
	d := decode(t, datagram(agent4,
		compactFlow(1, 5, 100, 1, 2, hdr, xdr{}.opaque(1003, gw4)),
		compactFlow(2, 5, 100, 1, 2, hdr, xdr{}.opaque(1003, gw6))))
	if r := d.Flows[0].Record; r.SrcAS != 64999 || r.DstAS != 64502 {
		t.Errorf("with a path: src AS %d dst AS %d, want 64999 and 64502", r.SrcAS, r.DstAS)
	}
	if r := d.Flows[1].Record; r.SrcAS != 64777 || r.DstAS != 65000 {
		t.Errorf("IPv6 next hop, no path: src AS %d dst AS %d, want 64777 and 65000", r.SrcAS, r.DstAS)
	}
}

// Interface counters: the packets are unicast, multicast and broadcast
// together; other counter records (here Ethernet errors) are skipped, an
// expanded counter sample reads the same, and a generic record cut short
// is dropped without losing the next one.
func TestCounters(t *testing.T) {
	generic := func(idx uint32, inOct, outOct uint64, in, out [3]uint32) xdr {
		g := xdr{}.u32(idx).u32(6).u64(10e9).u32(1).u32(3).u64(inOct).u32(in[0]).u32(in[1]).u32(in[2]).u32(0).u32(0).u32(0)
		g = g.u64(outOct).u32(out[0]).u32(out[1]).u32(out[2]).u32(0).u32(0)
		return xdr{}.opaque(1, g)
	}
	eth := xdr{}.opaque(2, make(xdr, 52))
	short := xdr{}.opaque(1, xdr{}.u32(9).u32(6))
	compact := xdr{}.u32(1).u32(3).u32(3)
	compact = append(compact, eth...)
	compact = append(compact, short...)
	compact = append(compact, generic(3, 1e12, 2e12, [3]uint32{100, 20, 3}, [3]uint32{200, 0, 1})...)
	expanded := xdr{}.u32(2).u32(0).u32(70000).u32(1)
	expanded = append(expanded, generic(70000, 5, 6, [3]uint32{1, 1, 1}, [3]uint32{2, 2, 2})...)
	d := decode(t, datagram(agent4, xdr{}.opaque(2, compact), xdr{}.opaque(4, expanded)))
	if len(d.Counters) != 2 {
		t.Fatalf("%d counter records: %+v", len(d.Counters), d.Counters)
	}
	c := d.Counters[0]
	if c.IfIndex != 3 || c.InOctets != 1e12 || c.OutOctets != 2e12 || c.InPkts != 123 || c.OutPkts != 201 || c.Speed != 10e9 || c.Exporter != agent4 {
		t.Errorf("compact: %+v", c)
	}
	if c := d.Counters[1]; c.IfIndex != 70000 || c.InPkts != 3 || c.OutPkts != 6 {
		t.Errorf("expanded: %+v", c)
	}
}

// What is not an sFlow 5 datagram is refused, and a datagram cut short
// keeps the samples before the cut: the collector counts them and counts
// the datagram as damaged.
func TestRefusedAndCut(t *testing.T) {
	if _, err := Decode(xdr{}.u32(4).u32(1), time.Now()); !errors.Is(err, ErrVersion) {
		t.Errorf("version 4: %v", err)
	}
	if _, err := Decode(xdr{}.u32(5).u32(3).u32(0), time.Now()); err == nil || !strings.Contains(err.Error(), "agent address type") {
		t.Errorf("agent address type 3: %v", err)
	}
	many := xdr{}.u32(5).u32(1).addr(agent4).u32(0).u32(1).u32(1).u32(5000)
	if _, err := Decode(many, time.Now()); err == nil || !strings.Contains(err.Error(), "implausible") {
		t.Errorf("5000 samples: %v", err)
	}
	hdr := rawHeaderRec(11, 1500, ipv4Header(hostA, hostB, 1, 443, 1500))
	full := datagram(agent4, compactFlow(1, 5, 100, 1, 2, hdr), compactFlow(2, 5, 100, 1, 2, hdr))
	d, err := Decode(full[:len(full)-8], time.Now())
	if err == nil || d == nil || len(d.Flows) != 1 || !d.Flows[0].Decoded {
		t.Errorf("cut in the second sample: err %v, %+v", err, d)
	}
}
