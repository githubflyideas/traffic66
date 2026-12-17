// Package nf decodes NetFlow v5, NetFlow v9 (RFC 3954) and IPFIX (RFC 7011).
//
// A Decoder keeps per-exporter template and sampling state. Records whose
// sampling rate is not yet known are held until the exporter declares it or
// the hold time runs out.
package nf

import (
	"container/list"
	"errors"
	"net/netip"
	"sort"
	"sync"
	"time"

	"github.com/githubflyideas/traffic66/internal/flow"
)

// Stats are cumulative counters for one exporter session.
type Stats struct {
	Source      flow.Source
	Exporter    netip.Addr
	Domain      uint32
	Packets     uint64
	Records     uint64
	LostRecords uint64 // estimated from sequence numbers
	LostPackets uint64
	NoTemplate  uint64 // data sets that arrived before their template (held)
	// RefusedTemplates counts templates not kept because the session already
	// holds the most it keeps.
	RefusedTemplates uint64
	NoAddress        uint64   // data records without a source and destination address, not counted
	DroppedSets      uint64   // held data sets discarded because the template never came
	Pending          int      // records waiting for a sampling rate
	SamplingState    string   // "known", "waiting", "assumed1"
	Sampling         uint32   // exporter-wide rate if known
	Rates            []uint32 // every declared rate (exporter, sampler, interface)
	Templates        int
	TemplateInfo     []string // the templates seen and their field ids
	// DirField: "yes" when the data templates carry flowDirection (61), so
	// the interface each flow was sampled on is known; "no" when they do
	// not; "" before any data template.
	DirField string
	// LossComp is the multiplier currently applied to make up for records
	// lost in transit (1 = no loss).
	LossComp float64
	LastSeen time.Time
	// FirstSeen is when the first datagram of this session arrived, so a
	// page can say how long it has been waiting for a template or a rate.
	FirstSeen time.Time
	ClockSkew time.Duration
	// ClockFix is the shift applied to this device's record times, or
	// zero: its clock is off by a steady amount, so its times are moved
	// back by that amount rather than each one by its own distance from
	// the arrival time. See Decoder.Correction.
	ClockFix time.Duration
}

type key struct {
	addr   netip.Addr
	domain uint32
	src    flow.Source
}

type fieldSpec struct {
	id    uint16
	ent   uint32
	len   uint16 // 0xFFFF = variable (IPFIX)
	scope bool
}

type template struct {
	fields  []fieldSpec
	options bool
	// NetFlow v9 option scope fields use their own type space.
	nf9Scope bool
	// nsel: a firewall event template (Cisco ASA NSEL: an event field
	// and the event time). Event logging is never sampled.
	nsel bool
}

type heldSet struct {
	body []byte
	hdr  msgHeader
	at   time.Time
}

type pendingRec struct {
	rec flow.Record
	ref samplerRef
	at  time.Time
}

type samplerRef struct {
	samplerID  uint32
	hasSampler bool
	inIf       uint32
	outIf      uint32
	// nsel: the record is a firewall event (isNSEL), so with no rate
	// declared anywhere it is unsampled rather than waiting for one
	nsel bool
}

type session struct {
	skewEst   time.Duration // smoothed export-time minus arrival-time
	skewN     int           // datagrams the estimate is built on
	stats     Stats
	templates map[uint16]*template
	held      map[uint16][]heldSet
	heldBytes int
	heldSets  int
	fields    int // fields in the templates kept

	// sampling tables
	bySampler map[uint32]uint32
	byIf      map[uint32]uint32
	// rateN counts the entries of bySampler and byIf by rate, so the one
	// rate they agree on (onlyRate) is known without walking them
	rateN   map[uint32]int
	def     uint32
	assumed bool

	pending []pendingRec

	tmplDesc map[uint16]string // templates seen, for the sources page
	tmplDir  map[uint16]bool   // data templates: whether they carry flowDirection

	initMs int64

	// admission: the decoder this session is accounted in, and where it
	// stands in the decoder's recency lists
	dec  *Decoder
	k    key
	el   *list.Element
	busy bool // has delivered records (see delivered)

	seqInit    bool
	nextSeq    uint32
	recsPerPkt float64

	// running totals per flow, for exporters that send octetTotalCount
	tot totals

	// loss compensation window
	winRecv, winLost float64
	winAt            time.Time
	comp             float64
	compSet          bool // comp has been computed at least once
}

