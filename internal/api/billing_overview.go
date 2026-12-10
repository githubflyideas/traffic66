package api

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/githubflyideas/traffic66/internal/store"
)

// The billing overview: every billing object of one kind side by side
// over one window — the operator's bill run, grouped the way cost
// pages group (by product line, by VIP, by subnet, or every object),
// with the period before it for comparison. The counting is the same
// store.Billing behind the single-object page, run per object, so a
// row here and the object's own page always agree, and the summary is
// the rows added up.
//
// A read-only account gets the same answer narrowed to its bound
// object by the server, whatever grouping it asks for: the scope is
// settled here, never by hiding rows in the page.

const (
	// overviewMaxSpan is the widest window the overview covers: a year
	// of monthly columns and a month over for the viewer's zone.
	overviewMaxSpan = 400 * 24 * time.Hour
	// overviewMaxObjects bounds one overview answer. Past it the answer
	// says so (truncated) instead of quietly leaving objects out.
	overviewMaxObjects = 500
)

type billingPeriod struct {
	Period   string `json:"period"` // YYYY-MM-DD or YYYY-MM, in the viewer's zone
	InBytes  uint64 `json:"in_bytes"`
	OutBytes uint64 `json:"out_bytes"`
	Bytes    uint64 `json:"bytes"`
}

type billingRow struct {
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Label     string   `json:"label,omitempty"`
	InBytes   uint64   `json:"in_bytes"`
	OutBytes  uint64   `json:"out_bytes"`
	Inside    uint64   `json:"inside_bytes"`
	Bytes     uint64   `json:"bytes"`
	Share     float64  `json:"share"` // of the summary total, 0..1
	PrevBytes uint64   `json:"prev_bytes"`
	DeltaPct  *float64 `json:"delta_pct,omitempty"` // against the period before; absent when that was zero
	AvgBps    float64  `json:"avg_bps"`
	P95Bps    float64  `json:"p95_bps"`
	P95Step   int64    `json:"p95_step,omitempty"`
	PeakBps   float64  `json:"peak_bps"`
	Members   int      `json:"members"`
	// pricing: the row's own charge when it is a priced entity;
	// Pool when it is billed through a pool (no amount of its own,
	// or the bill would count twice); Method/Dir the pricing it
	// stands under; Belongs the product line a single IP is in
	Charge    *chargeOut      `json:"charge,omitempty"`
	Pool      string          `json:"pool,omitempty"`
	Method    string          `json:"method,omitempty"`
	Dir       string          `json:"dir,omitempty"`
	Belongs   string          `json:"belongs,omitempty"`
	Complete  bool            `json:"complete"`
	DataFrom  int64           `json:"data_from,omitempty"`
	SettledTo int64           `json:"settled_to,omitempty"`
	Series    []billingPeriod `json:"series"`
}

type billingSummary struct {
	InBytes   uint64   `json:"in_bytes"`
	OutBytes  uint64   `json:"out_bytes"`
	Inside    uint64   `json:"inside_bytes"`
	Bytes     uint64   `json:"bytes"`
	Objects   int      `json:"objects"`
	PrevBytes uint64   `json:"prev_bytes"`
	DeltaPct  *float64 `json:"delta_pct,omitempty"`
	// the AWS-style headline: accrued amount, the window before it,
	// and the forecast to the window's end; absent when nothing in
	// scope is priced
	Amount   *float64 `json:"amount,omitempty"`
	PrevAmt  *float64 `json:"prev_amount,omitempty"`
	Forecast *float64 `json:"forecast_amount,omitempty"`
	Complete bool     `json:"complete"`
}

