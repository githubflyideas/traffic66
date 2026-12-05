package eval

import (
	"fmt"
	"math"
	"math/rand/v2"
	"net/netip"
	"time"
)

// datasetVersion names this set of labels. Change it whenever an event is
// added, removed or changed, so that scores from different sets are never
// compared with each other.
const datasetVersion = "2026-12-a"

// conn is traffic between two ports, as it happened (before any sampling):
// pkts packets of frame bytes each, spread over dur from at.
type conn struct {
	src, dst     netip.Addr
	sport, dport uint16
	proto, flags uint8
	pkts, frame  int
	at           time.Time
	dur          time.Duration
}

// event is one labelled piece of traffic. A positive event should be
// reported as kind about src (and dst when it is set; for a flood dst
// alone). A negative one (neg) must raise nothing at all: it is either an
// attack below the rule's threshold or normal traffic that resembles kind.
type event struct {
	name, kind, level string
	neg               bool
	src, dst          netip.Addr
	also              []netip.Addr // further hosts of its own, beyond src (or dst when there is no src)
	dur               time.Duration
	gen               func(at time.Time) []conn
}

const (
	syn = 0x02
	ack = 0x10
	psh = 0x18
)

func ip(s string) netip.Addr { return netip.MustParseAddr(s) }

// host is the i-th address of a /16 from its x.y.10.1 on, 250 per /24.
func host(net16 string, i int) netip.Addr {
	b := ip(net16).As4()
	b[2], b[3] = byte(10+i/250), byte(i%250+1)
	return netip.AddrFrom4(b)
}

func spread(at time.Time, dur time.Duration, i, n int) time.Time {
	return at.Add(time.Duration(int64(dur) * int64(i) / int64(max(n, 1))))
}

// probes: one SYN from src to each (dst, port), spread over dur.
func probes(src netip.Addr, dsts []netip.Addr, ports []uint16, dur time.Duration) func(time.Time) []conn {
	return func(at time.Time) []conn {
		cs := make([]conn, 0, len(dsts)*len(ports))
		n := len(dsts) * len(ports)
		for i, d := range dsts {
			for j, p := range ports {
				k := i*len(ports) + j
				cs = append(cs, conn{src: src, dst: d, sport: uint16(40000 + k%20000), dport: p, proto: 6, flags: syn,
					pkts: 1, frame: 64, at: spread(at, dur, k, n)})
			}
		}
		return cs
	}
}

func hosts(net16 string, n int) []netip.Addr {
	out := make([]netip.Addr, n)
	for i := range out {
		out[i] = host(net16, i)
	}
	return out
}

func portRange(from, n int) []uint16 {
	out := make([]uint16, n)
	for i := range out {
		out[i] = uint16(from + i)
	}
	return out
}

// sessions: n connections from src to dst:port, each pkts packets of frame
// bytes, every one from a new source port.
func sessions(src, dst netip.Addr, port uint16, n, pkts, frame int, dur time.Duration) func(time.Time) []conn {
	return func(at time.Time) []conn {
		cs := make([]conn, n)
		for i := range cs {
			cs[i] = conn{src: src, dst: dst, sport: uint16(1024 + i%60000), dport: port, proto: 6, flags: psh | syn | 1,
				pkts: pkts, frame: frame, at: spread(at, dur, i, n), dur: time.Second}
		}
		return cs
	}
}

// fanout: src holds one session of bytes with each of dsts on port.
func fanout(src netip.Addr, dsts []netip.Addr, port uint16, bytes int) func(time.Time) []conn {
	return func(at time.Time) []conn {
		var cs []conn
		for i, d := range dsts {
			cs = append(cs, conn{src: src, dst: d, sport: uint16(50000 + i), dport: port, proto: 6, flags: psh,
				pkts: bytes / 1500, frame: 1500, at: at.Add(time.Duration(i) * 20 * time.Second), dur: 2 * time.Minute})
		}
		return cs
	}
}

// transfer: src sends up and receives down bytes over port 443 of dst,
// in one connection per minute.
func transfer(src, dst netip.Addr, up, down float64, dur time.Duration) func(time.Time) []conn {
	return func(at time.Time) []conn {
		var cs []conn
		mins := int(dur / time.Minute)
		for m := range mins {
			t, sp := at.Add(time.Duration(m)*time.Minute), uint16(52000+m)
			if up > 0 {
				cs = append(cs, conn{src: src, dst: dst, sport: sp, dport: 443, proto: 6, flags: psh,
					pkts: int(up / float64(mins) / 1500), frame: 1500, at: t, dur: time.Minute})
			}
			if down > 0 {
				cs = append(cs, conn{src: dst, dst: src, sport: 443, dport: sp, proto: 6, flags: psh,
					pkts: int(down / float64(mins) / 1500), frame: 1500, at: t, dur: time.Minute})
			}
		}
		return cs
	}
}

