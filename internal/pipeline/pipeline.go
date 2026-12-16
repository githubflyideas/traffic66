// Package pipeline turns flow records into stored rows: it enriches them,
// normalises byte counts to the link layer, spreads long flows over the
// minutes they covered, marks duplicate reports and maintains rollups.
package pipeline

import (
	"context"
	"hash/maphash"
	"log"
	"math"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Config tunes the pipeline.
type Config struct {
	// L2Overhead is added per packet to IP-layer byte counts to estimate
	// link-layer octets (Ethernet header + FCS = 18).
	L2Overhead int
	// L2Given says L2Overhead was chosen, so 0 means none rather than the
	// default of 18.
	L2Given bool
	// MinuteDimsFrom is where the summaries by dimension start to be kept
	// by the minute (store/dimmin.go): the first full hour at or after it.
	// Zero is now. Only a store that has not been switched yet takes it.
	MinuteDimsFrom time.Time
}

// Pipeline is safe for concurrent Submit calls.
type Pipeline struct {
	admission sync.RWMutex
	stopping  bool

	trackMu sync.Mutex
	tracked *string // the list last given to the store
	dmu     sync.Mutex
	delays  delayHist // how late data arrives
	cfg     Config
	st      *store.Store
	Inv     *enrich.Inventory
	ASN     *enrich.ASNDB
	Thr     *enrich.Threats

	in  chan []flow.Record
	ctr chan []flow.IfCounters

	mu     sync.Mutex
	batch  []store.Row
	rTS    map[store.TSKey]*store.Counters
	rHost  map[store.HostKey]*store.Counters
	rDim   map[store.DimKey]*store.Counters
	dedup  map[time.Time]map[uint64]uint32 // minute → 5-tuple hash → origin hash
	newest time.Time                       // newest minute in dedup
	seed   maphash.Seed
	// expStr caches each exporter's address as text. Formatting an address
	// allocates, and every record carries one, but an installation has tens
	// of exporters, not millions. Capped so a forged source address cannot
	// grow it without bound; past the cap the string is formatted as before.
	expStr map[netip.Addr]string
	// pending holds the writes not done yet (see writer.go), under p.mu;
	// wmu is held while they are written.
	pending []wjob
	wmu     sync.Mutex
	wake    chan struct{}
	// slbuf is reused by minuteSlices, which is called once per record and
	// otherwise allocates a slice each time. Held under p.mu, like the batch.
	slbuf []slice

	Records atomic.Uint64
	// Implausible counts records refused for a sampling rate or byte count
	// no real export carries.
	Implausible atomic.Uint64
	Rows        atomic.Uint64
	DupRows     atomic.Uint64
	// DedupFull counts flows not checked for duplicates because the minute
	// already held dedupMaxPerMinute flows.
	DedupFull atomic.Uint64
	Dropped   atomic.Uint64
	// DroppedCounters counts interface counter snapshots dropped because
	// the counter queue was full. The flows those counters would be
	// checked against are still stored, so the gap has to be countable:
	// uncounted, a busy minute reads as an interface disagreeing with
	// its flows, and the collection itself was the cause.
	DroppedCounters atomic.Uint64
	ctrDropBatches  atomic.Uint64 // dropped counter batches, for log throttling
	WriteErrs       atomic.Uint64
	writeErrAt      atomic.Int64 // unix nanoseconds of the last failed write
	lastErr         atomic.Value
}

type dkey struct {
	src, dst     netip.Addr
	sport, dport uint16
	proto        uint8
}

type origin struct {
	exporter netip.Addr
	domain   uint32
	obs      uint64
	inIf     uint32
	outIf    uint32
	dir      uint8
}

func New(cfg Config, st *store.Store, inv *enrich.Inventory, asn *enrich.ASNDB, thr *enrich.Threats) *Pipeline {
	if cfg.L2Overhead < 0 || (cfg.L2Overhead == 0 && !cfg.L2Given) {
		cfg.L2Overhead = 18
	}
	if st != nil {
		from := cfg.MinuteDimsFrom
		if from.IsZero() {
			from = time.Now()
		}
		if err := st.EnableMinuteDims(from); err != nil {
			log.Printf("pipeline: summaries by the minute: %v", err)
		}
	}
	p := &Pipeline{
		cfg: cfg, st: st, Inv: inv, ASN: asn, Thr: thr,
		in:     make(chan []flow.Record, 4096),
		ctr:    make(chan []flow.IfCounters, 256),
		rTS:    map[store.TSKey]*store.Counters{},
		rHost:  map[store.HostKey]*store.Counters{},
		rDim:   map[store.DimKey]*store.Counters{},
		dedup:  map[time.Time]map[uint64]uint32{},
		seed:   maphash.MakeSeed(),
		expStr: map[netip.Addr]string{},
		wake:   make(chan struct{}, 1),
	}
	p.syncTracked()
	return p
}

// syncTracked tells the store which addresses the inventory names, so
// that the billing summaries keep their traffic by address even where no
// inventory network covers them. It does nothing while the list is as it
// was last time.
func (p *Pipeline) syncTracked() {
	if p.st == nil || p.Inv == nil {
		return
	}
	var addrs []string
	for _, pr := range p.Inv.Products() {
		for _, a := range pr.VIPs {
			addrs = append(addrs, a.Unmap().String())
		}
	}
	for _, pl := range p.Inv.Pools() {
		for _, a := range pl.Addrs {
			addrs = append(addrs, a.Unmap().String())
		}
	}
	for a := range p.Inv.Hosts() {
		addrs = append(addrs, a)
	}
	if len(p.Inv.Networks()) == 0 {
		// nothing marks an address as ours: keep them all
		addrs = append(addrs, store.TrackAll)
	}
	sort.Strings(addrs)
	key := strings.Join(addrs, ",")
	p.trackMu.Lock()
	defer p.trackMu.Unlock()
	if p.tracked != nil && *p.tracked == key {
		return
	}
	if err := p.st.SetTracked(addrs); err != nil {
		log.Printf("pipeline: the addresses billing keeps: %v", err)
		return
	}
	p.tracked = &key
}

// Submit queues records; when the queue is full they are counted as dropped.
func (p *Pipeline) Submit(recs []flow.Record) {
	if len(recs) == 0 {
		return
	}
	p.admission.RLock()
	defer p.admission.RUnlock()
	if p.stopping {
		p.Dropped.Add(uint64(len(recs)))
		return
	}
	select {
	case p.in <- recs:
	default:
		p.Dropped.Add(uint64(len(recs)))
	}
}

// SubmitCounters queues interface counter snapshots; when the queue is
// full they are counted as dropped, like records are.
func (p *Pipeline) SubmitCounters(c []flow.IfCounters) {
	if len(c) == 0 {
		return
	}
	p.admission.RLock()
	defer p.admission.RUnlock()
	if p.stopping {
		p.DroppedCounters.Add(uint64(len(c)))
		return
	}
	select {
	case p.ctr <- c:
	default:
		p.DroppedCounters.Add(uint64(len(c)))
		if b := p.ctrDropBatches.Add(1); b == 1 || b%1000 == 0 {
			log.Printf("pipeline: counter queue full, %d snapshot(s) dropped (%d so far); interface counters will have gaps", len(c), p.DroppedCounters.Load())
		}
	}
}

// Ingest processes records synchronously (used for backfill).
func (p *Pipeline) Ingest(recs []flow.Record) {
	p.mu.Lock()
	for i := range recs {
		p.process(&recs[i])
	}
	p.mu.Unlock()
}

// IngestCounters stores counter snapshots synchronously (used for backfill).
func (p *Pipeline) IngestCounters(cs []flow.IfCounters) {
	for _, c := range cs {
		if err := p.st.AppendCounter(c.Time, c.Exporter.Unmap().String(), c.IfIndex, c.Speed, c.InOctets, c.OutOctets, c.InPkts, c.OutPkts); err != nil {
			p.fail(err)
		}
	}
}

// Run processes queued records until ctx ends; the writer beside it writes
// rows every second, rollups every minute and seals hourly.
func (p *Pipeline) Run(ctx context.Context) {
	rowTick := time.NewTicker(time.Second)
	rollTick := time.NewTicker(time.Minute)
	sealTick := time.NewTicker(5 * time.Minute)
	defer rowTick.Stop()
	defer rollTick.Stop()
	defer sealTick.Stop()
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-p.wake:
				p.drain()
			}
		}
	}()
	for {
		select {
		case <-ctx.Done():
			p.admission.Lock()
			p.stopping = true
			p.admission.Unlock()
			for len(p.in) > 0 {
				p.Ingest(<-p.in)
				p.FlushRows()
			}
			p.FlushRows()
			for len(p.ctr) > 0 {
				p.IngestCounters(<-p.ctr)
			}
			p.FlushRollups()
			return
		case recs := <-p.in:
			now := time.Now()
			p.noteDelay(recs, now)
			p.mu.Lock()
			for i := range recs {
				p.process(&recs[i])
			}
			big := len(p.batch) > 50000
			if big {
				p.queueRows()
			}
			p.mu.Unlock()
			if big {
				p.submitJobs()
			}
		case cs := <-p.ctr:
			p.mu.Lock()
			p.queue(wjob{ctrs: cs})
			p.mu.Unlock()
			p.submitJobs()
		case <-rowTick.C:
			p.mu.Lock()
			p.queueRows()
			p.mu.Unlock()
			p.submitJobs()
		case now := <-rollTick.C:
			p.mu.Lock()
			p.queueRollups()
			p.mu.Unlock()
			p.submitJobs()
			p.updateSettle(now)
		case now := <-sealTick.C:
			p.mu.Lock()
			p.queueRows()
			p.queue(wjob{seal: now})
			p.mu.Unlock()
			p.submitJobs()
		}
	}
}

