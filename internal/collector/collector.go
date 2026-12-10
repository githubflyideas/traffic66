// Package collector receives sFlow, NetFlow and IPFIX over UDP, decodes it
// and hands records to the pipeline. Any listener accepts any of the
// protocols; the version field decides.
package collector

import (
	"container/list"
	"context"
	"encoding/binary"
	"fmt"
	"hash/fnv"
	"log"
	"math"
	"net"
	"net/netip"
	"runtime/debug"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/githubflyideas/traffic66/internal/decode/nf"
	"github.com/githubflyideas/traffic66/internal/decode/sflow"
	"github.com/githubflyideas/traffic66/internal/flow"
)

// Sink receives decoded data.
type Sink interface {
	Submit([]flow.Record)
	SubmitCounters([]flow.IfCounters)
}

// Listener is one UDP socket.
type Listener struct {
	Addr      string
	Proto     string // the protocol the port is meant for; informational
	conn      *net.UDPConn
	RcvBuf    int // bytes the OS granted
	Packets   atomic.Uint64
	Bytes     atomic.Uint64
	Undecoded atomic.Uint64
	Dropped   atomic.Uint64 // datagrams from a blocked source
	Panics    atomic.Uint64 // datagrams whose decode panicked
	LastErr   atomic.Value
}

// Collector owns listeners and decoder state.
type Collector struct {
	sink Sink
	NF   *nf.Decoder

	mu       sync.Mutex
	sf       map[sfKey]*sfState
	sfAgents map[netip.Addr]*sfAgent
	// sfPerFrom counts the agents first heard from each source address;
	// sfQuiet lists, oldest first, the agents that have sent no sample or
	// counter yet; sfScanAt is when a full table was last searched for an
	// agent gone quiet.
	sfPerFrom map[netip.Addr]int
	sfQuiet   *list.List
	sfScanAt  time.Time
	// SFEvicted counts agents given up to make room for a new one.
	SFEvicted uint64
	Listeners []*Listener
	Skewed    atomic.Uint64
	// Block drops datagrams from the sources in it, before anything is
	// decoded. Nil means nothing is blocked.
	Block *Blocklist
	// Live marks records with implausible timestamps for correction.
	Live bool
}

type sfKey struct {
	agent    netip.Addr
	subAgent uint32
	source   uint64
}

type sfState struct {
	// of the newest sample: the highest sequence number seen
	lastPool, lastSeq, lastDrops uint32
	init                         bool
	// the last sfWin sequence numbers and their pools, to tell a sample
	// that arrives late or twice from one that was lost
	seen     [sfWin]sfSeen
	seenMask uint64
	// since evalAt: samples received and missing, and the pool's growth
	// over winPoolN received samples
	winMiss, winRecv  float64
	winPool, winPoolN float64
	winGap            uint64 // samples missing from sequence gaps
	shared            bool   // the gaps are not losses: see update
	evalAt            time.Time
	eff               float64
	rate              uint32
	lost, drops       uint64
}

type sfSeen struct{ seq, pool uint32 }

// dgSeen remembers the last sfWin datagrams of a sub-agent (number and a
// hash of the bytes), so a datagram the network delivered twice is
// recognised, while one an agent sends after starting over is not.
type dgSeen struct {
	seq  [sfWin]uint32
	sum  [sfWin]uint64
	mask uint64
}

func (g *dgSeen) has(q uint32, sum uint64) bool {
	i := q % sfWin
	return g.mask&(1<<i) != 0 && g.seq[i] == q && g.sum[i] == sum
}

func (g *dgSeen) add(q uint32, sum uint64) {
	i := q % sfWin
	g.seq[i], g.sum[i], g.mask = q, sum, g.mask|1<<i
}

const (
	// sfWin is how far back a sample may arrive late (or again) and still
	// be recognised; UDP reorders over a few datagrams, not dozens.
	sfWin = 64
	// sfOutage is the largest gap that counts towards the loss rate: a
	// longer one is an outage, whose traffic is gone, not a loss rate that
	// the next samples should make up for.
	sfOutage = 256
	// sfMaxComp caps the compensation: 95% of the samples lost.
	sfMaxComp = 20
)