// flood: pps packets a second of frame bytes to dst:port from 1,000
// forged sources outside, for dur.
func flood(dst netip.Addr, port uint16, pps float64, frame int, flags uint8, dur time.Duration) func(time.Time) []conn {
	return func(at time.Time) []conn {
		const n = 1000
		cs := make([]conn, n)
		for i := range cs {
			cs[i] = conn{src: netip.AddrFrom4([4]byte{198, 19, byte(i / 250), byte(i%250 + 1)}), dst: dst,
				sport: uint16(1024 + i), dport: port, proto: 6, flags: flags,
				pkts: int(pps * dur.Seconds() / n), frame: frame, at: at, dur: dur}
		}
		return cs
	}
}

// checkins: a small exchange of bytes from src to dst:443 after each gap.
func checkins(src, dst netip.Addr, gaps []time.Duration, bytes int) func(time.Time) []conn {
	return func(at time.Time) []conn {
		var cs []conn
		t := at
		for i, g := range append([]time.Duration{0}, gaps...) {
			t = t.Add(g)
			cs = append(cs, conn{src: src, dst: dst, sport: uint16(53000 + i), dport: 443, proto: 6, flags: psh,
				pkts: max(3, bytes/1400), frame: min(bytes/3, 1400), at: t.Add(7 * time.Second)})
		}
		return cs
	}
}

func every(d time.Duration, n int) []time.Duration {
	g := make([]time.Duration, n)
	for i := range g {
		g[i] = d
	}
	return g
}

func minutes(ms ...int) []time.Duration {
	g := make([]time.Duration, len(ms))
	for i, m := range ms {
		g[i] = time.Duration(m) * time.Minute
	}
	return g
}

// llmOrg is an address the eval adds to the demo's address table as a
// machine-learning API.
var llmOrg = ip("198.51.100.240")