func (p *Pipeline) fail(err error) {
	p.WriteErrs.Add(1)
	p.writeErrAt.Store(time.Now().UnixNano())
	p.lastErr.Store(err.Error())
	log.Printf("pipeline: %v", err)
}

// RecentWriteError reports whether a write failed within the last d. A
// failure that has not happened again for that long no longer makes the
// installation unhealthy; the count of failures stays in WriteErrs.
func (p *Pipeline) RecentWriteError(d time.Duration) bool {
	at := p.writeErrAt.Load()
	return at != 0 && time.Since(time.Unix(0, at)) < d
}

// LastError returns the most recent write error text, if any.
func (p *Pipeline) LastError() string {
	if v, ok := p.lastErr.Load().(string); ok {
		return v
	}
	return ""
}

// FlushRows writes pending rows, and whatever was queued before them.
func (p *Pipeline) FlushRows() {
	p.mu.Lock()
	p.queueRows()
	p.mu.Unlock()
	p.drain()
}

// Forget drops what is held in memory from before t (everything for a
// zero t): the rows not written yet and the summaries of the minute being
// added up. Deleting data calls it first, or up to a minute of what was
// deleted would be written back a moment later.
func (p *Pipeline) Forget(t time.Time) {
	p.wmu.Lock() // a write under way finishes first
	defer p.wmu.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	old := func(ts time.Time) bool { return t.IsZero() || ts.Before(t) }
	forget := func(rows []store.Row, ts map[store.TSKey]*store.Counters, host map[store.HostKey]*store.Counters, dim map[store.DimKey]*store.Counters) []store.Row {
		for k := range ts {
			if old(k.TS) {
				delete(ts, k)
			}
		}
		for k := range host {
			if old(k.TS) {
				delete(host, k)
			}
		}
		for k := range dim {
			if old(k.TS) {
				delete(dim, k)
			}
		}
		return slices.DeleteFunc(rows, func(r store.Row) bool { return old(r.TS) })
	}
	p.batch = forget(p.batch, p.rTS, p.rHost, p.rDim)
	for i := range p.pending {
		j := &p.pending[i]
		j.rows = forget(j.rows, j.ts, j.host, j.dim)
	}
}

