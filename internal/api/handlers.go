package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/netip"
	"os"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/githubflyideas/traffic66/internal/diskfree"
	"github.com/githubflyideas/traffic66/internal/snmp"

	"github.com/githubflyideas/traffic66/internal/collector"
	"github.com/githubflyideas/traffic66/internal/store"
)

var ranges = map[string]time.Duration{
	"5m": 5 * time.Minute, "15m": 15 * time.Minute, "30m": 30 * time.Minute, "1h": time.Hour, "6h": 6 * time.Hour,
	"12h": 12 * time.Hour, "24h": 24 * time.Hour,
	"7d": 7 * 24 * time.Hour, "30d": 30 * 24 * time.Hour,
}

// longRange is the span above which queries are answered from hourly
// summaries. Such ranges start on a whole hour, so that every number on a
// page (totals and charts per minute, Top-N and the other summaries per hour)
// counts exactly the same window; "24 hours" then covers the last 24 whole
// hours plus the current one.
const longRange = 6 * time.Hour

// errBadRange is a range parameter that names no range there is. An
// absent range still means the default day; a wrong one is the caller's
// mistake, and silently showing a different window than was asked for
// is how a report ends up about the wrong hours.
var errBadRange = errors.New("bad_range")

// maxSpan is the widest window one query may cover: thirty days. The
// summaries are kept for 180, but no page or report reads more than a
// month at a time; past that the answer is a bad_range, not a slower
// query. The span asked for is what counts — a long range's edges are
// then rounded out to the hour, as they always have been.
const maxSpan = 30 * 24 * time.Hour

func parseQuery(r *http.Request) (store.Query, error) {
	return parseQuerySpan(r, maxSpan)
}

// parseQuerySpan is parseQuery with a span limit of max, or none when
// max is not positive. The hourly-counter download parses with none:
// it reads counters, not flows, and reaching back over their whole
// keeping is what it is for.
func parseQuerySpan(r *http.Request, max time.Duration) (store.Query, error) {
	v := r.URL.Query()
	now := time.Now().UTC()
	q := store.Query{To: now}
	if f, t := v.Get("from"), v.Get("to"); f != "" && t != "" {
		fm, err1 := strconv.ParseInt(f, 10, 64)
		tm, err2 := strconv.ParseInt(t, 10, 64)
		if err1 != nil || err2 != nil || tm <= fm {
			return q, errors.New("bad from/to")
		}
		// The span is compared in milliseconds, as it was given: turned
		// into a Duration first, a span of a few centuries overflowed
		// into a negative number and slipped past the limit. A span
		// that overflows even as milliseconds comes out negative here.
		if d := tm - fm; d <= 0 || (max > 0 && d > max.Milliseconds()) {
			return q, errBadRange
		}
		q.From, q.To = time.UnixMilli(fm).UTC(), time.UnixMilli(tm).UTC()
		if q.To.Sub(q.From) > longRange {
			q.From = q.From.Truncate(time.Hour)
			if t := q.To.Truncate(time.Hour); !t.Equal(q.To) {
				q.To = t.Add(time.Hour)
			}
		}
	} else {
		d, ok := ranges[v.Get("range")]
		if !ok {
			if v.Get("range") != "" {
				return q, errBadRange
			}
			d = 24 * time.Hour
		}
		if max > 0 && d > max {
			return q, errBadRange
		}
		q.From = now.Add(-d)
		if d > longRange {
			q.From = q.From.Truncate(time.Hour)
		}
	}
	if f := v.Get("f"); f != "" {
		if err := json.Unmarshal([]byte(f), &q.Filters); err != nil {
			return q, fmt.Errorf("bad filters: %w", err)
		}
		if len(q.Filters) > 20 {
			return q, errors.New("too many filters")
		}
	}
	q.IncludeDup = v.Get("dup") == "1"
	q.ZoneOffset = zoneOffset(v.Get("tz"))
	return q, nil
}

// zoneOffset reads the viewer's offset from UTC, in minutes ahead of it,
// as the browser reports it. Anything outside the range real zones occupy
// is ignored rather than refused: a wrong offset would only shift the
// columns, and no chart is worth failing a request over.
func zoneOffset(s string) time.Duration {
	m, err := strconv.Atoi(s)
	if err != nil || m < -14*60 || m > 14*60 {
		return 0
	}
	return time.Duration(m) * time.Minute
}

func shift(q store.Query, d time.Duration) store.Query {
	q.From, q.To = q.From.Add(d), q.To.Add(d)
	return q
}