type billingOverview struct {
	From        int64           `json:"from"`
	To          int64           `json:"to"`
	PrevFrom    int64           `json:"prev_from"`
	PrevTo      int64           `json:"prev_to"`
	GroupBy     string          `json:"group_by"`
	Granularity string          `json:"granularity"`
	Summary     billingSummary  `json:"summary"`
	Rows        []billingRow    `json:"rows"`
	Trend       []billingPeriod `json:"trend"`
	Truncated   bool            `json:"truncated,omitempty"`
	TotalRows   int             `json:"total_rows"` // rows in scope, before the page is cut
	Limit       int             `json:"limit,omitempty"`
	Offset      int             `json:"offset,omitempty"`
	Registered  bool            `json:"registered"`
	Currency    string          `json:"currency"`
	Decimals    int             `json:"currency_decimals"`
	Notice      string          `json:"notice,omitempty"`
}

// overviewObjects lists the objects one grouping covers, in inventory
// order: product lines, IP groups (the named networks), single IPs
// (every VIP and named host, one row each), subnets (the /24, IPv6
// /64, each named address stands in), or every object (product lines
// plus named hosts that belong to no line).
func (s *Server) overviewObjects(groupBy string) []billingObject {
	prods := s.Inv.Products()
	var out []billingObject
	seen := map[string]bool{}
	add := func(o billingObject) {
		k := o.Kind + "\x00" + o.Name
		if !seen[k] {
			seen[k] = true
			out = append(out, o)
		}
	}
	switch groupBy {
	case "pool":
		for _, p := range s.Inv.Pools() {
			add(billingObject{Kind: "pool", Name: p.Name, Addrs: p.Addrs})
		}
	case "product":
		for _, p := range prods {
			add(billingObject{Kind: "product", Name: p.Name, Addrs: p.VIPs})
		}
	case "group":
		for _, n := range s.Inv.Networks() {
			add(billingObject{Kind: "group", Name: n.Name, Prefix: n.Prefix})
		}
	case "ip":
		for _, p := range prods {
			for _, a := range p.VIPs {
				add(billingObject{Kind: "vip", Name: a.String(), Addrs: []netip.Addr{a}})
			}
		}
		for _, a := range s.sortedHosts() {
			add(billingObject{Kind: "vip", Name: a.String(), Addrs: []netip.Addr{a}})
		}
	case "subnet":
		var addrs []netip.Addr
		for _, p := range prods {
			addrs = append(addrs, p.VIPs...)
		}
		addrs = append(addrs, s.sortedHosts()...)
		for _, a := range addrs {
			bits := 24
			if a.Is6() {
				bits = 64
			}
			p := netip.PrefixFrom(a, bits).Masked()
			add(billingObject{Kind: "subnet", Name: p.String(), Prefix: p})
		}
	case "object":
		inLine := map[netip.Addr]bool{}
		for _, p := range s.Inv.Pools() {
			add(billingObject{Kind: "pool", Name: p.Name, Addrs: p.Addrs})
			for _, a := range p.Addrs {
				inLine[a] = true
			}
		}
		for _, p := range prods {
			if _, inPool := s.Inv.PoolOfProduct(p.Name); !inPool {
				add(billingObject{Kind: "product", Name: p.Name, Addrs: p.VIPs})
			}
			for _, a := range p.VIPs {
				inLine[a] = true
			}
		}
		for _, a := range s.sortedHosts() {
			if !inLine[a] {
				add(billingObject{Kind: "vip", Name: a.String(), Addrs: []netip.Addr{a}})
			}
		}
	}
	return out
}

func (s *Server) sortedHosts() []netip.Addr {
	var out []netip.Addr
	for text := range s.Inv.Hosts() {
		if a, err := netip.ParseAddr(text); err == nil {
			out = append(out, a.Unmap())
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Compare(out[j]) < 0 })
	return out
}

// objectLabel is the human name beside an object: the host name of a
// VIP, or the product line it belongs to.
func (s *Server) objectLabel(o billingObject) string {
	if o.Kind == "group" {
		return o.Prefix.String()
	}
	if o.Kind != "vip" || len(o.Addrs) != 1 {
		return ""
	}
	if h := s.Inv.Host(o.Addrs[0]); h != "" {
		return h
	}
	if p, ok := s.Inv.ProductOf(o.Addrs[0]); ok {
		return p.Name
	}
	return ""
}