// Recover rebuilds the summaries of the last hours when the previous run
// stopped without writing them (a crash, kill -9 or power cut), and marks
// the summaries as in use until Stop.
func (p *Pipeline) Recover(now time.Time) {
	if !p.st.WasClean() {
		t0 := time.Now()
		from, err := p.st.RebuildRecentRollups(now)
		switch {
		case err != nil:
			p.fail(err)
		case !from.IsZero():
			log.Printf("pipeline: the last run did not stop cleanly; summaries since %s rebuilt in %s",
				from.Local().Format("2006-01-02 15:04"), time.Since(t0).Round(time.Millisecond))
		}
	}
	if err := p.st.MarkClean(false); err != nil {
		p.fail(err)
	}
}

// Stop writes everything held in memory and marks the summaries complete.
func (p *Pipeline) Stop() {
	p.FlushRows()
	p.FlushRollups()
	if err := p.st.FlushWriters(); err != nil {
		p.fail(err)
	}
	if p.WriteErrs.Load() == 0 {
		if err := p.st.MarkClean(true); err != nil {
			p.fail(err)
		}
	}
}

// FlushRollups writes accumulated rollup rows, and whatever was queued
// before them.
func (p *Pipeline) FlushRollups() {
	p.syncTracked()
	p.mu.Lock()
	p.queueRollups()
	p.mu.Unlock()
	p.drain()
}