func limitParam(r *http.Request, def int) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n <= 0 {
		return def
	}
	if n > 1000 {
		n = 1000
	}
	return n
}

// ---------------------------------------------------------------- overview

type slicePart struct {
	Key  string `json:"key"`
	Wire uint64 `json:"wire"`
}

// partialFrom adds partial_from (ms) to an answer that covers only
// the later part of the range asked for, because it was read from
// flow records that do not reach back that far.
func partialFrom(out map[string]any, st *store.Store, q store.Query) {
	if t := st.PartialFrom(q); !t.IsZero() {
		out["partial_from"] = t.UnixMilli()
	}
}

// overviewWidth is how many of the overview's queries run at once.
var overviewWidth = 4

// overview answers the first page. Its parts read the database
// independently of each other, so they run together, overviewWidth at
// a time: the page was the sum of a dozen queries one after the other,
// and is now about the slowest few of them. The admission gate counts
// pages, not queries, so the width is what keeps one page from taking
// the database's every thread.
func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r)
	if err != nil {
		failInput(w, err)
		return
	}
	span := q.To.Sub(q.From)
	out := map[string]any{"from": q.From.UnixMilli(), "to": q.To.UnixMilli()}

	// the comparison: see planBaseline. Without data then there is no
	// comparison (no fallback to something else).
	mode := r.URL.Query().Get("base")
	plan, err := planBaseline(mode, span)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_request", map[string]any{"message": err.Error()})
		return
	}
	if paidBase(mode) && !s.registeredOnly(w, "baseline") {
		return
	}
	if plan.basis == "prev" {
		out["base_days"] = plan.days
	}

	var wg sync.WaitGroup
	slot := make(chan struct{}, overviewWidth)
	// bounded runs one query in a free slot. spawn starts a part that
	// holds no slot itself (it starts queries of its own and waits for
	// them); run starts a part that is one query.
	bounded := func(f func()) {
		slot <- struct{}{}
		defer func() { <-slot }()
		f()
	}
	spawn := func(f func()) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			f()
		}()
	}
	run := func(f func()) { spawn(func() { bounded(f) }) }
	var mu sync.Mutex // out and the first error
	var firstErr error
	set := func(k string, v any) {
		mu.Lock()
		out[k] = v
		mu.Unlock()
	}
	failed := func(err error) {
		mu.Lock()
		if firstErr == nil {
			firstErr = err
		}
		mu.Unlock()
	}

	var tot store.Totals
	var se *store.Series
	var qbs []store.Query // the compared periods that have data
	var btots []store.Totals
	run(func() {
		t, err := s.Store.Totals(q)
		if err != nil {
			failed(err)
			return
		}
		tot = t
	})
	spawn(func() {
		// each period is asked for on its own, and kept in order
		type res struct {
			qb store.Query
			bt store.Totals
			ok bool
		}
		rs := make([]res, len(plan.shifts))
		var bw sync.WaitGroup
		for i, back := range plan.shifts {
			bw.Add(1)
			go func() {
				defer bw.Done()
				bounded(func() {
					qb := shift(q, -back)
					if bt, _ := s.Store.Totals(qb); bt.Wire > 0 {
						rs[i] = res{qb, bt, true}
					}
				})
			}()
		}
		bw.Wait()
		for _, x := range rs {
			if x.ok {
				qbs, btots = append(qbs, x.qb), append(btots, x.bt)
			}
		}
	})
	run(func() {
		// the last five minutes whose data has arrived: flow records come
		// in up to the settling delay late, and minutes still filling
		// would make the rate read low
		nowQ := q
		nowQ.To = time.Now().UTC().Add(-store.Settle()).Truncate(time.Minute)
		nowQ.From = nowQ.To.Add(-5 * time.Minute)
		if nt, err := s.Store.Totals(nowQ); err == nil {
			set("now_bps", float64(nt.Wire)*8/300)
		}
	})
	run(func() {
		x, err := s.Store.SeriesByApp(q, 8)
		if err != nil {
			failed(err)
			return
		}
		se = x
	})
	donut := func(key, dim string, keep int) {
		run(func() {
			rows, err := s.Store.TopN(q, dim, 20)
			if err != nil {
				set(key, []slicePart(nil))
				return
			}
			var parts []slicePart
			var other uint64
			for i, t := range rows {
				if i < keep && t.Key != "" {
					parts = append(parts, slicePart{t.Key, t.Wire})
				} else {
					other += t.Wire
				}
			}
			if other > 0 {
				parts = append(parts, slicePart{"__other__", other})
			}
			set(key, parts)
		})
	}
	donut("dir", "dir", 4)
	donut("proto", "proto", 2)
	donut("country", "country", 3)
	var clients []store.TopRow
	var haveClients bool
	run(func() {
		if cl, err := s.Store.TopN(q, "client", 10); err == nil {
			clients, haveClients = cl, true
		}
	})
	run(func() {
		if sv, err := s.Store.TopN(q, "service", 10); err == nil {
			set("top_services", sv)
		}
	})
	wg.Wait()
	if firstErr != nil {
		fail(w, firstErr)
		return
	}
	out["totals"] = tot
	basis, btot := plan.basis, meanTotals(btots)
	if len(qbs) == 0 {
		basis = ""
	}
	out["basis"] = basis
	out["base_totals"] = btot
	if plan.basis == "avg4" {
		out["base_weeks"] = len(qbs)
	}
	out["series"] = se
	peak, peakAt := 0.0, int64(0)
	for i := range se.Times {
		sum := 0.0
		for _, v := range se.Values {
			sum += v[i]
		}
		if sum > peak {
			peak, peakAt = sum, se.Times[i]
		}
	}
	out["peak_bps"], out["peak_at"] = peak, peakAt

	// what the compared periods say needs their list, so it comes
	// after: the line of the periods, and what the top clients were then
	if len(qbs) > 0 {
		spawn(func() {
			all := make([][]float64, len(qbs))
			var bw sync.WaitGroup
			for i, qb := range qbs {
				bw.Add(1)
				go func() {
					defer bw.Done()
					bounded(func() {
						if bs, err := s.Store.TotalSeries(qb); err == nil && len(bs.Values) == 1 {
							all[i] = bs.Values[0]
						}
					})
				}()
			}
			bw.Wait()
			var some [][]float64
			for _, v := range all {
				if v != nil {
					some = append(some, v)
				}
			}
			if len(some) > 0 {
				// no traffic at all then means no data then (before the
				// installation, or a gap): leave the line out instead of
				// drawing zero
				set("baseline", meanSeries(some, len(se.Times)))
			}
		})
		if haveClients && basis != "" {
			bounded(func() { clients = s.withBase(clients, qbs, "client") })
		}
	}
	wg.Wait()
	if haveClients {
		out["top_clients"] = clients
	}
	partialFrom(out, s.Store, q)
	writeJSON(w, http.StatusOK, out)
}