// overviewRange reads the window: a calendar month (month=, or this
// month) or an explicit from/to of at most overviewMaxSpan.
func overviewRange(r *http.Request) (store.Query, error) {
	v := r.URL.Query()
	if v.Get("from") == "" && v.Get("to") == "" {
		return billingRange(r)
	}
	fm, err1 := strconv.ParseInt(v.Get("from"), 10, 64)
	tm, err2 := strconv.ParseInt(v.Get("to"), 10, 64)
	if d := tm - fm; err1 != nil || err2 != nil || d <= 0 || d > overviewMaxSpan.Milliseconds() {
		return store.Query{}, errBadRange
	}
	return store.Query{From: time.UnixMilli(fm).UTC(), To: time.UnixMilli(tm).UTC(),
		ZoneOffset: zoneOffset(v.Get("tz"))}, nil
}

// overviewParams is the settled ask of an overview or grouped export:
// the grouping, the window, and the caller's scope applied. It writes
// the refusal itself and reports false.
type overviewParams struct {
	groupBy, granularity, search, sortBy, order string
	limit, offset                               int // row page; 0 limit is every row (the export)
	q                                           store.Query
	ro                                          *roAccount
}

func (s *Server) overviewRequest(w http.ResponseWriter, r *http.Request) (overviewParams, bool) {
	var p overviewParams
	if !s.registeredOnly(w, "billing") {
		return p, false
	}
	v := r.URL.Query()
	p.groupBy = v.Get("group_by")
	if p.groupBy == "" {
		p.groupBy = "product"
	}
	if p.groupBy == "vip" {
		p.groupBy = "ip" // the older spelling of the single-IP grouping
	}
	switch p.groupBy {
	case "product", "pool", "group", "ip", "subnet", "object":
	default:
		writeErr(w, http.StatusBadRequest, "bad_group_by", map[string]any{"suggestion": "product"})
		return p, false
	}
	p.granularity = v.Get("granularity")
	if p.granularity == "" {
		p.granularity = "day"
	}
	if p.granularity != "day" && p.granularity != "month" {
		writeErr(w, http.StatusBadRequest, "bad_granularity", map[string]any{"suggestion": "day"})
		return p, false
	}
	p.sortBy = v.Get("sort")
	if p.sortBy == "" {
		p.sortBy = "bytes"
	}
	switch p.sortBy {
	case "bytes", "in_bytes", "out_bytes", "name", "share", "delta_pct", "amount":
	default:
		writeErr(w, http.StatusBadRequest, "bad_sort", map[string]any{"suggestion": "bytes"})
		return p, false
	}
	p.order = v.Get("order")
	if p.order == "" {
		p.order = "desc"
		if p.sortBy == "name" {
			p.order = "asc"
		}
	}
	if p.order != "asc" && p.order != "desc" {
		writeErr(w, http.StatusBadRequest, "bad_sort", map[string]any{"suggestion": "desc"})
		return p, false
	}
	p.search = strings.TrimSpace(v.Get("search"))
	if lv := v.Get("limit"); lv != "" {
		n, err := strconv.Atoi(lv)
		if err != nil || n < 1 || n > overviewMaxObjects {
			writeErr(w, http.StatusBadRequest, "bad_limit", map[string]any{"suggestion": "100"})
			return p, false
		}
		p.limit = n
	}
	if ov := v.Get("offset"); ov != "" {
		n, err := strconv.Atoi(ov)
		if err != nil || n < 0 {
			writeErr(w, http.StatusBadRequest, "bad_limit", map[string]any{"suggestion": "0"})
			return p, false
		}
		p.offset = n
	}
	q, err := overviewRange(r)
	if err != nil {
		failInput(w, err)
		return p, false
	}
	p.q = q
	if ro, isRO := s.roRole(userOf(r)); isRO {
		p.ro = &ro
		if q.To.Sub(q.From) > roMaxSpan {
			writeErr(w, http.StatusBadRequest, "bad_range", nil)
			return p, false
		}
		if ok, retry := s.roRL.allow(ro.User, s.clientIP(r), time.Now()); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeErr(w, http.StatusTooManyRequests, "rate_limited", nil)
			return p, false
		}
		s.audit("billing overview user=%s from=%s for %s %s", ro.User, s.clientIP(r), ro.Kind, ro.Object)
	}
	return p, true
}