type sfAgent struct {
	addr      netip.Addr
	datagrams uint64
	samples   uint64
	counters  uint64
	lostDgram uint64
	lastSeq   map[uint32]uint32
	recent    map[uint32]*dgSeen // per sub-agent: the last datagram numbers
	lastSeen  time.Time
	firstSeen time.Time // the agent's first datagram
	decodeErr uint64
	untracked uint64        // samples of a data source beyond maxSFSources, not counted
	from      netip.Addr    // the source address it was first heard from
	quiet     *list.Element // in sfQuiet while it has sent nothing
}

func New(sink Sink) *Collector {
	return &Collector{sink: sink, NF: nf.NewDecoder(), sf: map[sfKey]*sfState{}, sfAgents: map[netip.Addr]*sfAgent{}, Live: true}
}

// Listen opens a UDP socket; proto is only a label.
func (c *Collector) Listen(addr, proto string) (*Listener, error) {
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return nil, err
	}
	conn, err := net.ListenUDP("udp", ua)
	if err != nil {
		return nil, fmt.Errorf("listen %s (%s): %w", addr, proto, err)
	}
	want := 16 << 20
	conn.SetReadBuffer(want)
	if readBufSize(conn) < want {
		forceReadBuf(conn, want)
	}
	l := &Listener{Addr: addr, Proto: proto, conn: conn}
	l.RcvBuf = readBufSize(conn)
	if l.RcvBuf > 0 && l.RcvBuf < 4<<20 {
		log.Printf("collector: %s receive buffer is only %d KB; bursts may be lost (raise net.core.rmem_max on Linux)", addr, l.RcvBuf/1024)
	}
	c.mu.Lock()
	c.Listeners = append(c.Listeners, l)
	c.mu.Unlock()
	return l, nil
}

// LocalAddr is the bound address (useful when the port was 0).
func (l *Listener) LocalAddr() string { return l.conn.LocalAddr().String() }

// Serve reads from l until ctx ends.
func (c *Collector) Serve(ctx context.Context, l *Listener) {
	go func() { <-ctx.Done(); l.conn.Close() }()
	buf := make([]byte, 65535)
	for {
		n, from, err := l.conn.ReadFromUDPAddrPort(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			l.LastErr.Store(err.Error())
			time.Sleep(10 * time.Millisecond)
			continue
		}
		l.Packets.Add(1)
		l.Bytes.Add(uint64(n))
		// Blocked senders are dropped here, before the decoder: nothing
		// is parsed, nothing is stored, nothing reaches the rules. The
		// packet is still counted above, because it did arrive on the
		// socket and a listener that under-reports what reached it is
		// harder to diagnose than one that reports a drop.
		if c.Block != nil && c.Block.Has(from.Addr().Unmap()) {
			l.Dropped.Add(1)
			continue
		}
		if !c.handleSafely(l, buf[:n], from.Addr().Unmap(), time.Now()) {
			l.Undecoded.Add(1)
		}
	}
}

// handleSafely keeps one datagram from taking the process down with it.
// A panic in a decoder is a bug and the log says so, with a stack; but
// anyone who can reach the port can send the packet that triggers it, and
// an analyser that dies on a packet it cannot parse is worse than one that
// counts it and reads the next. The datagram is counted as undecoded too,
// because it was.
func (c *Collector) handleSafely(l *Listener, b []byte, from netip.Addr, now time.Time) (ok bool) {
	defer func() {
		r := recover()
		if r == nil {
			return
		}
		ok = false
		l.Panics.Add(1)
		l.LastErr.Store(fmt.Sprintf("panic decoding %d bytes from %s: %v", len(b), from, r))
		log.Printf("collector: panic decoding %d bytes from %s: %v\n%s", len(b), from, r, debug.Stack())
	}()
	return c.Handle(b, from, now)
}