// withBase adds the baseline wire bytes per key as the Extra field: the
// mean over the periods compared.
func (s *Server) withBase(rows []store.TopRow, qbs []store.Query, dim string) []store.TopRow {
	if len(rows) == 0 || len(qbs) == 0 {
		return rows
	}
	var ips []string
	for _, r := range rows {
		ips = append(ips, r.Key)
	}
	base := s.meanHostWire(qbs, ips)
	for i := range rows {
		rows[i].Extra = strconv.FormatUint(base[rows[i].Key], 10)
	}
	return rows
}

// hostWire is the wire bytes of each address over q, read in one pass
// (see store.HostWire). A failure leaves the comparison out.
func (s *Server) hostWire(q store.Query, ips []string) map[string]uint64 {
	out, err := s.Store.HostWire(q, ips)
	if err != nil {
		log.Printf("api: baseline by address: %v", err)
		return map[string]uint64{}
	}
	return out
}

// ---------------------------------------------------------------- lists

func (s *Server) topn(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r)
	if err != nil {
		failInput(w, err)
		return
	}
	dim, by := r.URL.Query().Get("dim"), r.URL.Query().Get("by")
	if by == "" {
		by = "wire"
	}
	rows, err := s.Store.TopNBy(q, dim, limitParam(r, 66), by, r.URL.Query().Get("asc") == "1")
	if err != nil {
		fail(w, err)
		return
	}
	// source says where the answer came from — the flow records, the
	// summaries, or the daily conversation summaries — and, when the
	// summaries' buckets cover more than was asked, the range they
	// actually cover. "rollup" is the same fact as a bool, as it was
	// sent before source existed.
	src, ef, et := s.Store.TopSource(q, dim)
	out := map[string]any{"dim": dim, "rows": rows, "rollup": src != "detail", "source": src}
	if src != "detail" && (!ef.Equal(q.From) || !et.Equal(q.To)) {
		out["rolled_from"], out["rolled_to"] = ef.UnixMilli(), et.UnixMilli()
	}
	if src == "detail" {
		partialFrom(out, s.Store, q)
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) sankey(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r)
	if err != nil {
		failInput(w, err)
		return
	}
	mode := r.URL.Query().Get("by")
	if mode == "" {
		mode = "host"
	}
	// 8 hosts, clients or servers (the colours there are); 6 applications,
	// services and countries
	n0, n2 := 8, 6
	if mode == "conv" {
		n2 = 8
	}
	links, err := s.Store.Sankey(q, mode, n0, n2)
	if err != nil {
		fail(w, err)
		return
	}
	// fold everything past the largest nodes of each column into "__other__"
	top := func(get func(store.SankeyLink) string, n ...int) map[string]bool {
		t := map[string]uint64{}
		for _, l := range links {
			t[get(l)] += l.Wire
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			keys = append(keys, k)
		}
		sort.Slice(keys, func(i, j int) bool { return t[keys[i]] > t[keys[j]] })
		m := map[string]bool{}
		limit := 6
		if len(n) > 0 {
			limit = n[0]
		}
		for i, k := range keys {
			if i < limit && k != "__other__" {
				m[k] = true
			}
		}
		return m
	}
	first := n0
	ks := top(func(l store.SankeyLink) string { return l.Seg }, first)
	ka := top(func(l store.SankeyLink) string { return l.App })
	kc := top(func(l store.SankeyLink) string { return l.CC }, n2)
	fold := func(m map[string]bool, k string) string {
		if m[k] {
			return k
		}
		return "__other__"
	}
	type link struct {
		Source string `json:"source"`
		Target string `json:"target"`
		Value  uint64 `json:"value"`
	}
	l1, l2 := map[[2]string]uint64{}, map[[2]string]uint64{}
	for _, l := range links {
		a, b, c := fold(ks, l.Seg), fold(ka, l.App), fold(kc, l.CC)
		l1[[2]string{a, b}] += l.Wire
		l2[[2]string{b, c}] += l.Wire
	}
	flat := func(m map[[2]string]uint64) []link {
		var out []link
		for k, v := range m {
			out = append(out, link{k[0], k[1], v})
		}
		sort.Slice(out, func(i, j int) bool { return out[i].Value > out[j].Value })
		return out
	}
	writeJSON(w, http.StatusOK, map[string]any{"by": mode, "seg_app": flat(l1), "app_cc": flat(l2)})
}