func ipv4num(a netip.Addr) uint32 {
	if !a.Is4() {
		return 0
	}
	b := a.As4()
	return uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
}

// maxExporterStrings bounds the exporter string cache. Records arrive over
// UDP, so the source address cannot be trusted to be one of a few devices.
const maxExporterStrings = 4096

// exporterStr returns the exporter address as text, from the cache when it
// is already there; p.mu must be held.
func (p *Pipeline) exporterStr(a netip.Addr) string {
	a = a.Unmap()
	if s, ok := p.expStr[a]; ok {
		return s
	}
	s := a.String()
	if len(p.expStr) < maxExporterStrings {
		p.expStr[a] = s
	}
	return s
}

// process converts one record to rows; p.mu must be held.
func (p *Pipeline) process(r *flow.Record) {
	p.Records.Add(1)
	src, dst := r.Src.Unmap(), r.Dst.Unmap()
	if !src.IsValid() || !dst.IsValid() {
		return
	}
	// A time the database cannot hold, or one far in the future, would fail
	// the whole batch with it (other exporters' rows included) and push the
	// duplicate window ahead of real traffic.
	if !plausibleTime(r.End) || (!r.Start.IsZero() && !plausibleTime(r.Start)) {
		p.noteImplausible(r)
		return
	}
	mult := r.Mult
	if mult <= 0 {
		mult = 1
	}
	// Exports arrive over UDP from anyone who can reach the port. A
	// sampling rate or a byte count no device produces is refused, so that
	// one forged packet cannot add exabytes to the totals.
	if mult > maxMult || float64(r.Bytes)*mult > maxRecordBytes || float64(r.Packets)*mult > maxRecordBytes ||
		(r.Packets > 0 && r.Bytes/r.Packets > maxPacketBytes) {
		p.noteImplausible(r)
		return
	}
	srcIsClient := enrich.Role(r)
	client, server := src, dst
	cport, sport := r.SrcPort, r.DstPort
	if !srcIsClient {
		client, server = dst, src
		cport, sport = r.DstPort, r.SrcPort
	}
	_ = cport
	cliInt, srvInt := p.Inv.Internal(client), p.Inv.Internal(server)
	var dir uint8
	switch {
	case cliInt && !srvInt:
		dir = store.DirOutbound
	case !cliInt && srvInt:
		dir = store.DirInbound
	case cliInt && srvInt:
		dir = store.DirInternal
	default:
		dir = store.DirTransit
	}
	var peer netip.Addr
	switch dir {
	case store.DirOutbound, store.DirTransit:
		peer = server
	case store.DirInbound:
		peer = client
	}
	var cc, org string
	var asn uint32
	if peer.IsValid() {
		asn, cc, org = p.ASN.Lookup(peer)
		if asn == 0 {
			if peer == dst {
				asn = r.DstAS
			} else {
				asn = r.SrcAS
			}
		}
	}
	segIP := client
	if dir == store.DirInbound {
		segIP = server
	}
	threat := p.Thr.Match(server)
	if threat == "" {
		threat = p.Thr.Match(client)
	}
	svcPort := sport
	if r.Proto != 6 && r.Proto != 17 && r.Proto != 132 {
		svcPort = 0
	}
	app := enrich.App(r.Proto, svcPort)

	pkts := float64(r.Packets) * mult
	var wire, l3 float64
	if r.L2 {
		wire = float64(r.Bytes) * mult
		// the link-layer header as read from the frame (VLAN tags and MPLS
		// labels included) plus the FCS; a VLAN reported beside the frame,
		// as sFlow's switch record does, says nothing about the frame's tags
		hdr := 18.0
		if r.L2Hdr != 0 {
			hdr = float64(r.L2Hdr) + 4
		} else if r.VLAN != 0 {
			hdr += 4
		}
		l3 = math.Max(0, wire-pkts*hdr)
	} else {
		l3 = float64(r.Bytes) * mult
		oh := float64(p.cfg.L2Overhead)
		if r.VLAN != 0 {
			oh += 4
		}
		wire = l3 + pkts*oh
	}

	// client and server are src and dst, in one order or the other, so the
	// two strings are formatted once and shared rather than built twice.
	srcStr, dstStr := src.String(), dst.String()
	cliStr, srvStr := srcStr, dstStr
	if !srcIsClient {
		cliStr, srvStr = dstStr, srcStr
	}
	base := store.Row{
		Src: srcStr, Dst: dstStr, SPort: r.SrcPort, DPort: r.DstPort, Proto: r.Proto,
		Client: cliStr, Server: srvStr, Cli4: ipv4num(client), Srv4: ipv4num(server),
		SvcPort: svcPort, App: app, Exporter: p.exporterStr(r.Exporter), SrcType: uint8(r.Source),
		InIf: r.InIf, OutIf: r.OutIf, VLAN: r.VLAN, Encap: uint8(r.Encap), Dir: dir,
		PeerCC: cc, PeerASN: asn, PeerOrg: org, Segment: p.Inv.Segment(segIP), Threat: threat,
		TCPFlags: r.TCPFlags, Mult: float32(mult), SampKnown: r.SamplingKnown, CliInt: cliInt, SrvInt: srvInt,
	}
	key := dkey{src, dst, r.SrcPort, r.DstPort, r.Proto}
	org2 := origin{r.Exporter, r.Domain, r.Observation, r.InIf, r.OutIf, r.Direction}
	obsIf := observedIf(r)

	slices := p.minuteSlices(r.Start, r.End)
	// Each minute gets the rounded running total minus what earlier minutes
	// got, so the shares are never negative and add up exactly. (Rounding
	// each share on its own could leave the last one below zero, which
	// wrapped to nearly 2^64 as an unsigned counter.)
	var cum float64
	var bDone, wDone, pDone uint64
	for i, sl := range slices {
		row := base
		row.TS = sl.t
		cum += sl.frac
		if i == len(slices)-1 {
			cum = 1
			row.Flows = 1
		}
		b, w, pk := share(l3, cum, bDone), share(wire, cum, wDone), share(pkts, cum, pDone)
		bDone, wDone, pDone = bDone+b, wDone+w, pDone+pk
		row.Bytes, row.Wire, row.Pkts = b, w, pk
		row.Dup = p.isDup(sl.t, key, org2)
		p.batch = append(p.batch, row)
		p.noteObs(&row, obsIf)
		if row.Dup {
			p.DupRows.Add(1)
			continue
		}
		p.rollup(&row, peer.IsValid())
	}
}