// Handle decodes one datagram. It reports whether it was understood.
func (c *Collector) Handle(b []byte, from netip.Addr, now time.Time) bool {
	if len(b) < 4 {
		return false
	}
	if binary.BigEndian.Uint32(b) == 5 {
		return c.handleSFlow(b, from, now)
	}
	res, err := c.NF.Decode(b, from, now)
	if err != nil {
		return false
	}
	c.fixTimes(res.Records, now)
	c.sink.Submit(res.Records)
	return true
}

// Tick releases records held for a sampling rate; call periodically.
// maxAgents caps tracked sFlow agents; agentIdle is how long a silent
// agent is remembered.
// maxSubAgents caps the sub-agents tracked per agent, and maxSFSources
// the data sources tracked across all agents: the agent, sub-agent and
// source numbers come from the datagram itself, so a single sender could
// otherwise make these tables as large as it likes.
const (
	maxAgents = 10000
	// maxAgentsPerSource caps the agents one source address may speak for:
	// the agent address is in the datagram, so without it one sender
	// could take every place in the table. Relays forward for many agents,
	// hence the generous number.
	maxAgentsPerSource = 1024
	// agentQuietIdle is how long an agent must have been silent before a
	// full table gives its place to a new one.
	agentQuietIdle = 10 * time.Minute
	maxSubAgents   = 64
	maxSFSources   = 200000
	agentIdle      = 24 * time.Hour
)

func (c *Collector) Tick(now time.Time) {
	c.mu.Lock()
	for _, ag := range c.sfAgents {
		if now.Sub(ag.lastSeen) > agentIdle {
			c.dropAgent(ag)
		}
	}
	for k := range c.sf {
		if c.sfAgents[k.agent] == nil {
			delete(c.sf, k)
		}
	}
	c.mu.Unlock()
	// The drop counts of blocked sources live in memory on the receive
	// path; this is where they reach the file.
	if c.Block != nil {
		if err := c.Block.Flush(); err != nil {
			log.Printf("collector: blocklist: %v", err)
		}
	}
	res := c.NF.Flush(now)
	c.fixTimes(res.Records, now)
	c.sink.Submit(res.Records)
}

// fixTimes moves records whose exporter clock is far off to receive time,
// preserving their duration.
func (c *Collector) fixTimes(recs []flow.Record, now time.Time) {
	if !c.Live {
		return
	}
	fix := map[netip.Addr]time.Duration{}
	for i := range recs {
		r := &recs[i]
		// A device whose clock is off by a steady amount has it taken
		// off first; what is still implausible after that, or was not
		// steady, goes to the arrival time below.
		f, ok := fix[r.Exporter]
		if !ok {
			f = c.NF.Correction(r.Exporter)
			fix[r.Exporter] = f
		}
		if f != 0 {
			r.Start, r.End = r.Start.Add(f), r.End.Add(f)
		}
		if r.End.After(now.Add(2*time.Minute)) || r.End.Before(now.Add(-3*time.Hour)) {
			// Move the record to receive time and keep its duration. Times
			// centuries off (microseconds in a millisecond field) cannot be
			// shifted by a time.Duration, which saturates at 292 years, so
			// the end is set rather than moved.
			d := r.End.Sub(r.Start)
			if d < 0 || d > maxFlowSpan {
				d = 0
			}
			r.End = now
			r.Start = now.Add(-d)
			c.Skewed.Add(1)
		}
	}
}