func newSession(k key) *session {
	return &session{
		stats:     Stats{Source: k.src, Exporter: k.addr, Domain: k.domain, LossComp: 1},
		comp:      1,
		templates: map[uint16]*template{},
		held:      map[uint16][]heldSet{},
		bySampler: map[uint32]uint32{},
		byIf:      map[uint32]uint32{},
		rateN:     map[uint32]int{},
		k:         k,
	}
}

// Decoder holds state for all NetFlow/IPFIX exporters.
type Decoder struct {
	mu       sync.Mutex
	sessions map[key]*session
	// HoldFor is how long records wait for a sampling rate.
	HoldFor time.Duration
	// MaxPending caps held records per session.
	MaxPending int
	// MaxPendingTotal caps the records waiting for a sampling rate, all
	// sessions together; MaxPending caps them per session.
	MaxPendingTotal int
	// MaxSessions caps the number of exporter sessions, so that datagrams
	// from many (spoofed) source addresses cannot grow memory without bound.
	MaxSessions int
	// Unsampled lists exporters known to export every packet.
	Unsampled map[netip.Addr]bool
	// byAddr is the last rate an exporter declared, in any domain.
	byAddr map[netip.Addr]uint32
	// perAddr is how many sessions each source address has.
	perAddr map[netip.Addr]int
	// pendingTotal is the records waiting for a sampling rate, all sessions together.
	pendingTotal int

	// Budgets for all sessions together. Each session has its own limits
	// (maxTemplates, maxSessionFields, maxHeldSets, the 4 MB of held data),
	// but ten thousand sessions times those is far more memory than a
	// collector has, and a session costs one datagram from a forged
	// address. The totals below are what the whole decoder may hold.
	MaxTemplatesTotal int
	MaxFieldsTotal    int
	MaxHeldBytesTotal int // held data sets, each counted with heldOverhead
	templatesTotal    int
	fieldsTotal       int
	heldBytesTotal    int

	// Sessions by recency: fresh holds those that have not delivered a
	// record, busy those that have. When a table or budget is full, the
	// least recently heard fresh session makes room, so datagrams that
	// only open sessions (from any number of forged addresses) cannot
	// keep a real exporter out; a busy session is given up only after
	// it has been silent for emptyIdle.
	fresh, busy *list.List
	// Evicted counts sessions given up to make room.
	Evicted uint64
}

func NewDecoder() *Decoder {
	return &Decoder{
		sessions:        map[key]*session{},
		HoldFor:         5 * time.Minute,
		MaxPending:      200000,
		MaxPendingTotal: 250000,
		MaxSessions:     10000,
		Unsampled:       map[netip.Addr]bool{},
		byAddr:          map[netip.Addr]uint32{},
		perAddr:         map[netip.Addr]int{},

		MaxTemplatesTotal: 100000,
		MaxFieldsTotal:    1 << 20,
		MaxHeldBytesTotal: 32 << 20,
		fresh:             list.New(),
		busy:              list.New(),
	}
}

// heldOverhead is what a held data set costs beyond its bytes (the slice,
// its header and time, the map slot), so that empty data sets are not free.
const heldOverhead = 160

var ErrUnknownVersion = errors.New("nf: unknown version")

// ErrTooManyExporters is returned when MaxSessions exporters are tracked
// already and a datagram arrives from a new one.
var ErrTooManyExporters = errors.New("nf: too many exporters")

// sessionIdle is how long a silent exporter's session is kept.
const sessionIdle = 24 * time.Hour

// emptyIdle is how long a session that has not yet produced a record is kept.
const emptyIdle = 10 * time.Minute

// evictionWindow is how many of the least recently heard sessions are
// weighed when one has to be given up.
const evictionWindow = 64

// What is kept per exporter session and per source address is bounded, so
// that the state a device (or anything sending as one) can make the decoder
// hold has an upper limit. The numbers are far above what real devices use.
const (
	maxTemplates      = 512   // templates per session
	maxTemplateFields = 256   // fields in one template
	maxSessionFields  = 2048  // fields in all of a session\'s templates
	maxSamplingRefs   = 1024  // sampler ids, and interface rates, each, per session
	maxHeldSets       = 256   // data sets waiting for their template, per session
	maxDomainsPerAddr = 256   // observation domains tracked per source address
	maxAddrRates      = 10000 // source addresses whose rate other domains may borrow
)

// Result is the output of one Decode or Flush call.
type Result struct {
	Records []flow.Record
}