// buildOverview runs the aggregation for every object in scope, the
// window and the equal window before it.
func (s *Server) buildOverview(p overviewParams) (*billingOverview, error) {
	var objs []billingObject
	if p.ro != nil {
		bound, err := s.resolveKindObject(p.ro.Kind, p.ro.Object)
		if err != nil {
			return nil, err
		}
		objs = []billingObject{bound}
	} else {
		objs = s.overviewObjects(p.groupBy)
	}
	cur := s.Inv.Currency()
	ov := &billingOverview{
		From: p.q.From.UnixMilli(), To: p.q.To.UnixMilli(),
		GroupBy: p.groupBy, Granularity: p.granularity,
		Registered: s.pagesOpen(), Notice: s.notice(),
		Currency: cur.Symbol, Decimals: cur.Decimals,
		Rows: []billingRow{}, Trend: []billingPeriod{},
	}
	span := p.q.To.Sub(p.q.From)
	prev := store.Query{From: p.q.From.Add(-span), To: p.q.From, ZoneOffset: p.q.ZoneOffset}
	ov.PrevFrom, ov.PrevTo = prev.From.UnixMilli(), prev.To.UnixMilli()
	if len(objs) > overviewMaxObjects {
		objs = objs[:overviewMaxObjects]
		ov.Truncated = true
	}
	ov.Summary.Complete = true
	trend := map[string]*billingPeriod{}
	var trendOrder []string
	for _, o := range objs {
		out, err := s.billingFor(o, p.q)
		if err != nil {
			return nil, err
		}
		pout, err := s.billingFor(o, prev)
		if err != nil {
			return nil, err
		}
		row := billingRow{
			Kind: o.Kind, Name: o.Name, Label: s.objectLabel(o),
			InBytes: out.InBytes, OutBytes: out.OutBytes, Bytes: out.Bytes,
			PrevBytes: pout.Bytes, AvgBps: out.AvgBps, P95Bps: out.P95Bps,
			P95Step: out.P95Step, PeakBps: out.PeakBps,
			DataFrom: out.DataFrom, SettledTo: out.SettledTo,
			Series: []billingPeriod{},
		}
		if out.InBytes+out.OutBytes >= out.Bytes {
			row.Inside = out.InBytes + out.OutBytes - out.Bytes
		}
		if o.Kind == "subnet" || o.Kind == "group" {
			row.Members = out.VIPsTotal
		} else {
			row.Members = len(o.Addrs)
		}
		row.Complete = out.DataFrom == 0 || out.DataFrom <= p.q.From.UnixMilli()+int64(time.Hour/time.Millisecond)
		if pout.Bytes > 0 {
			d := (float64(out.Bytes) - float64(pout.Bytes)) / float64(pout.Bytes) * 100
			row.DeltaPct = &d
		}
		for _, d := range out.Days {
			key := d.Day
			if p.granularity == "month" && len(key) >= 7 {
				key = key[:7]
			}
			addPeriod(&row.Series, key, d)
			tp, ok := trend[key]
			if !ok {
				tp = &billingPeriod{Period: key}
				trend[key] = tp
				trendOrder = append(trendOrder, key)
			}
			tp.InBytes += d.InBytes
			tp.OutBytes += d.OutBytes
			tp.Bytes += d.Bytes
		}
		ov.Rows = append(ov.Rows, row)
		ov.Summary.InBytes += row.InBytes
		ov.Summary.OutBytes += row.OutBytes
		ov.Summary.Inside += row.Inside
		ov.Summary.Bytes += row.Bytes
		ov.Summary.PrevBytes += row.PrevBytes
		if !row.Complete {
			ov.Summary.Complete = false
		}
	}
	sa, err := s.summaryAmounts(p, prev)
	if err != nil {
		return nil, err
	}
	ov.Summary.Amount, ov.Summary.PrevAmt, ov.Summary.Forecast = sa.Amount, sa.Prev, sa.Forecast
	for i := range ov.Rows {
		s.rowCharge(&ov.Rows[i], sa)
	}
	sort.Strings(trendOrder)
	for _, k := range trendOrder {
		ov.Trend = append(ov.Trend, *trend[k])
	}
	if ov.Summary.PrevBytes > 0 {
		d := (float64(ov.Summary.Bytes) - float64(ov.Summary.PrevBytes)) / float64(ov.Summary.PrevBytes) * 100
		ov.Summary.DeltaPct = &d
	}
	for i := range ov.Rows {
		if ov.Summary.Bytes > 0 {
			ov.Rows[i].Share = float64(ov.Rows[i].Bytes) / float64(ov.Summary.Bytes)
		}
	}
	ov.Summary.Objects = len(ov.Rows)
	// search narrows what is shown; the summary stays the whole scope's,
	// the way a cost page's total does not move when a filter is typed
	if p.search != "" {
		needle := strings.ToLower(p.search)
		kept := ov.Rows[:0]
		for _, row := range ov.Rows {
			if strings.Contains(strings.ToLower(row.Name), needle) ||
				strings.Contains(strings.ToLower(row.Label), needle) {
				kept = append(kept, row)
			}
		}
		ov.Rows = kept
	}
	sortRows(ov.Rows, p.sortBy, p.order)
	ov.TotalRows = len(ov.Rows)
	if p.limit > 0 {
		ov.Limit, ov.Offset = p.limit, p.offset
		if p.offset >= len(ov.Rows) {
			ov.Rows = []billingRow{}
		} else {
			end := p.offset + p.limit
			if end > len(ov.Rows) {
				end = len(ov.Rows)
			}
			ov.Rows = ov.Rows[p.offset:end]
		}
	}
	return ov, nil
}