type slice struct {
	t    time.Time
	frac float64
}

// minuteSlices splits [start, end] into minute buckets weighted by overlap.
// share is how much of total belongs to this minute: the rounded running
// total up to it, less what the minutes before it already got.
func share(total, cum float64, done uint64) uint64 {
	upTo := math.Round(total * min(cum, 1))
	if upTo <= float64(done) {
		return 0
	}
	return uint64(upTo) - done
}

// minuteSlices splits the record's span into minute buckets, reusing the
// pipeline's buffer. The result is valid until the next call, which is why
// process consumes it before returning; p.mu must be held.
func (p *Pipeline) minuteSlices(start, end time.Time) []slice {
	p.slbuf = minuteSlices(p.slbuf[:0], start, end)
	return p.slbuf
}

func minuteSlices(out []slice, start, end time.Time) []slice {
	start, end = start.UTC(), end.UTC()
	if end.IsZero() {
		end = time.Now().UTC()
	}
	if start.IsZero() || !start.Before(end) {
		return append(out, slice{end.Truncate(time.Minute), 1})
	}
	if end.Sub(start) > 6*time.Hour { // implausible; keep the last hour
		start = end.Add(-time.Hour)
	}
	total := end.Sub(start).Seconds()
	for b := start.Truncate(time.Minute); b.Before(end); b = b.Add(time.Minute) {
		lo, hi := b, b.Add(time.Minute)
		if lo.Before(start) {
			lo = start
		}
		if hi.After(end) {
			hi = end
		}
		ov := hi.Sub(lo).Seconds()
		if ov <= 0 {
			continue
		}
		out = append(out, slice{b, ov / total})
	}
	if len(out) == 0 {
		return append(out, slice{end.Truncate(time.Minute), 1})
	}
	return out
}