func (c *Collector) handleSFlow(b []byte, from netip.Addr, now time.Time) bool {
	d, err := sflow.Decode(b, now)
	c.mu.Lock()
	defer c.mu.Unlock()
	agentAddr := from
	if d != nil && d.Agent.IsValid() {
		agentAddr = d.Agent.Unmap()
	}
	ag := c.sfAgents[agentAddr]
	if ag == nil {
		if c.sfPerFrom[from] >= maxAgentsPerSource {
			return false // one sender speaking for too many agents; counted as undecoded
		}
		if len(c.sfAgents) >= maxAgents && !c.agentRoom(now) {
			return false // too many agents (spoofed sources?); counted as undecoded
		}
		ag = &sfAgent{addr: agentAddr, from: from, lastSeq: map[uint32]uint32{}, recent: map[uint32]*dgSeen{}}
		c.sfAgents[agentAddr] = ag
		if c.sfPerFrom == nil {
			c.sfPerFrom = map[netip.Addr]int{}
		}
		c.sfPerFrom[from]++
		if c.sfQuiet == nil {
			c.sfQuiet = list.New()
		}
		ag.quiet = c.sfQuiet.PushBack(ag)
	}
	ag.lastSeen = now
	if ag.firstSeen.IsZero() {
		ag.firstSeen = now
	}
	if d == nil {
		ag.decodeErr++
		return false
	}
	if err != nil {
		ag.decodeErr++
	}
	g := ag.recent[d.SubAgent]
	if g == nil {
		if len(ag.recent) >= maxSubAgents {
			ag.decodeErr++
			return false
		}
		g = &dgSeen{}
		ag.recent[d.SubAgent] = g
	}
	h := fnv.New64a()
	h.Write(b)
	sum := h.Sum64()
	if last, ok := ag.lastSeq[d.SubAgent]; ok {
		if n := int32(d.Seq - last); n <= 0 && n > -sfWin && g.has(d.Seq, sum) {
			return true // the same datagram delivered again: nothing new in it
		}
	}
	g.add(d.Seq, sum)
	ag.datagrams++
	if last, ok := ag.lastSeq[d.SubAgent]; !ok {
		ag.lastSeq[d.SubAgent] = d.Seq
	} else if n := int32(d.Seq - last); n > 0 && n < 1<<20 {
		ag.lostDgram += uint64(n - 1)
		ag.lastSeq[d.SubAgent] = d.Seq
	} else if n < 0 && n > -sfWin {
		// a datagram overtaken by a later one, already counted as lost
		if ag.lostDgram > 0 {
			ag.lostDgram--
		}
	} else if n != 0 {
		ag.lastSeq[d.SubAgent] = d.Seq // the agent started over
	}

	recs := make([]flow.Record, 0, len(d.Flows))
	for i := range d.Flows {
		s := &d.Flows[i]
		ag.samples++
		st := c.sf[sfKey{agentAddr, d.SubAgent, s.SourceID}]
		if st == nil {
			if len(c.sf) >= maxSFSources {
				ag.untracked++
				continue
			}
			st = &sfState{evalAt: now}
			c.sf[sfKey{agentAddr, d.SubAgent, s.SourceID}] = st
		}
		if !st.update(s, now) || !s.Decoded {
			continue
		}
		r := s.Record
		r.Exporter = agentAddr
		if st.eff > 0 {
			r.Mult = st.eff
		}
		recs = append(recs, r)
	}
	for i := range d.Counters {
		d.Counters[i].Exporter = agentAddr
	}
	ag.counters += uint64(len(d.Counters))
	if ag.quiet != nil && (len(d.Flows) > 0 || len(d.Counters) > 0) {
		c.sfQuiet.Remove(ag.quiet)
		ag.quiet = nil
	}
	c.sink.Submit(recs)
	c.sink.SubmitCounters(d.Counters)
	return true
}

// agentRoom makes room in a full agent table: it gives up the oldest agent
// that has sent nothing yet, or else one silent for agentQuietIdle. The
// search for a silent one walks the table, so it runs at most once a second.
// It reports whether there is room now.
func (c *Collector) agentRoom(now time.Time) bool {
	if c.sfQuiet != nil {
		if e := c.sfQuiet.Front(); e != nil {
			c.dropAgent(e.Value.(*sfAgent))
			c.SFEvicted++
			return true
		}
	}
	if now.Sub(c.sfScanAt) < time.Second {
		return false
	}
	c.sfScanAt = now
	var oldest *sfAgent
	for _, ag := range c.sfAgents {
		if now.Sub(ag.lastSeen) > agentQuietIdle && (oldest == nil || ag.lastSeen.Before(oldest.lastSeen)) {
			oldest = ag
		}
	}
	if oldest == nil {
		return false
	}
	c.dropAgent(oldest)
	c.SFEvicted++
	return true
}