func addPeriod(series *[]billingPeriod, key string, d store.BillingDay) {
	s := *series
	if n := len(s); n > 0 && s[n-1].Period == key {
		s[n-1].InBytes += d.InBytes
		s[n-1].OutBytes += d.OutBytes
		s[n-1].Bytes += d.Bytes
		return
	}
	*series = append(s, billingPeriod{Period: key, InBytes: d.InBytes, OutBytes: d.OutBytes, Bytes: d.Bytes})
}

func sortRows(rows []billingRow, by, order string) {
	less := func(i, j int) bool {
		a, b := rows[i], rows[j]
		switch by {
		case "name":
			if a.Name != b.Name {
				return a.Name < b.Name
			}
		case "in_bytes":
			if a.InBytes != b.InBytes {
				return a.InBytes < b.InBytes
			}
		case "out_bytes":
			if a.OutBytes != b.OutBytes {
				return a.OutBytes < b.OutBytes
			}
		case "share":
			if a.Share != b.Share {
				return a.Share < b.Share
			}
		case "amount":
			av, bv := -1.0, -1.0
			if a.Charge != nil {
				av = a.Charge.Amount
			}
			if b.Charge != nil {
				bv = b.Charge.Amount
			}
			if av != bv {
				return av < bv
			}
		case "delta_pct":
			av, bv := math.Inf(-1), math.Inf(-1)
			if a.DeltaPct != nil {
				av = *a.DeltaPct
			}
			if b.DeltaPct != nil {
				bv = *b.DeltaPct
			}
			if av != bv {
				return av < bv
			}
		default:
			if a.Bytes != b.Bytes {
				return a.Bytes < b.Bytes
			}
		}
		return a.Name < b.Name
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if order == "asc" {
			return less(i, j)
		}
		return less(j, i)
	})
}