// Decode parses one UDP payload from exporter addr.
func (d *Decoder) Decode(b []byte, addr netip.Addr, now time.Time) (Result, error) {
	if len(b) < 2 {
		return Result{}, ErrUnknownVersion
	}
	switch uint16(b[0])<<8 | uint16(b[1]) {
	case 5:
		return d.decodeV5(b, addr, now)
	case 9:
		return d.decodeV9(b, addr, now)
	case 10:
		return d.decodeIPFIX(b, addr, now)
	}
	return Result{}, ErrUnknownVersion
}

func (d *Decoder) session(k key, now time.Time) *session {
	s := d.sessions[k]
	if s != nil {
		d.mark(s)
		return s
	}
	if d.perAddr[k.addr] >= maxDomainsPerAddr {
		return nil
	}
	if d.MaxSessions > 0 && len(d.sessions) >= d.MaxSessions && !d.makeRoom(nil, now) {
		return nil
	}
	s = newSession(k)
	s.dec = d
	d.sessions[k] = s
	d.perAddr[k.addr]++
	if d.fresh == nil {
		d.fresh, d.busy = list.New(), list.New()
	}
	s.el = d.fresh.PushFront(s)
	return s
}

// mark moves a session to the front of its recency list, and from the
// fresh list to the busy one once it has delivered records.
func (d *Decoder) mark(s *session) {
	if s.el == nil {
		return
	}
	if !s.busy && s.delivered() {
		d.fresh.Remove(s.el)
		s.busy = true
		s.el = d.busy.PushFront(s)
		return
	}
	if s.busy {
		d.busy.MoveToFront(s.el)
	} else {
		d.fresh.MoveToFront(s.el)
	}
}

// makeRoom gives up one session so that another can be opened or a budget
// met: the least recently heard session that has delivered nothing, or
// failing that the least recently heard one silent for emptyIdle. keep is
// never chosen. It reports whether a session was given up.
func (d *Decoder) makeRoom(keep *session, now time.Time) bool {
	if d.fresh == nil {
		return false
	}
	// Of the evictionWindow least recently heard sessions that have
	// delivered nothing, the one given up is from the address with the
	// most sessions (the oldest of them on a tie): a burst of new sessions
	// from a few addresses uses up its own places first, and does not push
	// out an exporter that has one session and is still setting up.
	var victim *session
	seen := 0
	for e := d.fresh.Back(); e != nil && seen < evictionWindow; {
		s := e.Value.(*session)
		e = e.Prev()
		if s == keep {
			continue
		}
		if s.delivered() {
			// delivered since it was last marked: busy, not a candidate
			d.mark(s)
			continue
		}
		seen++
		if victim == nil || d.perAddr[s.k.addr] > d.perAddr[victim.k.addr] {
			victim = s
		}
	}
	if victim != nil {
		d.remove(victim)
		d.Evicted++
		return true
	}
	if e := d.busy.Back(); e != nil {
		s := e.Value.(*session)
		if s != keep && now.Sub(s.stats.LastSeen) > emptyIdle {
			d.remove(s)
			d.Evicted++
			return true
		}
	}
	return false
}

// delivered reports whether the session has passed on a record: decoded
// more than it still holds waiting for a sampling rate. Records that only
// wait do not count: datagrams from forged sources can carry records as
// easily as templates, and a session that only collects waiting records
// is no more an exporter than one that only collects templates.
func (s *session) delivered() bool { return s.stats.Records > uint64(len(s.pending)) }

// remove forgets a session and gives back everything it was counted for,
// records waiting in it for a sampling rate included.
func (d *Decoder) remove(s *session) {
	k := s.k
	if d.sessions[k] != s {
		return
	}
	delete(d.sessions, k)
	if s.el != nil {
		if s.busy {
			d.busy.Remove(s.el)
		} else {
			d.fresh.Remove(s.el)
		}
		s.el = nil
	}
	d.setPending(s, nil)
	d.templatesTotal -= len(s.templates)
	d.fieldsTotal -= s.fields
	for _, hs := range s.held {
		for _, h := range hs {
			s.dropHeld(h)
		}
	}
	s.held = map[uint16][]heldSet{}
	if d.perAddr[k.addr]--; d.perAddr[k.addr] <= 0 {
		delete(d.perAddr, k.addr)
		delete(d.byAddr, k.addr)
	}
}