// dropAgent forgets an agent; its data sources go at the next Tick.
func (c *Collector) dropAgent(ag *sfAgent) {
	delete(c.sfAgents, ag.addr)
	if ag.quiet != nil {
		c.sfQuiet.Remove(ag.quiet)
		ag.quiet = nil
	}
	if n := c.sfPerFrom[ag.from] - 1; n > 0 {
		c.sfPerFrom[ag.from] = n
	} else {
		delete(c.sfPerFrom, ag.from)
	}
}

// update tracks the effective sampling rate: the configured rate, raised
// by the samples that never arrived, lost on the way (gaps in the sequence
// numbers) or dropped by the agent itself (its drop counter). It reports
// whether the sample is to be counted.
//
// The agent's sample_pool is not the measure: vendors count it differently
// (H3C among them), and a rate derived from it scaled a 1:10240 port by
// about 1:12200, a fifth more traffic than the interface carried. It is the
// check on the sequence numbers instead: some agents number the samples of
// all their interfaces in one sequence, so that each interface sees gaps
// that are not losses; where the pool grew no faster than the declared rate
// while the gaps say most samples went missing, the pool is believed.
func (st *sfState) update(s *sflow.FlowSample, now time.Time) bool {
	if !st.init {
		// The first sample opens the window but is not part of it: the
		// samples lost before it are unknown, and counting it without them
		// would read the loss rate one gap too low.
		st.init, st.rate = true, s.Rate
		st.restart(s)
		return true
	}
	if s.Rate != st.rate {
		// The configured rate changed. The share of samples lost does not
		// depend on it, so the measured compensation carries over to the
		// new rate; only the pool, which grew at the old rate, starts over.
		if st.eff > 0 && st.rate > 0 {
			st.eff = st.eff / float64(st.rate) * float64(s.Rate)
		}
		st.rate = s.Rate
		st.winPool, st.winPoolN = 0, 0
	}
	d := int32(s.Seq - st.lastSeq)
	switch {
	case d <= 0 && d > -sfWin && st.saw(s.Seq):
		// a number already seen, in a datagram not seen before (a datagram
		// delivered twice is dropped whole): the agent started over
		st.restart(s)
	case d < 0 && d > -sfWin:
		// arrived after a later one, which counted it as lost
		st.mark(s)
		if st.winGap > 0 {
			st.winGap--
			st.winMiss--
			if !st.shared && st.lost > 0 {
				st.lost--
			}
		}
		st.winPoolN++
	case d <= 0 || d >= 1<<20:
		st.restart(s) // the sequence started over: a restarted agent
	default:
		gap := uint32(d) - 1
		if !st.shared {
			st.lost += uint64(gap)
		}
		if dd := s.Drops - st.lastDrops; dd < 1<<31 {
			st.drops += uint64(dd)
			st.winMiss += float64(dd)
		}
		if gap <= sfOutage {
			st.winGap += uint64(gap)
			st.winMiss += float64(gap)
			if dp := s.Pool - st.lastPool; dp < 1<<31 {
				st.winPool += float64(dp)
				st.winPoolN++
			}
		}
		st.lastPool, st.lastSeq, st.lastDrops = s.Pool, s.Seq, s.Drops
		st.mark(s)
	}
	st.winRecv++
	if now.Sub(st.evalAt) < 30*time.Second {
		return true
	}
	cfg := float64(st.rate)
	e := cfg * (st.winRecv + st.winMiss) / st.winRecv
	switch {
	case st.winRecv >= 30:
		shared := false
		if st.winPoolN >= 30 && cfg > 0 {
			p := st.winPool / st.winPoolN
			// the margin leaves room for the pool's own spread over few samples
			if p >= cfg/2 && e > p*(1.5+2/math.Sqrt(st.winPoolN)) {
				e, shared = math.Max(cfg, p), true
			}
		}
		// the gaps of this window were counted as lost, or not, on the
		// last verdict; this one decides
		if shared && !st.shared {
			st.lost -= min(st.lost, st.winGap)
		} else if !shared && st.shared {
			st.lost += st.winGap
		}
		st.shared = shared
	case st.winRecv >= 8 && st.winPoolN >= 8:
		// A quiet interface: too few samples in half a minute to tell lost
		// samples from a shared sequence. Where the pool shows the same
		// loss, it is believed; where it does not, the gaps are not. The
		// window stays open until it holds enough samples, so each estimate,
		// every half minute, rests on all of them rather than on a dozen.
		e = min(e, math.Max(cfg, st.winPool/st.winPoolN))
		st.eff = min(e, cfg*sfMaxComp)
		st.evalAt = now
		return true
	default:
		return true // keep collecting
	}
	st.eff = min(e, cfg*sfMaxComp)
	st.winMiss, st.winRecv, st.winPool, st.winPoolN, st.winGap = 0, 0, 0, 0, 0
	st.evalAt = now
	return true
}