// billingOverviewPage answers GET /api/billing/overview.
func (s *Server) billingOverviewPage(w http.ResponseWriter, r *http.Request) {
	p, ok := s.overviewRequest(w, r)
	if !ok {
		return
	}
	ov, err := s.buildOverview(p)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

// ---- export file names ----

// exportName settles the download's file name from the caller's
// template. Placeholders: {object} {group} {month} {date} {from} {to}.
// A template that cannot be a file name — a path, a control character,
// an unknown placeholder, the wrong extension — is refused with the
// nearest name that can (the suggestion), never silently rewritten:
// the caller typed a name and is owed the name they get.
func exportName(template, defBase, object, group string, from, to time.Time, zone *time.Location, ext string) (string, string, bool) {
	def := defBase + "-" + from.In(zone).Format("20060102") + "_" + to.In(zone).Format("20060102") + ext
	t := strings.TrimSpace(template)
	if t == "" {
		return def, "", true
	}
	vals := map[string]string{
		"object": object, "group": group,
		"month": from.In(zone).Format("2006-01"),
		"date":  time.Now().In(zone).Format("20060102"),
		"from":  from.In(zone).Format("20060102"),
		"to":    to.In(zone).Format("20060102"),
	}
	name := t
	bad := false
	for {
		i := strings.Index(name, "{")
		if i < 0 {
			break
		}
		j := strings.Index(name[i:], "}")
		if j < 0 {
			bad = true
			name = name[:i] + name[i+1:]
			continue
		}
		key := name[i+1 : i+j]
		if val, ok := vals[key]; ok {
			name = name[:i] + val + name[i+j+1:]
		} else {
			bad = true
			name = name[:i] + name[i+j+1:]
		}
	}
	if strings.Contains(name, "}") {
		bad = true
		name = strings.ReplaceAll(name, "}", "")
	}
	clean := cleanFileName(name)
	if clean != name {
		bad = true
		name = clean
	}
	// the extension: the format decides it. Missing is fine (added);
	// a different one is a name for another file than the one sent.
	if dot := strings.LastIndex(name, "."); dot > 0 {
		if strings.EqualFold(name[dot:], ext) {
			name = name[:dot] + ext
		} else {
			bad = true
			name = name[:dot] + ext
		}
	} else {
		name += ext
	}
	if len([]rune(name)) > 120 {
		bad = true
		r := []rune(strings.TrimSuffix(name, ext))
		name = string(r[:120-len([]rune(ext))]) + ext
	}
	if strings.TrimSuffix(name, ext) == "" {
		return "", def, false
	}
	if bad {
		return "", name, false
	}
	return name, "", true
}

// cleanFileName makes a name safe to hand a browser: path separators,
// the characters Windows refuses and control characters become dashes,
// runs collapse, and leading or trailing dots and spaces go.
func cleanFileName(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r < 0x20 || r == 0x7f || strings.ContainsRune(`/\:*?"<>|`, r):
			if b.Len() > 0 && !strings.HasSuffix(b.String(), "-") {
				b.WriteByte('-')
			}
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(b.String(), " .-")
	for strings.Contains(out, "--") {
		out = strings.ReplaceAll(out, "--", "-")
	}
	return out
}

// fileNamePart is an object or group name as a file-name part.
func fileNamePart(s string) string {
	out := cleanFileName(strings.ReplaceAll(s, " ", "-"))
	if out == "" {
		return "billing"
	}
	if r := []rune(out); len(r) > 60 {
		out = strings.TrimRight(string(r[:60]), "-")
	}
	return out
}

// setDownload names the attachment, in UTF-8 for names that need it
// and in plain ASCII for the fallback every browser reads.
func setDownload(w http.ResponseWriter, name string) {
	var ascii strings.Builder
	for _, r := range name {
		if r < 0x80 && r != '"' {
			ascii.WriteRune(r)
		} else if unicode.IsLetter(r) || unicode.IsDigit(r) {
			ascii.WriteByte('-')
		}
	}
	fb := strings.Trim(ascii.String(), "-")
	if fb == "" || strings.HasPrefix(fb, ".") {
		fb = "billing" + fb
	}
	w.Header().Set("Content-Disposition",
		`attachment; filename="`+fb+`"; filename*=UTF-8''`+url.PathEscape(name))
}

// exportMeta is the counting basis an export carries with it, so the
// file still says what its numbers mean after it leaves the page.
func exportMeta(p overviewParams, ov *billingOverview) map[string]any {
	return map[string]any{
		"basis":             "bytes = inbound + outbound, traffic inside the group counted once; inside_bytes = inbound + outbound - bytes",
		"units":             "bytes are decimal-counted wire bytes; GB = 1000000000 bytes",
		"sampled":           "figures come from sampled flow records and are estimates",
		"from":              ov.From,
		"to":                ov.To,
		"prev_from":         ov.PrevFrom,
		"prev_to":           ov.PrevTo,
		"group_by":          ov.GroupBy,
		"granularity":       ov.Granularity,
		"complete":          ov.Summary.Complete,
		"currency":          ov.Currency,
		"pricing":           "amounts follow each object's inventory pricing: billing=95 (5-minute samples, direction as written, commit floor) or billing=volume (included allowance, then per GB); tiers price the overage in bands; a pool member's amount is the pool's, counted once",
		"tz_offset_seconds": int(p.q.ZoneOffset.Seconds()),
		"generated_at":      time.Now().UnixMilli(),
	}
}

func writeMetaComments(cw *csv.Writer, meta map[string]any) {
	keys := []string{"basis", "units", "sampled", "pricing", "currency", "from", "to", "prev_from", "prev_to",
		"group_by", "granularity", "complete", "tz_offset_seconds", "generated_at"}
	for _, k := range keys {
		cw.Write([]string{"# " + k + ": " + fmt.Sprint(meta[k])})
	}
}

// billingGroupedExport answers GET /api/billing/export?group_by=…: the
// overview as a file. format=csv|json; split=group makes one file per
// group in a zip; filename= is the caller's name template.
func (s *Server) billingGroupedExport(w http.ResponseWriter, r *http.Request) {
	p, ok := s.overviewRequest(w, r)
	if !ok {
		return
	}
	v := r.URL.Query()
	format := v.Get("format")
	if format == "" {
		format = "csv"
	}
	if format != "csv" && format != "json" {
		writeErr(w, http.StatusBadRequest, "bad_format", map[string]any{"suggestion": "csv"})
		return
	}
	split := v.Get("split")
	if split != "" && split != "group" {
		writeErr(w, http.StatusBadRequest, "bad_split", map[string]any{"suggestion": "group"})
		return
	}
	ov, err := s.buildOverview(p)
	if err != nil {
		fail(w, err)
		return
	}
	zone := time.FixedZone("", int(p.q.ZoneOffset.Seconds()))
	meta := exportMeta(p, ov)
	ext := "." + format
	if split == "group" {
		name, suggestion, ok := exportName(v.Get("filename"),
			s.fileStem()+"-billing-by-"+p.groupBy, p.groupBy, p.groupBy, p.q.From, p.q.To, zone, ".zip")
		if !ok {
			writeErr(w, http.StatusBadRequest, "bad_filename", map[string]any{"suggestion": suggestion})
			return
		}
		var buf bytes.Buffer
		zw := zip.NewWriter(&buf)
		used := map[string]int{}
		for _, row := range ov.Rows {
			inner, _, _ := exportName(v.Get("filename"),
				s.fileStem()+"-billing-"+fileNamePart(row.Name), fileNamePart(row.Name), p.groupBy, p.q.From, p.q.To, zone, ext)
			// a template without {object} names every file alike; the
			// group name keeps them apart inside the zip
			if !strings.Contains(v.Get("filename"), "{object}") {
				inner = strings.TrimSuffix(inner, ext) + "-" + fileNamePart(row.Name) + ext
			}
			if n := used[inner]; n > 0 {
				inner = strings.TrimSuffix(inner, ext) + "-" + strconv.Itoa(n+1) + ext
			}
			used[inner]++
			fw, err := zw.Create(inner)
			if err != nil {
				fail(w, err)
				return
			}
			if format == "json" {
				body, _ := json.MarshalIndent(map[string]any{"meta": meta, "row": row}, "", " ")
				fw.Write(body)
			} else {
				fw.Write([]byte{0xEF, 0xBB, 0xBF})
				cw := csv.NewWriter(fw)
				writeMetaComments(cw, meta)
				writeRowCSV(cw, row)
				cw.Flush()
			}
		}
		if err := zw.Close(); err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		setDownload(w, name)
		w.Write(buf.Bytes())
		return
	}
	name, suggestion, ok := exportName(v.Get("filename"),
		s.fileStem()+"-billing-by-"+p.groupBy, p.groupBy, p.groupBy, p.q.From, p.q.To, zone, ext)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_filename", map[string]any{"suggestion": suggestion})
		return
	}
	setDownload(w, name)
	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		body, _ := json.MarshalIndent(map[string]any{
			"meta": meta, "summary": ov.Summary, "rows": ov.Rows, "trend": ov.Trend,
		}, "", " ")
		w.Write(body)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	writeMetaComments(cw, meta)
	cw.Write(rowCSVHeader)
	for _, row := range ov.Rows {
		writeRowCSVBody(cw, row)
	}
	cw.Write([]string{"summary", "", "total",
		strconv.FormatUint(ov.Summary.InBytes, 10), strconv.FormatUint(ov.Summary.OutBytes, 10),
		strconv.FormatUint(ov.Summary.Inside, 10), strconv.FormatUint(ov.Summary.Bytes, 10),
		"100", strconv.FormatUint(ov.Summary.PrevBytes, 10), pctText(ov.Summary.DeltaPct),
		"", "", "", "", "", "", "", amtText(ov.Summary.Amount)})
	cw.Flush()
}