// Stats returns a snapshot of every exporter session.
func (d *Decoder) Stats() []Stats {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]Stats, 0, len(d.sessions))
	for _, s := range d.sessions {
		st := s.stats
		st.ClockFix = s.fix()
		st.Pending = len(s.pending)
		st.Templates = len(s.templates)
		for _, v := range s.tmplDesc {
			st.TemplateInfo = append(st.TemplateInfo, v)
		}
		sort.Strings(st.TemplateInfo)
		for _, d := range s.tmplDir {
			if d {
				st.DirField = "yes"
				break
			}
			st.DirField = "no"
		}
		st.Sampling = s.def
		st.LossComp = s.comp
		seen := map[uint32]bool{}
		add := func(r uint32) {
			if r > 0 && !seen[r] {
				seen[r] = true
				st.Rates = append(st.Rates, r)
			}
		}
		add(s.def)
		for _, r := range s.bySampler {
			add(r)
		}
		for _, r := range s.byIf {
			add(r)
		}
		sort.Slice(st.Rates, func(i, j int) bool { return st.Rates[i] < st.Rates[j] })
		switch {
		case s.assumed && len(st.Rates) == 0 && d.byAddr[s.stats.Exporter] == 0:
			// counted 1:1 at first, but a rate has been declared since:
			// what arrives now is counted with it
			st.SamplingState = "assumed1"
		case len(s.pending) > 0:
			st.SamplingState = "waiting"
		default:
			st.SamplingState = "known"
		}
		out = append(out, st)
	}
	return out
}

// Flush releases held records older than HoldFor, drops held data sets
// whose template never arrived, and forgets exporters silent for a day.
// After the first timeout an exporter that never declared a rate is treated
// as unsampled.
func (d *Decoder) Flush(now time.Time) Result {
	d.mu.Lock()
	defer d.mu.Unlock()
	var res Result
	for k, s := range d.sessions {
		// Held data sets whose template never arrived are dropped.
		for id, hs := range s.held {
			keep := hs[:0]
			for _, h := range hs {
				if now.Sub(h.at) < d.HoldFor {
					keep = append(keep, h)
				} else {
					s.stats.DroppedSets++
					s.dropHeld(h)
				}
			}
			if len(keep) == 0 {
				delete(s.held, id)
			} else {
				s.held[id] = keep
			}
		}
		if len(s.pending) > 0 && now.Sub(s.pending[0].at) >= d.HoldFor {
			s.assumed = true
			for _, p := range s.pending {
				r := p.rec
				r.Sampling = 1
				r.Mult = s.comp
				r.SamplingKnown = false
				res.Records = append(res.Records, r)
			}
			d.setPending(s, s.pending[:0])
		}
		idle := sessionIdle
		if s.stats.Records == 0 {
			idle = emptyIdle
		}
		if len(s.pending) == 0 && len(s.held) == 0 && now.Sub(s.stats.LastSeen) > idle {
			if s.dec == nil {
				// made outside session(); not in the recency lists
				delete(d.sessions, k)
				if d.perAddr[k.addr]--; d.perAddr[k.addr] <= 0 {
					delete(d.perAddr, k.addr)
					delete(d.byAddr, k.addr)
				}
				continue
			}
			d.remove(s)
		}
	}
	return res
}

func (d *Decoder) rateFor(s *session, rec *flow.Record, ref samplerRef, inRecordRate uint32) uint32 {
	rate := inRecordRate
	if rate == 0 && ref.hasSampler {
		rate = s.bySampler[ref.samplerID]
	}
	if rate == 0 {
		rate = s.byIf[ref.inIf]
	}
	if rate == 0 && ref.outIf != 0 {
		// sampling configured on the egress interface
		rate = s.byIf[ref.outIf]
	}
	if rate == 0 {
		rate = s.def
	}
	if rate == 0 {
		// one rate declared for a sampler or interface the record does not
		// name: it is the only one there is
		rate = s.onlyRate()
	}
	if rate == 0 {
		// declared by the same device in another observation domain (line
		// cards export under their own ids)
		rate = d.byAddr[rec.Exporter]
	}
	if rate == 0 && ref.nsel {
		rate = 1
	}
	return rate
}

// lendable is the rate this session may lend to another observation
// domain of the same device: the single rate it declares, counting the
// exporter-wide one and the scoped ones together. A device that declares
// more than one has nothing to lend, because the borrower cannot tell
// which of them is its own.
func (s *session) lendable() uint32 {
	r := s.onlyRate()
	switch {
	case s.def == 0:
		return r
	case r == 0 || r == s.def:
		return s.def
	}
	return 0
}