// dedupWindow is how far back reports of the same minute are compared:
// exporters report a flow up to their active timeout (plus any wait for a
// sampling rate) after it happened.
const dedupWindow = 8 * time.Minute

// dedupMaxPerMinute caps the flows remembered per minute (about 25 MB), so a
// flood of distinct flows cannot grow memory beyond 8 × that. Flows beyond
// it are counted in DedupFull and treated as not duplicated.
var dedupMaxPerMinute = 1_000_000

// isDup reports whether another observation point already reported this
// packet direction in this minute.
//
// Only hashes are kept: 64 bits of the 5-tuple and 32 of the observation
// point, about 25 bytes per flow and minute instead of about 200. At the
// design rate (300,000 flows a minute, nearly all with distinct ports) the
// table holds about 60 MB. Two different flows in the same minute share a
// 64-bit hash with a probability of about 1 in 10^9 per minute.
func (p *Pipeline) isDup(t time.Time, k dkey, o origin) bool {
	if t.After(time.Now().Add(time.Hour)) {
		return false // far ahead of the clock: never moves the window
	}
	if t.After(p.newest) {
		p.newest = t
		for m := range p.dedup {
			if m.Before(t.Add(-dedupWindow)) {
				delete(p.dedup, m)
			}
		}
	}
	if t.Before(p.newest.Add(-dedupWindow)) {
		return false // older than anything kept: nothing to compare with
	}
	m := p.dedup[t]
	if m == nil {
		m = map[uint64]uint32{}
		p.dedup[t] = m
	}
	kh := maphash.Comparable(p.seed, k)
	oh := uint32(maphash.Comparable(p.seed, o))
	prev, ok := m[kh]
	if !ok {
		if len(m) >= dedupMaxPerMinute {
			if p.DedupFull.Add(1) == 1 {
				log.Printf("pipeline: more than %d distinct flows in a minute; flows beyond that are not checked for duplicates", dedupMaxPerMinute)
			}
			return false
		}
		m[kh] = oh
		return false
	}
	return prev != oh
}