func (s *Server) records(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r)
	if err != nil {
		failInput(w, err)
		return
	}
	off, _ := strconv.Atoi(r.URL.Query().Get("offset"))
	rows, err := s.Store.Records(q, limitParam(r, 200), off)
	if err != nil {
		fail(w, err)
		return
	}
	out := map[string]any{"rows": rows}
	// Records exist only while the flow detail is kept. A range that
	// starts before it says so, rather than letting an empty page
	// look like a quiet network: detail_from is where the records
	// begin, and a range that ends before it is rollup_only — the
	// summaries answer for it, the records cannot.
	if ds := s.Store.DetailStart(); !ds.IsZero() && q.From.Before(ds) {
		out["detail_from"] = ds.UnixMilli()
		if !q.To.After(ds) {
			out["source"] = "rollup_only"
			out["rows"] = []store.Record{}
		}
	}
	if r.URL.Query().Get("stats") == "1" {
		total, flows, hist, err := s.Store.RecordCounts(q)
		if err != nil {
			fail(w, err)
			return
		}
		out["total"], out["flows"], out["hist"] = total, flows, hist
	}
	writeJSON(w, http.StatusOK, out)
}

// guardState is what the disk guard reports; the zero value when there is none.
func (s *Server) guardState() store.GuardState {
	if s.Guard == nil {
		return store.GuardState{}
	}
	return s.Guard.State()
}

// clockSkewWarn is how far a device's clock may be off before the pages
// point it out.
const clockSkewWarn = 2 * time.Minute