// onlyRate is the session's rate when all its declared rates agree. It
// reads the count of entries by rate, not the tables themselves: walking
// them for every record cost a scan of the table per record.
func (s *session) onlyRate() uint32 {
	if len(s.rateN) != 1 {
		return 0
	}
	for r := range s.rateN {
		return r
	}
	return 0
}

// setRate puts rate under id in m (bySampler or byIf), keeping rateN and
// the table's limit.
func (s *session) setRate(m map[uint32]uint32, id, rate uint32) {
	old, ok := m[id]
	if !ok && len(m) >= maxSamplingRefs {
		return
	}
	if s.rateN == nil {
		s.rateN = map[uint32]int{}
	}
	if ok {
		if old == rate {
			return
		}
		if s.rateN[old]--; s.rateN[old] <= 0 {
			delete(s.rateN, old)
		}
	}
	m[id] = rate
	s.rateN[rate]++
}

// resolve fills in the sampling multiplier or queues the record.
func (d *Decoder) resolve(s *session, rec flow.Record, ref samplerRef, inRecordRate uint32, now time.Time, out *[]flow.Record) {
	rate := d.rateFor(s, &rec, ref, inRecordRate)
	if rate == 0 && (s.assumed || d.Unsampled[rec.Exporter]) {
		rec.Sampling, rec.Mult, rec.SamplingKnown = 1, s.comp, !s.assumed
		*out = append(*out, rec)
		return
	}
	if rate == 0 {
		if len(s.pending) >= d.MaxPending || d.pendingTotal >= d.MaxPendingTotal {
			// The oldest record leaves unscaled rather than silently
			// vanishing; the new one does when this session holds none.
			if len(s.pending) == 0 {
				rec.Sampling, rec.Mult = 1, 1
				*out = append(*out, rec)
				return
			}
			old := s.pending[0]
			old.rec.Sampling, old.rec.Mult = 1, 1
			*out = append(*out, old.rec)
			d.setPending(s, s.pending[1:])
		}
		d.setPending(s, append(s.pending, pendingRec{rec: rec, ref: ref, at: now}))
		return
	}
	rec.Sampling = rate
	rec.Mult = float64(rate) * s.comp
	rec.SamplingKnown = true
	*out = append(*out, rec)
}

// retryPending re-resolves held records after new sampling info arrives.
func (d *Decoder) retryPending(s *session, out *[]flow.Record) {
	keep := s.pending[:0]
	for _, p := range s.pending {
		rate := d.rateFor(s, &p.rec, p.ref, 0)
		if rate == 0 {
			keep = append(keep, p)
			continue
		}
		p.rec.Sampling, p.rec.Mult, p.rec.SamplingKnown = rate, float64(rate)*s.comp, true
		*out = append(*out, p.rec)
	}
	d.setPending(s, keep)
}

// setPending replaces a session's waiting records, keeping the total.
func (d *Decoder) setPending(s *session, p []pendingRec) {
	d.pendingTotal += len(p) - len(s.pending)
	s.pending = p
}

// seq tracks sequence continuity. unit is how many sequence steps this
// message consumed (1 for v9 packets, record count for v5 and IPFIX).
// Gaps are counted as lost; a message that arrives late after a gap was
// counted takes its share back out, so reordering is not reported as loss.
func (s *session) seq(seq uint32, unit uint32, recs uint32, now time.Time) {
	var lostRecs float64
	if s.seqInit {
		diff := int32(seq - s.nextSeq)
		switch {
		case diff > 0 && diff < 1<<20:
			gap := uint64(diff)
			if s.stats.Source == flow.SrcNetFlow9 {
				s.stats.LostPackets += gap
				lostRecs = float64(gap) * s.recsPerPkt
			} else {
				lostRecs = float64(gap)
				if s.recsPerPkt > 0 {
					s.stats.LostPackets += uint64(float64(gap) / s.recsPerPkt)
				}
			}
			s.stats.LostRecords += uint64(lostRecs)
		case diff < 0 && -diff < 1<<20:
			// late arrival: it was counted as lost when the gap opened
			back := float64(recs)
			if s.stats.Source == flow.SrcNetFlow9 && s.stats.LostPackets > 0 {
				s.stats.LostPackets--
			}
			if back > float64(s.stats.LostRecords) {
				back = float64(s.stats.LostRecords)
			}
			s.stats.LostRecords -= uint64(back)
			lostRecs = -back
		}
	}
	if !s.seqInit || int32(seq-s.nextSeq) >= 0 {
		s.nextSeq = seq + unit
	}
	s.seqInit = true
	if recs > 0 {
		if s.recsPerPkt == 0 {
			s.recsPerPkt = float64(recs)
		} else {
			s.recsPerPkt = s.recsPerPkt*0.95 + float64(recs)*0.05
		}
	}
	s.updateComp(float64(recs), lostRecs, now)
}