func pctText(d *float64) string {
	if d == nil {
		return ""
	}
	return strconv.FormatFloat(*d, 'f', 2, 64)
}

// writeRowCSV is one group's file: the same columns as the grouped
// export, its periods and its total.
var rowCSVHeader = []string{"group_kind", "group_name", "period", "in_bytes", "out_bytes",
	"inside_bytes", "bytes", "share_pct", "prev_bytes", "delta_pct",
	"method", "dir", "pool", "rate95_bps", "commit_bps", "overage", "price", "amount"}

func amtText(a *float64) string {
	if a == nil {
		return ""
	}
	return strconv.FormatFloat(*a, 'f', -1, 64)
}

func writeRowCSV(cw *csv.Writer, row billingRow) {
	cw.Write(rowCSVHeader)
	writeRowCSVBody(cw, row)
}

func writeRowCSVBody(cw *csv.Writer, row billingRow) {
	for _, per := range row.Series {
		inside := uint64(0)
		if per.InBytes+per.OutBytes >= per.Bytes {
			inside = per.InBytes + per.OutBytes - per.Bytes
		}
		cw.Write([]string{row.Kind, csvCell(row.Name), per.Period,
			strconv.FormatUint(per.InBytes, 10), strconv.FormatUint(per.OutBytes, 10),
			strconv.FormatUint(inside, 10), strconv.FormatUint(per.Bytes, 10), "", "", "",
			"", "", "", "", "", "", "", ""})
	}
	method, dir, rate95, commit, overage, price, amount := row.Method, row.Dir, "", "", "", "", ""
	if row.Charge != nil {
		rate95 = strconv.FormatFloat(row.Charge.Rate95, 'f', 0, 64)
		commit = strconv.FormatFloat(row.Charge.Commit, 'f', 0, 64)
		overage = strconv.FormatFloat(row.Charge.Overage, 'f', -1, 64)
		price = row.Charge.PriceText
		amount = strconv.FormatFloat(row.Charge.Amount, 'f', -1, 64)
	}
	cw.Write([]string{row.Kind, csvCell(row.Name), "total",
		strconv.FormatUint(row.InBytes, 10), strconv.FormatUint(row.OutBytes, 10),
		strconv.FormatUint(row.Inside, 10), strconv.FormatUint(row.Bytes, 10),
		strconv.FormatFloat(row.Share*100, 'f', 2, 64),
		strconv.FormatUint(row.PrevBytes, 10), pctText(row.DeltaPct),
		method, dir, csvCell(row.Pool), rate95, commit, overage, price, amount})
}