func (s *Server) threats(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r)
	if err != nil {
		failInput(w, err)
		return
	}
	rows, err := s.Store.TopN(q, "threat", limitParam(r, 66))
	if err != nil {
		fail(w, err)
		return
	}
	// each hit with the remote side's network, from the geo database
	type hit struct {
		store.TopRow
		ASN uint32 `json:"asn,omitempty"`
		Org string `json:"org,omitempty"`
	}
	hits := make([]hit, 0, len(rows))
	for _, row := range rows {
		h := hit{TopRow: row}
		remote := row.Key3
		if _, dir, _ := strings.Cut(row.Extra, "|"); dir == strconv.Itoa(store.DirInbound) {
			remote = row.Key2
		}
		if a, err := netip.ParseAddr(remote); err == nil && s.ASN != nil {
			h.ASN, _, h.Org = s.ASN.Lookup(a)
		}
		hits = append(hits, h)
	}
	out := map[string]any{"rows": hits, "lists": s.Thr.Lists(), "list_info": s.threatListInfo()}
	if s.Thr != nil {
		out["trusted_entries"] = s.Thr.TrustedLen()
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) ifaces(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r)
	if err != nil {
		failInput(w, err)
		return
	}
	list, err := s.Store.Interfaces(q)
	if err != nil {
		fail(w, err)
		return
	}
	type item struct {
		store.IfaceInfo
		Name    string  `json:"name"`
		Tag     string  `json:"tag,omitempty"`
		Default bool    `json:"default,omitempty"`
		Device  string  `json:"device"`
		InDev   float64 `json:"in_dev"`
		OutDev  float64 `json:"out_dev"`
		Err     float64 `json:"stat_err"`
		HasCtr  bool    `json:"has_counters"`
		InNoFl  bool    `json:"in_no_flow,omitempty"`
		OutNoFl bool    `json:"out_no_flow,omitempty"`
	}
	var out []item
	for i, f := range list {
		if i >= 50 {
			break
		}
		it := item{IfaceInfo: f}
		if a, err := netip.ParseAddr(f.Exporter); err == nil {
			it.Device = s.Inv.Device(a)
			ifc := s.Inv.Iface(a, f.IfIndex)
			it.Name, it.Tag, it.Default = ifc.Name, ifc.Tag, ifc.Default
			if it.Speed == 0 {
				it.Speed = ifc.Speed
			}
		}
		if f.Counters {
			if rc, err := s.Store.Recon(q, f.Exporter, f.IfIndex); err == nil && rc.HasCounters {
				it.InDev, it.OutDev, it.Err, it.HasCtr = rc.InDev, rc.OutDev, rc.InStatErr, true
				it.InNoFl, it.OutNoFl = rc.InNoFlow, rc.OutNoFlow
			}
		}
		out = append(out, it)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ifaces": out, "default": s.Inv.DefaultIface()})
}

func (s *Server) recon(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r)
	if err != nil {
		failInput(w, err)
		return
	}
	exp := r.URL.Query().Get("exporter")
	idx, err := strconv.ParseUint(r.URL.Query().Get("ifindex"), 10, 32)
	if err != nil || exp == "" {
		fail(w, bad("exporter and ifindex required"))
		return
	}
	rc, err := s.Store.Recon(q, exp, uint32(idx))
	if err != nil {
		fail(w, err)
		return
	}
	out := map[string]any{"recon": rc}
	if rc.InPkts > 0 && rc.HasCounters {
		out["gap_per_pkt"] = (float64(rc.InCtrBytes) - float64(rc.InFlowBytes)) / float64(rc.InPkts)
	}
	for _, src := range s.Col.Sources() {
		if src.Exporter == exp {
			out["source"] = src
			break
		}
	}
	if a, err := netip.ParseAddr(exp); err == nil {
		out["name"] = s.Inv.Iface(a, uint32(idx)).Name
		out["device"] = s.Inv.Device(a)
	}
	writeJSON(w, http.StatusOK, out)
}

// ---------------------------------------------------------------- sources

type sourceOut struct {
	collector.SourceInfo
	Name   string   `json:"name"`
	Status string   `json:"status"` // ok, warn, bad
	Issues []string `json:"issues"`
	RecPS  float64  `json:"rec_per_sec"`
	// Blocked rows are ones whose datagrams are being dropped. A source
	// blocked a while ago stops appearing here at all, because nothing it
	// sends is decoded any more, which is why the page is also given the
	// whole blocklist separately.
	Blocked bool `json:"blocked,omitempty"`
}

// srcRates is the per-exporter record-rate state between samples. It
// lives on the Server, guarded by the Server's mutex like the rest of
// its state: as a package variable it was written by the sampling
// goroutine of every Server in the process, each holding only its own
// Server's lock, so two Servers raced on it — and two collectors'
// exporters could collide in it.
type srcRates struct {
	last map[string]uint64
	at   time.Time
	ps   map[string]float64
}

func srcKey(si collector.SourceInfo) string {
	return si.Exporter + "|" + si.Proto + "|" + strconv.Itoa(int(si.Domain))
}