// compWindow is how often the loss compensation multiplier is refreshed.
const compWindow = 5 * time.Second

// updateComp keeps a decaying window of received and lost records and
// derives the multiplier that restores the lost share of the totals.
func (s *session) updateComp(recv, lost float64, now time.Time) {
	s.winRecv += recv
	s.winLost += lost
	if s.winLost < 0 {
		s.winLost = 0
	}
	if s.winAt.IsZero() {
		s.winAt = now
	}
	// The first multiplier is computed as soon as 100 records have been
	// seen, so a session that starts out lossy is compensated from its
	// first seconds; after that the window is refreshed every 5 s.
	first := !s.compSet && s.winRecv+s.winLost >= 100 && s.winRecv > 0
	if !first && now.Sub(s.winAt) < compWindow {
		return
	}
	if first || s.winRecv >= 100 {
		s.compSet = true
		c := (s.winRecv + s.winLost) / s.winRecv
		if c > 2 { // more than half missing: do not guess
			c = 2
		}
		if c < 1.005 { // below 0.5% loss (or a reorder straddling windows) do nothing
			c = 1
		}
		s.comp = c
	}
	s.winRecv *= 0.5
	s.winLost *= 0.5
	s.winAt = now
}

func (s *session) touch(now time.Time, exportTime time.Time) {
	s.stats.Packets++
	s.stats.LastSeen = now
	if s.stats.FirstSeen.IsZero() {
		s.stats.FirstSeen = now
	}
	if !exportTime.IsZero() {
		sk := exportTime.Sub(now)
		s.stats.ClockSkew = sk
		s.noteSkew(sk)
	}
}

// Clock correction. A device whose clock is off — a time zone set as if it
// were UTC, a clock set by hand — stamps every export with the error, so
// the error can be measured on the export headers (export time minus
// arrival) and taken off the records. The first datagram gives the offset
// and correction starts with it; later ones smooth it, so one datagram's
// network delay does not move it about. A change of clockJump or more is
// followed at once rather than smoothed: a device whose clock was set or
// whose NTP came up jumps, and smoothing would apply the old offset to the
// next dozen datagrams. Within clockMin the clock is called right (network
// delay and a second's rounding are not a fault), and an offset that comes
// back within it ends the correction at once. Beyond clockMax it is not a
// time zone or a drift but a clock that was never set, and the records
// take the arrival time instead.
const (
	clockMin   = 2 * time.Minute
	clockJump  = 6 * time.Hour
	clockMax   = 366 * 24 * time.Hour
	clockAlpha = 5 // each datagram moves the estimate a fifth of the way
)

func (s *session) noteSkew(sk time.Duration) {
	d := sk - s.skewEst
	switch {
	case s.skewN == 0, sk > -clockMin && sk < clockMin, d >= clockJump || d <= -clockJump:
		s.skewEst = sk
	default:
		s.skewEst += d / clockAlpha
	}
	if s.skewN < 1<<20 {
		s.skewN++
	}
}

// fix is how far this session's record times are to be moved: minus the
// offset, in whole seconds, or zero.
func (s *session) fix() time.Duration {
	e := s.skewEst
	if s.skewN == 0 || e > -clockMin && e < clockMin || e > clockMax || e < -clockMax {
		return 0
	}
	return -e.Round(time.Second)
}

// Correction is the shift to add to the record times of the device at
// addr (zero: leave them). A device exporting under several observation
// domains has one clock, so the most recently heard session decides.
func (d *Decoder) Correction(addr netip.Addr) time.Duration {
	d.mu.Lock()
	defer d.mu.Unlock()
	var best time.Time
	var fix time.Duration
	for k, s := range d.sessions {
		if k.addr == addr && s.stats.LastSeen.After(best) {
			best, fix = s.stats.LastSeen, s.fix()
		}
	}
	return fix
}

// SetUnsampled replaces the list of exporters known to export every packet.
func (d *Decoder) SetUnsampled(m map[netip.Addr]bool) {
	d.mu.Lock()
	d.Unsampled = m
	d.mu.Unlock()
}