// observedIf is the interface a flow was sampled on: the sFlow data source
// when it is an interface, else the ingress or egress interface as the
// exporter's flowDirection says; 0 when it cannot be told.
func observedIf(r *flow.Record) uint32 {
	switch {
	case r.Observation != 0 && r.Observation>>32 == 0:
		return uint32(r.Observation)
	case r.Direction == 0:
		return r.InIf
	case r.Direction == 1:
		return r.OutIf
	}
	return 0
}

// noteObs counts each row, duplicates included, under the interface it was
// sampled on (dim obsif, "exporter/ifindex"), or under its exporter when that
// is unknown (dim obsunk). The interface list uses it to tell the sampled
// interfaces from the ones only seen as the other end of their flows.
func (p *Pipeline) noteObs(r *store.Row, obsIf uint32) {
	c := store.Counters{Bytes: r.Bytes, Wire: r.Wire, Pkts: r.Pkts, Flows: uint64(r.Flows)}
	k := store.DimKey{TS: r.TS.Truncate(time.Hour), Dim: "obsunk", Val: r.Exporter}
	if obsIf != 0 {
		k.Dim, k.Val = "obsif", r.Exporter+"/"+strconv.FormatUint(uint64(obsIf), 10)
	}
	if v := p.rDim[k]; v != nil {
		v.Add(c)
	} else {
		p.rDim[k] = &c
	}
}

func (p *Pipeline) rollup(r *store.Row, hasPeer bool) {
	c := store.Counters{Bytes: r.Bytes, Wire: r.Wire, Pkts: r.Pkts, Flows: uint64(r.Flows)}
	add := func(m map[store.DimKey]*store.Counters, k store.DimKey) {
		if v := m[k]; v != nil {
			v.Add(c)
		} else {
			cc := c
			m[k] = &cc
		}
	}
	tk := store.TSKey{TS: r.TS, App: r.App}
	if v := p.rTS[tk]; v != nil {
		v.Add(c)
	} else {
		cc := c
		p.rTS[tk] = &cc
	}
	hour := r.TS.Truncate(time.Hour)
	// the dimensions are kept by the minute from the mark on, by the hour
	// before it, which is what the rebuild writes too (store/dimmin.go)
	minute := r.TS.Truncate(time.Minute)
	var mark time.Time
	if p.st != nil {
		mark = p.st.MinuteDimsFrom()
	}
	if mark.IsZero() || minute.Before(mark) {
		minute = hour
	}
	for _, hk := range [...]store.HostKey{{TS: hour, IP: r.Client, Role: 1, Internal: r.CliInt}, {TS: hour, IP: r.Server, Role: 2, Internal: r.SrvInt}} {
		if v := p.rHost[hk]; v != nil {
			v.Add(c)
		} else {
			cc := c
			p.rHost[hk] = &cc
		}
	}
	country := r.PeerCC
	if r.Dir == store.DirInternal {
		country = "__internal__"
	}
	proto := "tcp"
	if r.Proto == 17 {
		proto = "udp"
	} else if r.Proto != 6 {
		proto = strconv.Itoa(int(r.Proto))
	}
	// A fixed array rather than a slice literal, and concatenation rather
	// than Sprintf: this runs once per row, and both otherwise allocate.
	dims := [...]store.DimKey{
		{TS: minute, Dim: "app", Val: r.App},
		{TS: minute, Dim: "port", Val: strconv.Itoa(int(r.SvcPort)) + "/" + proto + "\t" + r.App},
		{TS: minute, Dim: "country", Val: country},
		{TS: minute, Dim: "proto", Val: strconv.Itoa(int(r.Proto))},
		{TS: minute, Dim: "dir", Val: strconv.Itoa(int(r.Dir))},
		{TS: minute, Dim: "exporter", Val: r.Exporter},
		{TS: minute, Dim: "segment", Val: r.Segment},
		{TS: minute, Dim: "encap", Val: strconv.Itoa(int(r.Encap))},
		{TS: minute, Dim: "vlan", Val: strconv.Itoa(int(r.VLAN))},
	}
	for _, k := range dims {
		add(p.rDim, k)
	}
	if r.PeerASN != 0 {
		add(p.rDim, store.DimKey{TS: minute, Dim: "asn",
			Val: strconv.FormatUint(uint64(r.PeerASN), 10) + "\t" + r.PeerOrg})
	}
	_ = hasPeer
}