// sampleSources updates per-exporter record rates; called every few seconds.
func (s *Server) sampleSources(now time.Time) {
	if s.Col == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.src.last == nil {
		s.src.last = map[string]uint64{}
		s.src.ps = map[string]float64{}
	}
	dt := now.Sub(s.src.at).Seconds()
	for _, si := range s.Col.Sources() {
		k := srcKey(si)
		if last, ok := s.src.last[k]; ok && dt > 0.5 {
			r := float64(si.Records-last) / dt
			if old, ok := s.src.ps[k]; ok {
				r = old*0.6 + r*0.4
			}
			s.src.ps[k] = r
		}
		s.src.last[k] = si.Records
	}
	s.src.at = now
}

func (s *Server) sources(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	s.mu.Lock()
	var out []sourceOut
	var stale []map[string]any
	srcs := s.Col.Sources()
	active := map[string]bool{}
	for _, si := range srcs {
		if now.Sub(si.LastSeen) < 2*time.Minute {
			active[si.Exporter] = true
		}
	}
	// a device exporting under several observation domains (one per line
	// card) can have domains that never carry a flow record: their
	// sequence numbers then read as total loss. While another domain of
	// the device carries records, those rows say nothing true and are left
	// out — unless something is wrong with them: a domain whose data waits
	// for a template that never comes, or does not decode, loses all of it.
	carries := map[string]bool{}
	for _, si := range srcs {
		if si.Records > 0 {
			carries[si.Exporter+"|"+si.Proto] = true
		}
	}
	for _, si := range srcs {
		if si.Records == 0 && carries[si.Exporter+"|"+si.Proto] && si.NoTemplate == 0 && si.Pending == 0 && si.DecodeErrors == 0 {
			continue
		}
		o := sourceOut{SourceInfo: si, Status: "ok"}
		o.RecPS = s.src.ps[srcKey(si)]
		if a, err := netip.ParseAddr(si.Exporter); err == nil {
			o.Name = s.Inv.Device(a)
		}
		issue := func(level, code string) {
			o.Issues = append(o.Issues, code)
			if level == "bad" || o.Status == "ok" {
				o.Status = level
			}
		}
		if now.Sub(si.LastSeen) > 2*time.Minute {
			issue("bad", "silent")
		}
		switch si.SamplingState {
		case "waiting":
			issue("warn", "waiting_sampling")
		case "assumed1":
			issue("warn", "assumed_unsampled")
		}
		if si.TransitPct >= 1 {
			issue("warn", "loss")
		}
		if si.DropPct >= 1 {
			issue("warn", "agent_drops")
		}
		if si.NoTemplate > 0 && si.Templates == 0 {
			issue("warn", "no_template")
		}
		if si.ClockSkew > clockSkewWarn || si.ClockSkew < -clockSkewWarn {
			issue("warn", "clock_skew")
		}
		// records arrive but none can be counted: the templates carry no
		// IP addresses, or no data at all has followed them
		if si.NoAddress > 0 && si.NoAddress*10 > si.Records+si.NoAddress {
			issue("warn", "no_address")
		} else if si.Records == 0 && si.Templates > 0 && si.Packets > 20 && now.Sub(si.FirstSeen) > 10*time.Minute {
			issue("warn", "no_records")
		}
		if si.DecodeErrors > 0 && si.DecodeErrors*100 > si.Packets {
			issue("warn", "decode_errors")
		}
		// silent for an hour while the same device sends otherwise (a
		// changed export version or domain): listed apart, not as a fault
		if now.Sub(si.LastSeen) > time.Hour && active[si.Exporter] {
			stale = append(stale, map[string]any{"exporter": si.Exporter, "proto": si.Proto, "domain": si.Domain, "last_seen": si.LastSeen, "name": o.Name})
			continue
		}
		out = append(out, o)
	}
	s.mu.Unlock()
	var ls []map[string]any
	for _, l := range s.Col.Listeners {
		ls = append(ls, map[string]any{"addr": l.Addr, "proto": l.Proto, "packets": l.Packets.Load(),
			"undecoded": l.Undecoded.Load(), "dropped": l.Dropped.Load(), "panics": l.Panics.Load(), "rcvbuf": l.RcvBuf})
	}
	res := map[string]any{"sources": out, "listeners": ls, "stale": stale}
	if s.Col != nil && s.Col.Block != nil {
		bl := s.Col.Block.List()
		res["blocked"] = bl
		on := make(map[string]bool, len(bl))
		for _, b := range bl {
			on[b.Address] = true
		}
		for i := range out {
			out[i].Blocked = on[out[i].Exporter]
		}
		for _, st := range stale {
			if a, ok := st["exporter"].(string); ok && on[a] {
				st["blocked"] = true
			}
		}
	}
	if s.Capture != nil {
		res["captures"] = s.Capture()
	}
	if s.SNMP != nil {
		type snmpOut struct {
			snmp.Status
			Name string `json:"name,omitempty"`
		}
		var so []snmpOut
		for _, st := range s.SNMP() {
			o := snmpOut{Status: st}
			if a, err := netip.ParseAddr(st.Exporter); err == nil {
				o.Name = s.Inv.Device(a)
			}
			so = append(so, o)
		}
		res["snmp"] = so
	}
	writeJSON(w, http.StatusOK, res)
}