// events is the labelled set. Every event has hosts of its own, so a
// finding can only belong to one of them; levels run from below the
// rule's threshold to far above it, so the scores show where sampling
// starts to hide an attack.
func events() []event {
	var es []event
	add := func(e event) {
		if e.dur == 0 {
			e.dur = 5 * time.Minute
		}
		es = append(es, e)
	}
	a := func(i int) netip.Addr { return host("10.10.0.0", 1900+i) } // 10.10.17.x and up: unused by the demo
	const d4 = 4 * time.Minute
	n := 0
	next := func() netip.Addr { n++; return a(n) }

	for _, l := range []struct {
		level string
		n     int
		neg   bool
	}{{"below (30)", 30, true}, {"80", 80, false}, {"3,000", 3000, false}, {"60,000", 60000, false}} {
		s := next()
		add(event{name: "scan " + l.level, kind: "scan", level: l.level, neg: l.neg, src: s,
			gen: probes(s, hosts("10.40.0.0", l.n), []uint16{445}, d4)})
	}
	for _, l := range []struct {
		level string
		n     int
		neg   bool
	}{{"below (20)", 20, true}, {"40", 40, false}, {"1,000", 1000, false}, {"30,000", 30000, false}} {
		s, d := next(), next()
		add(event{name: "port scan " + l.level, kind: "portscan", level: l.level, neg: l.neg, src: s, dst: d,
			gen: probes(s, []netip.Addr{d}, portRange(1, l.n), d4)})
	}
	for _, l := range []struct {
		level string
		n     int
		neg   bool
	}{{"below (20)", 20, true}, {"60", 60, false}, {"2,000", 2000, false}, {"40,000", 40000, false}} {
		s, d := next(), next()
		add(event{name: "ssh guessing " + l.level, kind: "brute", level: l.level, neg: l.neg, src: s, dst: d,
			gen: sessions(s, d, 22, l.n, 10, 120, d4)})
	}
	for _, l := range []struct {
		level string
		bytes int
	}{{"6 × 50 KB", 50e3}, {"6 × 5 MB", 5e6}, {"6 × 500 MB", 500e6}} {
		s := next()
		var ts []netip.Addr
		for range 6 {
			ts = append(ts, next())
		}
		add(event{name: "RDP to 6 desktops " + l.level, kind: "lateral", level: l.level, src: s, gen: fanout(s, ts, 3389, l.bytes)})
	}
	for i, l := range []struct {
		level string
		up    float64
		neg   bool
	}{{"below (50 MB)", 50e6, true}, {"300 MB", 300e6, false}, {"3 GB", 3e9, false}} {
		s, d := next(), host("198.51.0.0", 600+i)
		add(event{name: "upload to a new address " + l.level, kind: "exfil", level: l.level, neg: l.neg, src: s, dst: d,
			gen: transfer(s, d, l.up, 1e6, 5*time.Minute)})
	}
	for _, l := range []struct {
		level string
		pps   float64
		neg   bool
	}{{"below (10k pps)", 1e4, true}, {"50k pps", 5e4, false}, {"500k pps", 5e5, false}} {
		d := next()
		add(event{name: "SYN flood " + l.level, kind: "flood", level: l.level, neg: l.neg, dst: d,
			gen: flood(d, 80, l.pps, 64, syn, 5*time.Minute)})
	}
	for _, l := range []struct {
		level string
		pkts  int
	}{{"10 packets", 10}, {"1,000 packets", 1000}, {"100,000 packets", 100000}} {
		s := next()
		add(event{name: "contact with a listed C2 " + l.level, kind: "threat", level: l.level, src: s, dst: ip("203.0.113.200"),
			gen: sessions(s, ip("203.0.113.200"), 443, 1, l.pkts, 400, d4)})
	}
	for i, l := range []struct {
		level string
		n     int
		neg   bool
	}{{"below (4 check-ins)", 3, true}, {"10 check-ins", 9, false}, {"60 check-ins", 59, false}} {
		s, d := next(), host("198.51.0.0", 700+i)
		add(event{name: "beacon every minute, " + l.level, kind: "beacon", level: l.level, neg: l.neg, src: s, dst: d,
			dur: time.Duration(l.n+1) * time.Minute, gen: checkins(s, d, every(time.Minute, l.n), 600)})
	}
	for _, l := range []struct {
		level  string
		h, p   int
		neg    bool
		within time.Duration
	}{{"below (30 hosts × 10 ports)", 30, 10, true, 50 * time.Second}, {"50 hosts × 12 ports", 50, 12, false, 50 * time.Second},
		{"2,000 hosts × 20 ports", 2000, 20, false, 50 * time.Second}} {
		s := next()
		add(event{name: "fast scan " + l.level, kind: "fastscan", level: l.level, neg: l.neg, src: s,
			gen: probes(s, hosts("10.40.0.0", l.h), portRange(8000, l.p), l.within)})
	}
	for _, l := range []struct {
		level string
		up    float64
		neg   bool
	}{{"below (200 KB)", 200e3, true}, {"5 MB", 5e6, false}, {"50 MB", 50e6, false}} {
		s := next()
		add(event{name: "prompts to an LLM API " + l.level, kind: "llm", level: l.level, neg: l.neg, src: s, dst: llmOrg,
			gen: transfer(s, llmOrg, l.up, l.up/2, 5*time.Minute)})
	}

	// Normal traffic that resembles an attack.
	s := next()
	add(event{name: "git over ssh: 60 large sessions", kind: "brute", level: "look-alike", neg: true, src: s, dst: ip("198.18.2.20"),
		gen: sessions(s, ip("198.18.2.20"), 22, 60, 400, 1400, d4)})
	s, d := next(), next()
	add(event{name: "client using 40 services of one server", kind: "portscan", level: "look-alike", neg: true, src: s, dst: d,
		gen: func(at time.Time) []conn {
			var cs []conn
			for i, p := range portRange(8000, 40) {
				cs = append(cs, conn{src: s, dst: d, sport: uint16(41000 + i), dport: p, proto: 6, flags: psh,
					pkts: 200, frame: 1000, at: spread(at, d4, i, 40), dur: 10 * time.Second})
			}
			return cs
		}})
	srv := next()
	var cls []netip.Addr
	for range 8 {
		cls = append(cls, next())
	}
	add(event{name: "new file server used by 8 desktops at once", kind: "lateral", level: "look-alike", neg: true, dst: srv, also: cls,
		gen: func(at time.Time) []conn {
			var cs []conn
			for i, c := range cls {
				cs = append(cs, fanout(c, []netip.Addr{srv}, 445, 20e6)(at.Add(time.Duration(i)*10*time.Second))...)
			}
			return cs
		}})
	for i, l := range []struct {
		name     string
		up, down float64
	}{{"video call to a new address: 300 MB each way", 300e6, 300e6}, {"download of 3 GB from a new address", 1e6, 3e9}} {
		s, d := next(), host("198.51.0.0", 800+i)
		add(event{name: l.name, kind: "exfil", level: "look-alike", neg: true, src: s, dst: d, gen: transfer(s, d, l.up, l.down, 5*time.Minute)})
	}
	d = next()
	add(event{name: "video stream: 100k pps of 1,400-byte packets", kind: "flood", level: "look-alike", neg: true, dst: d,
		gen: flood(d, 5004, 1e5, 1400, ack, 5*time.Minute)})
	s, d = next(), host("198.51.0.0", 900)
	add(event{name: "app polling at uneven times", kind: "beacon", level: "look-alike", neg: true, src: s, dst: d, dur: 25 * time.Minute,
		gen: checkins(s, d, minutes(1, 3, 1, 4, 2, 1, 4, 1, 3, 1, 4), 600)})
	s, d = next(), host("198.51.0.0", 901)
	add(event{name: "sync of 2 MB every minute", kind: "beacon", level: "look-alike", neg: true, src: s, dst: d, dur: 15 * time.Minute,
		gen: checkins(s, d, every(time.Minute, 14), 2e6)})
	return es
}

// draws is how many of n packets a 1-in-rate sampler keeps.
func draws(r *rand.Rand, n, rate int) int {
	if rate <= 1 {
		return n
	}
	if n <= 20000 {
		k := 0
		for range n {
			if r.IntN(rate) == 0 {
				k++
			}
		}
		return k
	}
	m := float64(n) / float64(rate) // the normal approximation is exact enough here
	return max(0, int(m+r.NormFloat64()*math.Sqrt(m)+0.5))
}

func (e event) String() string { return fmt.Sprintf("%s (%s)", e.name, e.kind) }