// The pipeline tracks how late data arrives: the time from the start of a
// flow to its arrival here, weighted by its bytes. Until a flow is exported
// the minutes it covers are incomplete. sFlow arrives at once; NetFlow and
// IPFIX after the device's active timeout. The delay used is the one by
// which 97% of the bytes have arrived, over the last two minutes.
var delayEdges = []time.Duration{2 * time.Second, 5 * time.Second, 10 * time.Second, 20 * time.Second, 30 * time.Second,
	45 * time.Second, time.Minute, 90 * time.Second, 2 * time.Minute}

const maxSettle = 2 * time.Minute

type delayHist struct{ cur, prev [10]float64 }

func (p *Pipeline) noteDelay(recs []flow.Record, now time.Time) {
	p.dmu.Lock()
	defer p.dmu.Unlock()
	for i := range recs {
		r := &recs[i]
		d, b := now.Sub(r.Start), float64(r.Bytes)*max(r.Mult, 1)
		k := len(delayEdges)
		for j, e := range delayEdges {
			if d <= e {
				k = j
				break
			}
		}
		p.delays.cur[k] += max(b, 1)
	}
}

// updateSettle tells the store how far back data is complete.
func (p *Pipeline) updateSettle(time.Time) {
	p.dmu.Lock()
	h := p.delays
	p.delays.prev, p.delays.cur = p.delays.cur, [10]float64{}
	p.dmu.Unlock()
	var sum [10]float64
	tot := 0.0
	for k := range sum {
		sum[k] = h.cur[k] + h.prev[k]
		tot += sum[k]
	}
	if tot == 0 {
		return
	}
	s, acc := maxSettle, 0.0
	for k, e := range delayEdges {
		acc += sum[k]
		if acc >= 0.97*tot {
			s = e
			break
		}
	}
	store.SetSettle(s + time.Second)
}

// Limits on one record, far above anything a device exports: a sampling
// rate of 1 in 16.7 million, and 64 TiB counted for a single record.
const (
	maxMult        = 1 << 24
	maxRecordBytes = 1 << 46
	// maxPacketBytes is the largest average packet accepted: far above a
	// jumbo frame, and as large as the coalesced packets (GRO, BIG TCP) that
	// a host agent can sample, which Linux builds up to 512 KiB. A larger
	// one is refused here, where it is counted and logged.
	maxPacketBytes = 512 << 10
)

// plausibleTime reports whether t is a time a flow can have: from 1990 to
// two days ahead of this machine's clock.
func plausibleTime(t time.Time) bool {
	return t.IsZero() || (t.Year() >= 1990 && t.Before(time.Now().Add(48*time.Hour)))
}

// noteImplausible counts a refused record and says so in the log: the
// first one, then every thousandth.
func (p *Pipeline) noteImplausible(r *flow.Record) {
	if n := p.Implausible.Add(1); n == 1 || n%1000 == 0 {
		log.Printf("pipeline: refused %d record(s) with an impossible sampling rate, size or time; latest from %s", n, r.Exporter)
	}
}

// PurgeExporter deletes everything one device exported. What is still held
// in memory is written first, so that it is deleted with the rest.
func (p *Pipeline) PurgeExporter(exporter string) (store.PurgeSize, error) {
	p.FlushRows()
	p.FlushRollups()
	return p.st.PurgeExporter(exporter)
}