// ---------------------------------------------------------------- misc

func (s *Server) status(w http.ResponseWriter, r *http.Request) {
	u := s.Store.Usage()
	s.rates.mu.Lock()
	rec, rows := s.rates.recPerSec, s.rates.rowRate
	s.rates.mu.Unlock()
	// Disk: what is used and free, and, once there is a day of data, how much
	// the kept days of detail will need at the current rate. Retention
	// deletes older data, so the disk does not fill as long as that fits.
	free := diskfree.Free(s.DataDir)
	need := int64(-1)
	if !u.Oldest.IsZero() {
		age := time.Since(u.Oldest).Hours() / 24
		if age >= 1 && u.DiskBytes > 0 {
			need = int64(float64(u.DiskBytes) / age * float64(s.Store.RetentionDays()))
		}
	}
	warn := 0
	srcs := s.Col.Sources()
	// devices whose clock is off: the pages say so and lead to the sources
	type skewed struct {
		Exporter string        `json:"exporter"`
		Skew     time.Duration `json:"skew_ns"`
		Fix      time.Duration `json:"fix_ns,omitempty"`
	}
	clocks := []skewed{}
	for _, si := range srcs {
		off := si.ClockSkew > clockSkewWarn || si.ClockSkew < -clockSkewWarn
		if si.SamplingState == "waiting" || si.LostPct >= 1 || time.Since(si.LastSeen) > 2*time.Minute || off {
			warn++
		}
		if off && time.Since(si.LastSeen) < time.Hour {
			clocks = append(clocks, skewed{Exporter: si.Exporter, Skew: si.ClockSkew, Fix: si.ClockFix})
		}
	}
	if s.SNMP != nil {
		for _, st := range s.SNMP() {
			if !st.OK {
				warn++
			}
		}
	}
	names := map[string]string{}
	for ip, n := range s.Inv.Hosts() {
		names[ip] = n
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"version": s.Version, "build": s.BuildKind, "brand": s.brandJSON(), "tls": s.certInfo(), "now": time.Now().UnixMilli(), "license": s.licenseState(), "paid": s.pagesOpen(), "settle_s": store.Settle().Seconds(), "demo": s.Demo, "uptime": int64(time.Since(s.Started).Seconds()),
		"records_per_sec": rec, "rows_per_sec": rows, "dropped": s.Pipe.Dropped.Load(), "dropped_counters": s.Pipe.DroppedCounters.Load(), "dup_rows": s.Pipe.DupRows.Load(), "dedup_full": s.Pipe.DedupFull.Load(),
		"write_errors": s.Pipe.WriteErrs.Load(), "write_error_recent": s.Pipe.RecentWriteError(writeErrWindow), "implausible": s.Pipe.Implausible.Load(), "last_error": s.Pipe.LastError(),
		"disk_bytes": u.DiskBytes, "disk_free": free, "disk_guard": s.guardState(), "disk_need": need, "retention_days": s.Store.RetentionDays(), "oldest": u.Oldest.UnixMilli(),
		"hot_rows": u.HotRows, "segments": u.Segments, "segment_rows": u.SegmentRows,
		"dns_upstream": s.DNS.Upstream(), "dns_queries": s.DNS.Queries, "asn_ranges": s.ASN.Size(), "threat_lists": s.Thr.Lists(),
		"waiting": s.waitingOn(), "source_warnings": warn, "clock_skews": clocks, "offline": s.Offline, "findings_open": s.Store.OpenFindings(2, time.Now().Add(-24*time.Hour)), "hosts": names, "skewed": s.Col.Skewed.Load(), "go": runtime.Version(),
		"sources": len(srcs), "listen": s.Listen, "addrs": LocalIPs(),
	})
}

func (s *Server) resolve(w http.ResponseWriter, r *http.Request) {
	var in struct{ IPs []string }
	if err := decodeJSON(w, r, 64<<10, &in, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	if len(in.IPs) > 500 {
		in.IPs = in.IPs[:500]
	}
	out := map[string]string{}
	var ask []string
	for _, ip := range in.IPs {
		a, err := netip.ParseAddr(ip)
		if err != nil {
			continue
		}
		if n := s.Inv.Host(a); n != "" {
			out[ip] = n
			continue
		}
		ask = append(ask, ip)
	}
	for ip, n := range s.DNS.Lookup(ask, 800*time.Millisecond) {
		out[ip] = n
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) getInventory(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"text": s.Inv.Text()})
}