// restart takes s as the first sample of a new sequence.
func (st *sfState) restart(s *sflow.FlowSample) {
	st.lastPool, st.lastSeq, st.lastDrops = s.Pool, s.Seq, s.Drops
	st.seenMask = 0
	st.mark(s)
}

func (st *sfState) mark(s *sflow.FlowSample) {
	i := s.Seq % sfWin
	st.seen[i] = sfSeen{s.Seq, s.Pool}
	st.seenMask |= 1 << i
}

func (st *sfState) saw(seq uint32) bool {
	i := seq % sfWin
	return st.seenMask&(1<<i) != 0 && st.seen[i].seq == seq
}

// SourceInfo summarises one exporter for the UI.
type SourceInfo struct {
	Exporter    string  `json:"exporter"`
	Proto       string  `json:"proto"`
	Domain      uint32  `json:"domain"`
	Packets     uint64  `json:"packets"`
	Records     uint64  `json:"records"`
	LostPct     float64 `json:"lost_pct"`
	LostRecords uint64  `json:"lost_records"`
	// the loss split by where it happened: on the way (gaps in sequence
	// numbers) and in the device itself (sFlow's own drop counter)
	TransitPct    float64 `json:"transit_pct"`
	DropPct       float64 `json:"drop_pct"`
	Sampling      string  `json:"sampling"`
	SamplingState string  `json:"sampling_state"`
	Effective     float64 `json:"effective,omitempty"`
	LossComp      float64 `json:"loss_comp,omitempty"`
	Pending       int     `json:"pending"`
	NoTemplate    uint64  `json:"no_template"`
	Templates     int     `json:"templates"`
	Counters      uint64  `json:"counters"`
	DecodeErrors  uint64  `json:"decode_errors"`
	// Untracked counts sFlow samples not counted because the table of
	// data sources was full (maxSFSources).
	Untracked uint64 `json:"untracked,omitempty"`
	// NoAddress counts NetFlow/IPFIX data records without IP addresses,
	// which cannot be counted.
	NoAddress uint64    `json:"no_address,omitempty"`
	LastSeen  time.Time `json:"last_seen"`
	FirstSeen time.Time `json:"first_seen,omitempty"`
	// WaitStep is what this exporter's data is held for: "templates" or
	// "sampling"; empty when nothing is held.
	WaitStep  string        `json:"wait_step,omitempty"`
	ClockSkew time.Duration `json:"clock_skew_ns"`
	// ClockFix is the shift applied to this device's record times to
	// make up for a clock that is off by a steady amount.
	ClockFix time.Duration `json:"clock_fix_ns,omitempty"`
	// NetFlow/IPFIX: the templates received (id and field ids), shown when
	// the sampling rate is not declared
	TemplateInfo []string `json:"template_info,omitempty"`
	// NetFlow/IPFIX: whether the templates carry flowDirection ("yes"/"no")
	DirField string `json:"dir_field,omitempty"`
}

// WaitStep names the stage an exporter's records are held at: templates
// first (nothing can be read without one), then the sampling rate.
func WaitStep(templates int, noTemplate uint64, samplingState string) string {
	switch {
	case templates == 0 && noTemplate > 0:
		return "templates"
	case samplingState == "waiting":
		return "sampling"
	}
	return ""
}