func (s *Server) putInventory(w http.ResponseWriter, r *http.Request) {
	var in struct{ Text string }
	if err := decodeJSON(w, r, 1<<20, &in, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	if err := s.Inv.Save(strings.ReplaceAll(in.Text, "\r\n", "\n")); err != nil {
		failInput(w, err)
		return
	}
	s.Col.SetSampling(s.Inv.Unsampled())
	s.SyncCustomerObjects()
	writeJSON(w, http.StatusOK, map[string]string{"ok": "saved"})
}

// series: a measure over time split by one dimension (top values and the
// rest), for the detail charts.
func (s *Server) series(w http.ResponseWriter, r *http.Request) {
	q, err := parseQuery(r)
	if err != nil {
		failInput(w, err)
		return
	}
	v := r.URL.Query()
	measure := v.Get("measure")
	if measure == "" {
		measure = "wire"
	}
	top, _ := strconv.Atoi(v.Get("top"))
	if v.Get("by") == "ifload" {
		se, err := s.Store.IfaceLoad(q)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, se)
		return
	}
	if v.Get("by") == "ifsplit" {
		se, err := s.Store.IfaceSplit(q, v.Get("dir"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, se)
		return
	}
	se, err := s.Store.SeriesBy(q, v.Get("by"), measure, top)
	if err != nil {
		fail(w, err)
		return
	}
	if t := s.Store.PartialFrom(q); !t.IsZero() {
		se.PartialFrom = t.UnixMilli()
	}
	writeJSON(w, http.StatusOK, se)
}

// certDownload serves the certificate the web UI is using, so it can be
// checked or added to a trust store. It needs no sign-in: the same bytes
// are handed to anyone who opens the page, and somebody who does not
// trust the certificate yet cannot sign in to fetch it.
func (s *Server) certDownload(w http.ResponseWriter, r *http.Request) {
	var b []byte
	if s.Cert != nil && s.Cert.SelfSigned && s.Cert.CertPath != "" {
		var err error
		b, err = os.ReadFile(s.Cert.CertPath)
		if err != nil {
			b = nil
		}
	} else if s.SSL != nil {
		st := s.SSL.Status()
		if st.SelfSigned {
			b, _ = s.SSL.CertPEM()
		}
	}
	if len(b) == 0 {
		utilHeaders(w)
		writeErr(w, http.StatusNotFound, "not_found", nil)
		return
	}
	w.Header().Set("Content-Type", "application/x-pem-file")
	w.Header().Set("Content-Disposition", `attachment; filename="traffic66.crt"`)
	w.Write(b)
}

// certInfo describes the certificate the web UI is served with, so the
// settings page can show the fingerprint a browser warned about. nil over
// plain HTTP.
func (s *Server) certInfo() any {
	if s.Cert != nil {
		return map[string]any{
			"self_signed": s.Cert.SelfSigned,
			"names":       s.Cert.Names,
			"fingerprint": s.Cert.Fingerprint,
			"expires":     s.Cert.NotAfter.UTC().Format("2006-01-02"),
		}
	}
	if s.SSL != nil {
		st := s.SSL.Status()
		if st.Active {
			out := map[string]any{
				"self_signed": st.SelfSigned,
				"names":       st.Names,
				"fingerprint": st.Fingerprint,
			}
			if !st.NotAfter.IsZero() {
				out["expires"] = st.NotAfter.UTC().Format("2006-01-02")
			}
			return out
		}
	}
	return nil
}

func (s *Server) licenseState() any {
	if s.License == nil {
		return nil
	}
	return s.License.State().Public()
}

// putIface names, tags or marks one interface as the default.
func (s *Server) putIface(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Exporter string `json:"exporter"`
		IfIndex  uint32 `json:"ifindex"`
		Name     string `json:"name"`
		Tag      string `json:"tag"`
		Default  bool   `json:"default"`
	}
	if err := decodeJSON(w, r, 1<<16, &in, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	a, err := netip.ParseAddr(in.Exporter)
	if err != nil || in.IfIndex == 0 {
		fail(w, bad("bad interface"))
		return
	}
	if err := s.Inv.SetIface(a, in.IfIndex, in.Name, in.Tag, in.Default); err != nil {
		failInput(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "saved"})
}