// Sources lists every exporter seen.
func (c *Collector) Sources() []SourceInfo {
	var out []SourceInfo
	for _, s := range c.NF.Stats() {
		lost := 0.0
		if t := s.Records + s.LostRecords; t > 0 {
			lost = float64(s.LostRecords) / float64(t) * 100
		}
		samp := ""
		for i, r := range s.Rates {
			if i == 3 {
				samp += "…"
				break
			}
			if i > 0 {
				samp += ", "
			}
			samp += fmt.Sprintf("1:%d", r)
		}
		if samp == "" && s.SamplingState == "assumed1" {
			samp = "1:1"
		}
		out = append(out, SourceInfo{
			Exporter: s.Exporter.Unmap().String(), Proto: s.Source.String(), Domain: s.Domain,
			Packets: s.Packets, Records: s.Records, LostPct: lost, LostRecords: s.LostRecords, TransitPct: lost,
			Sampling: samp, SamplingState: s.SamplingState, Pending: s.Pending, NoTemplate: s.NoTemplate,
			Templates: s.Templates, LastSeen: s.LastSeen, ClockSkew: s.ClockSkew, ClockFix: s.ClockFix, LossComp: s.LossComp,
			TemplateInfo: s.TemplateInfo, DirField: s.DirField, FirstSeen: s.FirstSeen, NoAddress: s.NoAddress,
			WaitStep: WaitStep(s.Templates, s.NoTemplate, s.SamplingState),
		})
	}
	c.mu.Lock()
	// one pass over the data sources, summed per agent: going over all of
	// them once per agent costs agents times sources
	type agg struct {
		lost, drops  uint64
		rates        map[uint32]bool
		effSum, effN float64
	}
	per := make(map[netip.Addr]*agg, len(c.sfAgents))
	for k, st := range c.sf {
		a := per[k.agent]
		if a == nil {
			a = &agg{rates: map[uint32]bool{}}
			per[k.agent] = a
		}
		a.lost += st.lost
		a.drops += st.drops
		a.rates[st.rate] = true
		if st.eff > 0 {
			a.effSum += st.eff
			a.effN++
		}
	}
	for _, ag := range c.sfAgents {
		si := SourceInfo{Exporter: ag.addr.String(), Proto: flow.SrcSFlow.String(), Packets: ag.datagrams, Records: ag.samples,
			Counters: ag.counters, DecodeErrors: ag.decodeErr, LastSeen: ag.lastSeen, FirstSeen: ag.firstSeen, SamplingState: "known"}
		var lost, drops uint64
		rates := map[uint32]bool{}
		var effSum, effN float64
		if a := per[ag.addr]; a != nil {
			lost, drops, rates, effSum, effN = a.lost, a.drops, a.rates, a.effSum, a.effN
		}
		si.Untracked = ag.untracked
		si.LostRecords = lost + drops
		if t := ag.samples + si.LostRecords; t > 0 {
			si.LostPct = float64(si.LostRecords) / float64(t) * 100
			si.TransitPct = float64(lost) / float64(t) * 100
			si.DropPct = float64(drops) / float64(t) * 100
		}
		var rs []int
		for r := range rates {
			rs = append(rs, int(r))
		}
		sort.Ints(rs)
		for i, r := range rs {
			if i > 0 {
				si.Sampling += ", "
			}
			si.Sampling += fmt.Sprintf("1:%d", r)
			if i == 3 {
				si.Sampling += "…"
				break
			}
		}
		if effN > 0 {
			si.Effective = effSum / effN
		}
		out = append(out, si)
	}
	c.mu.Unlock()
	sort.Slice(out, func(i, j int) bool { return out[i].Exporter < out[j].Exporter })
	return out
}

// SetSampling applies the names' sampling settings: the devices that
// export every packet. Every other rate is the one the device declares.
func (c *Collector) SetSampling(unsampled map[netip.Addr]bool) {
	c.NF.SetUnsampled(unsampled)
}

// maxFlowSpan is the longest duration a record keeps when its times are
// moved to receive time.
const maxFlowSpan = 24 * time.Hour
