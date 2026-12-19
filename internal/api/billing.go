package api

import (
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/license"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Traffic statistics: the traffic of one VIP, or of every VIP of one
// product line, with inbound and outbound added together — the figure a
// business is billed from. It is a registered feature as a whole: an
// unregistered installation is answered not_registered for every
// object, one VIP as much as a group or a subnet, before anything is
// resolved or counted.
//
// The gate is the registration state itself, not a licence feature name:
// the Features list in the licence package is signed as a whole and
// shared with the issuing repository, so a new name is not added for
// this. The aggregation is store.Billing — or store.BillingSubnet for
// a subnet — the one counting behind the statistics page, its CSV and
// the read-only accounts' page alike.
//
// A read-only account (readonly.go) sees this and nothing else, and
// only its own bound object, over a window of at most fourteen days,
// at most sixty queries a minute. There is no way to these figures
// without signing in: the platform links' key-in-the-URL mechanism is
// for embedding a chart in another platform, and it stays separate.

// roMaxSpan is the widest window a read-only account may be asked for.
// Checking a bill does not need the archive: fourteen days reaches back
// past any single invoice period a customer disputes, and a wider ask
// is refused as bad_range rather than quietly cut.
const roMaxSpan = 14 * 24 * time.Hour

// roPerMinute is the query limit of one read-only account, counted per
// account and per client address both.
const roPerMinute = 60

// pagesOpen reports whether the pages a registration alone does not open
// are open here: Findings, Traffic statistics, Interface check and
// Inventory, read-only accounts, embedded charts and a logo of one's
// own. They come with an Enterprise or MSP licence (license.FeatPages);
// a Standard licence takes the mark off but does not open them.
func (s *Server) pagesOpen() bool {
	// the demo shows every page; its data is simulated
	return s.Demo || (s.License != nil && s.License.State().Allowed(license.FeatPages))
}

// paidOnly wraps a route that belongs to the registered pages: traffic
// statistics, interface check, findings and the inventory. Unregistered
// it is answered not_registered with the feature's name, before the
// handler runs.
func (s *Server) paidOnly(feature string, h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.registeredOnly(w, feature) {
			h(w, r)
		}
	}
}

// registeredOnly answers whether these pages are open (pagesOpen), and
// writes the not_registered answer when they are not — the same answer
// allowed() writes for a feature-gated call. The code keeps its name:
// programs read it, and it has always meant "a licence would open this".
func (s *Server) registeredOnly(w http.ResponseWriter, feature string) bool {
	if s.pagesOpen() {
		return true
	}
	writeErr(w, http.StatusForbidden, "not_registered", map[string]any{"feature": feature})
	return false
}

// billingObject is the selection a billing query is about: one IP
// (kind "vip", the name the routes have always used), a list of IPs
// billed together, one product line with all of its VIPs, one named
// IP group (a "net" inventory line), or one subnet.
type billingObject struct {
	Kind   string // "vip", "product", "group" or "subnet"
	Name   string // the address, the product line's or group's name, or the subnet's masked CIDR
	Addrs  []netip.Addr
	Prefix netip.Prefix // the prefix, when Kind is "group" or "subnet"
}

// resolveBillingObject turns the subnet / product / vip parameters
// into the selection, reading the product lines from the inventory as
// it stands now — a line edited a minute ago bills by its new
// membership. A subnet is masked: 10.0.0.9/24 asks for 10.0.0.0/24,
// the range the address stands in.
func (s *Server) resolveBillingObject(v map[string]string) (billingObject, error) {
	if sn := v["subnet"]; sn != "" {
		p, err := netip.ParsePrefix(sn)
		if err != nil {
			return billingObject{}, errors.New("bad_subnet")
		}
		p = p.Masked()
		return billingObject{Kind: "subnet", Name: p.String(), Prefix: p}, nil
	}
	if p := v["pool"]; p != "" {
		pool, ok := s.Inv.Pool(p)
		if !ok {
			return billingObject{}, errors.New("pool_not_found")
		}
		return billingObject{Kind: "pool", Name: pool.Name, Addrs: pool.Addrs}, nil
	}
	if p := v["product"]; p != "" {
		prod, ok := s.Inv.Product(p)
		if !ok {
			return billingObject{}, errors.New("product_not_found")
		}
		return billingObject{Kind: "product", Name: prod.Name, Addrs: prod.VIPs}, nil
	}
	if g := v["group"]; g != "" {
		// an IP group is a named network: by its inventory name, or
		// by its prefix written out
		for _, n := range s.Inv.Networks() {
			if n.Name == g || n.Prefix.String() == g {
				return billingObject{Kind: "group", Name: n.Name, Prefix: n.Prefix}, nil
			}
		}
		if p, err := netip.ParsePrefix(g); err == nil {
			p = p.Masked()
			return billingObject{Kind: "group", Name: p.String(), Prefix: p}, nil
		}
		return billingObject{}, errors.New("group_not_found")
	}
	if a := v["vip"]; a != "" {
		addrs, err := parseVIPs(a)
		if err != nil {
			return billingObject{}, err
		}
		names := make([]string, len(addrs))
		for i, x := range addrs {
			names[i] = x.String()
		}
		return billingObject{Kind: "vip", Name: strings.Join(names, ","), Addrs: addrs}, nil
	}
	return billingObject{}, errors.New("object_required")
}

// billingOut is the answer of a billing query: the object's figures over
// the window, and the marks that say where the numbers came from.
type billingOut struct {
	Kind string   `json:"kind"`
	Name string   `json:"name"`
	VIPs []string `json:"vips"`
	// Where a single address belongs, so its bill says whose it is:
	// the product line claiming it, its host name, its named network.
	Product    string `json:"product,omitempty"`
	Host       string `json:"host,omitempty"`
	Network    string `json:"network,omitempty"`
	Prefix     string `json:"prefix,omitempty"`     // the group's or subnet's prefix
	VIPsTotal  int    `json:"vips_total,omitempty"` // the subnet's addresses, when the list is capped
	From       int64  `json:"from"`
	To         int64  `json:"to"`
	Registered bool   `json:"registered"`
	Notice     string `json:"notice,omitempty"`
	*store.Billing
	AvgBps  float64 `json:"avg_bps"`
	PeakBps float64 `json:"peak_bps"`
	PeakAt  int64   `json:"peak_at,omitempty"`
	// P95Bps is the 95th percentile of the total rate over the settled
	// buckets, the figure bandwidth is commonly billed on; P95Step is the
	// bucket it was taken over, in seconds, because a 95th percentile is
	// only comparable between bills taken over the same bucket width.
	P95Bps  float64 `json:"p95_bps"`
	P95Step int64   `json:"p95_step,omitempty"`
	// Charge is the priced window, when the object is priced (a pool,
	// or a product line in no pool). Pool names the pool a member
	// line is billed through instead; Method/Dir the pricing it
	// stands under. Currency is how the amount is written.
	Charge      *chargeOut `json:"charge,omitempty"`
	Pool        string     `json:"pool,omitempty"`
	Method      string     `json:"method,omitempty"`
	Dir         string     `json:"dir,omitempty"`
	Currency    string     `json:"currency,omitempty"`
	Decimals    int        `json:"currency_decimals,omitempty"`
	PoolMembers []string   `json:"pool_members,omitempty"`
}

// billingFor runs the one aggregation behind the statistics page, its
// CSV and the read-only page. The settled window is what the headline
// figures describe: AvgBps is the settled total over the settled span.
func (s *Server) billingFor(obj billingObject, q store.Query) (*billingOut, error) {
	var b *store.Billing
	var err error
	if obj.Kind == "subnet" || obj.Kind == "group" {
		b, err = s.Store.BillingSubnet(q, obj.Prefix)
	} else {
		b, err = s.Store.Billing(q, obj.Addrs)
	}
	if err != nil {
		return nil, err
	}
	out := s.billingOutOf(obj, q, b)
	if err := s.attachCharge(obj, q, out); err != nil {
		return nil, err
	}
	return out, nil
}

// attachCharge prices a detail answer: the object's own charge when
// it is a priced entity, its pool's name and method when it is
// billed through one. A single IP shows the object it belongs to
// (Product, above) and that object's method, never an invented
// amount of its own.
func (s *Server) attachCharge(obj billingObject, q store.Query, out *billingOut) error {
	cur := s.Inv.Currency()
	out.Currency, out.Decimals = cur.Symbol, cur.Decimals
	switch obj.Kind {
	case "pool":
		pool, ok := s.Inv.Pool(obj.Name)
		if !ok {
			return nil
		}
		out.PoolMembers = pool.Members
		co, err := s.entityCharge(pricedEntity{obj: obj, config: pool.Billing, key: "pool:" + obj.Name}, q, out)
		if err != nil {
			return err
		}
		out.Charge, out.Method, out.Dir = co, co.Method, co.Dir
		if co.Samples > 0 {
			out.P95Bps, out.P95Step = co.Rate95, 300
		}
	case "product":
		prod, ok := s.Inv.Product(obj.Name)
		if !ok {
			return nil
		}
		if pool, inPool := s.Inv.PoolOfProduct(obj.Name); inPool {
			out.Pool, out.Method, out.Dir = pool.Name, pool.Billing.Method, pool.Billing.Dir
			return nil
		}
		if prod.Billing == nil {
			return nil
		}
		co, err := s.entityCharge(pricedEntity{obj: obj, config: prod.Billing, key: "product:" + obj.Name}, q, out)
		if err != nil {
			return err
		}
		out.Charge, out.Method, out.Dir = co, co.Method, co.Dir
		if co.Samples > 0 {
			out.P95Bps, out.P95Step = co.Rate95, 300
		}
	case "vip":
		if len(obj.Addrs) == 1 {
			if prod, ok := s.Inv.ProductOf(obj.Addrs[0]); ok {
				if pool, inPool := s.Inv.PoolOfProduct(prod.Name); inPool {
					out.Pool, out.Method, out.Dir = pool.Name, pool.Billing.Method, pool.Billing.Dir
				} else if prod.Billing != nil {
					out.Method, out.Dir = prod.Billing.Method, prod.Billing.Dir
				}
			}
		}
	}
	return nil
}

// billingOutOf adds the headline figures to a billing result: the same
// ones the page, its CSV and a frozen statement show.
func (s *Server) billingOutOf(obj billingObject, q store.Query, b *store.Billing) *billingOut {
	out := &billingOut{Kind: obj.Kind, Name: obj.Name, Billing: b,
		From: q.From.UnixMilli(), To: q.To.UnixMilli(),
		Registered: s.pagesOpen(),
		Notice:     s.notice()}
	if obj.Kind == "subnet" || obj.Kind == "group" {
		// the addresses are the ones the traffic names, not an input:
		// the member split's, largest first, capped like it is
		out.Prefix = obj.Prefix.String()
		for _, m := range b.Members {
			out.VIPs = append(out.VIPs, m.Addr)
		}
		out.VIPsTotal = b.MembersTotal
	} else {
		for _, a := range obj.Addrs {
			out.VIPs = append(out.VIPs, a.String())
		}
	}
	if obj.Kind == "vip" && len(obj.Addrs) == 1 {
		a := obj.Addrs[0]
		if p, ok := s.Inv.ProductOf(a); ok {
			out.Product = p.Name
		}
		out.Host = s.Inv.Host(a)
		if n, ok := s.Inv.Network(a); ok {
			out.Network = n.Name
		}
	}
	settledEnd := q.To
	if b.SettledTo > 0 {
		settledEnd = time.UnixMilli(b.SettledTo).UTC()
	}
	if span := settledEnd.Sub(q.From).Seconds(); span > 0 {
		out.AvgBps = float64(b.Bytes) * 8 / span
	}
	// peak over the settled buckets only: a bucket still filling would pull
	// every one of them down, and nor are buckets from before there was any
	// data counted: zeros that are "not recorded", not "idle"
	settledMs := settledEnd.UnixMilli()
	live := func(t, step int64) bool {
		return !(step > 0 && t+step > settledMs) && !(b.DataFrom > 0 && t+step <= b.DataFrom)
	}
	for i, v := range b.Total {
		if !live(b.Times[i], b.Step*1000) {
			continue
		}
		if v > out.PeakBps {
			out.PeakBps, out.PeakAt = v, b.Times[i]
		}
	}
	// the 95th percentile over the five-minute points the bill is sold by,
	// not the chart's buckets, which may be hours wide
	times, step, tot := b.Times, b.Step, b.Total
	if f := b.Fine; f != nil {
		times, step, tot = f.Times, f.Step, f.Total
	}
	var vals []float64
	for i := range tot {
		if !live(times[i], step*1000) {
			continue
		}
		vals = append(vals, tot[i])
	}
	if len(vals) > 0 {
		out.P95Bps, out.P95Step = percentile95(vals), step
	}
	return out
}

// resolveKindObject resolves the (kind, object) pair a read-only
// account is bound to, or a creation asks for.
func (s *Server) resolveKindObject(kind, object string) (billingObject, error) {
	switch kind {
	case "product":
		return s.resolveBillingObject(map[string]string{"product": object})
	case "vip":
		return s.resolveBillingObject(map[string]string{"vip": object})
	}
	return billingObject{}, errors.New("bad_kind")
}

// billMaxSpan is the widest window one billing query may cover: a
// calendar month, and a day over for the viewer's zone. A bill is written
// per month; a wider query over a many-VIP line or a wide subnet would
// only cost the database time every other page is waiting on.
const billMaxSpan = 32 * 24 * time.Hour

// billingRange reads an explicit from/to window for a billing query.
// Unlike the chart pages it does not round the window to whole hours:
// a bill is written for the window that was asked for, to the minute the
// records are kept in.
func billingRange(r *http.Request) (store.Query, error) {
	v := r.URL.Query()
	f, t := v.Get("from"), v.Get("to")
	if f == "" || t == "" {
		// a whole calendar month, this one or the one named by month=,
		// cut on the viewer's clock
		zo := zoneOffset(v.Get("tz"))
		zone := time.FixedZone("", int(zo.Seconds()))
		now := time.Now().In(zone)
		y, m := now.Year(), now.Month()
		if mv := v.Get("month"); mv != "" {
			tm, err := time.Parse("2006-01", mv)
			if err != nil {
				return store.Query{}, errBadRange
			}
			y, m = tm.Year(), tm.Month()
		}
		from := time.Date(y, m, 1, 0, 0, 0, 0, zone)
		return store.Query{From: from.UTC(), To: from.AddDate(0, 1, 0).UTC(), ZoneOffset: zo}, nil
	}
	fm, err1 := strconv.ParseInt(f, 10, 64)
	tm, err2 := strconv.ParseInt(t, 10, 64)
	if d := tm - fm; err1 != nil || err2 != nil || d <= 0 || d > billMaxSpan.Milliseconds() {
		return store.Query{}, errBadRange
	}
	return store.Query{From: time.UnixMilli(fm).UTC(), To: time.UnixMilli(tm).UTC(),
		ZoneOffset: zoneOffset(v.Get("tz"))}, nil
}

// billingRequest settles what a billing call asks for: the object and
// the window, with the read-only caller's narrower rules applied — its
// bound object only, a window of at most fourteen days, and its rate
// limit — after the registration check, which comes first: the whole
// page is a registered feature. It writes the refusal itself and
// reports false.
func (s *Server) billingRequest(w http.ResponseWriter, r *http.Request) (billingObject, store.Query, bool) {
	if !s.registeredOnly(w, "billing") {
		return billingObject{}, store.Query{}, false
	}
	v := r.URL.Query()
	params := map[string]string{"product": v.Get("product"), "pool": v.Get("pool"), "vip": v.Get("vip"), "subnet": v.Get("subnet"), "group": v.Get("group")}
	if params["vip"] == "" {
		params["vip"] = v.Get("ip") // the single-IP spelling of the same ask
	}
	ro, isRO := s.roRole(userOf(r))
	if isRO {
		if params["subnet"] != "" || params["group"] != "" || params["pool"] != "" {
			// a subnet is not an object a read-only account can be
			// bound to, so asking for one is outside its scope,
			// whatever the installation's registration state
			writeErr(w, http.StatusForbidden, "readonly_scope", nil)
			return billingObject{}, store.Query{}, false
		}
		bound, err := s.resolveKindObject(ro.Kind, ro.Object)
		if err != nil {
			writeErr(w, http.StatusNotFound, err.Error(), nil)
			return billingObject{}, store.Query{}, false
		}
		// The scope is settled on what was asked for, before any of it
		// is resolved: another object is a refusal, whether or not it
		// exists, and only the bound object may pass.
		if p := params["product"]; p != "" && (bound.Kind != "product" || p != bound.Name) {
			writeErr(w, http.StatusForbidden, "readonly_scope", nil)
			return billingObject{}, store.Query{}, false
		}
		if a := params["vip"]; a != "" {
			// a read-only account is bound to one object; a list is
			// never it, and a member of the bound line asked for
			// alone is a different object than the line itself
			if strings.ContainsAny(a, ",， ") {
				writeErr(w, http.StatusForbidden, "readonly_scope", nil)
				return billingObject{}, store.Query{}, false
			}
			addr, perr := netip.ParseAddr(a)
			if perr == nil && (bound.Kind != "vip" || addr.Unmap().String() != bound.Name) {
				writeErr(w, http.StatusForbidden, "readonly_scope", nil)
				return billingObject{}, store.Query{}, false
			}
		}
		if params["product"] == "" && params["vip"] == "" {
			// asking for nothing in particular is asking for the bound
			// object: it is the only thing this account can mean
			params[bound.Kind] = bound.Name
		}
	}
	obj, err := s.resolveBillingObject(params)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error(), nil)
		return billingObject{}, store.Query{}, false
	}
	if isRO && (obj.Kind != ro.Kind || obj.Name != ro.Object) {
		writeErr(w, http.StatusForbidden, "readonly_scope", nil)
		return billingObject{}, store.Query{}, false
	}
	q, err := billingRange(r)
	if err != nil {
		failInput(w, err)
		return billingObject{}, store.Query{}, false
	}
	if isRO {
		if q.To.Sub(q.From) > roMaxSpan {
			writeErr(w, http.StatusBadRequest, "bad_range", nil)
			return billingObject{}, store.Query{}, false
		}
		if ok, retry := s.roRL.allow(ro.User, s.clientIP(r), time.Now()); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeErr(w, http.StatusTooManyRequests, "rate_limited", nil)
			return billingObject{}, store.Query{}, false
		}
		s.audit("billing query user=%s from=%s for %s %s", ro.User, s.clientIP(r), obj.Kind, obj.Name)
	}
	return obj, q, true
}

// billing answers GET /api/billing?product=…|vip=…|subnet=…&from&to (or &month=).
func (s *Server) billing(w http.ResponseWriter, r *http.Request) {
	obj, q, ok := s.billingRequest(w, r)
	if !ok {
		return
	}
	out, err := s.billingFor(obj, q)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// billingExport answers GET /api/billing/export. With group_by it is
// the grouped overview as a file (billing_overview.go); without, the
// one object the statistics page shows: one row per bucket, a final
// "total" row with the settled figures the page headlines, and the
// counting basis at the top so the file still says what its numbers
// mean. format=json carries the same figures with the basis as meta;
// filename= is the caller's name template (exportName).
func (s *Server) billingExport(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("group_by") != "" {
		s.billingGroupedExport(w, r)
		return
	}
	obj, q, ok := s.billingRequest(w, r)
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
	out, err := s.billingFor(obj, q)
	if err != nil {
		fail(w, err)
		return
	}
	zone := time.FixedZone("", int(q.ZoneOffset.Seconds()))
	name, suggestion, ok := exportName(v.Get("filename"),
		s.fileStem()+"-billing-"+fileNamePart(obj.Name), fileNamePart(obj.Name), obj.Kind, q.From, q.To, zone, "."+format)
	if !ok {
		writeErr(w, http.StatusBadRequest, "bad_filename", map[string]any{"suggestion": suggestion})
		return
	}
	meta := map[string]any{
		"basis":   "bytes = inbound + outbound, traffic inside the group counted once",
		"units":   "bytes are decimal-counted wire bytes; GB = 1000000000 bytes",
		"sampled": "figures come from sampled flow records and are estimates",
		"object":  obj.Name, "kind": obj.Kind,
		"from": out.From, "to": out.To,
		"complete":          out.DataFrom == 0 || out.DataFrom <= q.From.UnixMilli()+int64(time.Hour/time.Millisecond),
		"data_from":         out.DataFrom,
		"settled_to":        out.SettledTo,
		"tz_offset_seconds": int(q.ZoneOffset.Seconds()),
		"generated_at":      time.Now().UnixMilli(),
		"currency":          out.Currency,
		"method":            out.Method,
		"dir":               out.Dir,
		"pool":              out.Pool,
	}
	if out.Charge != nil {
		meta["amount"] = out.Charge.Amount
		meta["overage"] = out.Charge.Overage
		meta["price"] = out.Charge.PriceText
		meta["rate95_bps"] = out.Charge.Rate95
		meta["commit_bps"] = out.Charge.Commit
	}
	setDownload(w, name)
	if format == "json" {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		body, _ := json.MarshalIndent(map[string]any{"meta": meta, "billing": out}, "", " ")
		w.Write(body)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Write([]byte{0xEF, 0xBB, 0xBF})
	cw := csv.NewWriter(w)
	for _, k := range []string{"basis", "units", "sampled", "object", "kind", "from", "to",
		"complete", "data_from", "settled_to", "tz_offset_seconds", "generated_at"} {
		cw.Write([]string{"# " + k + ": " + fmt.Sprint(meta[k])})
	}
	cw.Write([]string{"bucket_start", "bucket_end", "in_bytes", "out_bytes", "bytes",
		"in_bps", "out_bps", "total_bps"})
	step := time.Duration(out.Step) * time.Second
	row := func(i int) []string {
		start := time.UnixMilli(out.Times[i]).In(zone)
		secs := step.Seconds()
		ib := uint64(math.Round(out.In[i] * secs / 8))
		ob := uint64(math.Round(out.Out[i] * secs / 8))
		tb := uint64(math.Round(out.Total[i] * secs / 8))
		return []string{start.Format(time.RFC3339), start.Add(step).Format(time.RFC3339),
			strconv.FormatUint(ib, 10), strconv.FormatUint(ob, 10), strconv.FormatUint(tb, 10),
			strconv.FormatFloat(out.In[i], 'f', 0, 64), strconv.FormatFloat(out.Out[i], 'f', 0, 64),
			strconv.FormatFloat(out.Total[i], 'f', 0, 64)}
	}
	for i := range out.Times {
		cw.Write(row(i))
	}
	cw.Write([]string{"total", "", strconv.FormatUint(out.InBytes, 10), strconv.FormatUint(out.OutBytes, 10),
		strconv.FormatUint(out.Bytes, 10), "", "", ""})
	cw.Flush()
}

// maxVIPs is how many addresses one ad-hoc VIP list may name.
const maxVIPs = 64

// parseVIPs reads the vip parameter: one address, or several merged into
// one bill, separated by commas (a full-width comma or spaces work too,
// as they are typed). Repeats are dropped, the order is kept.
func parseVIPs(s string) ([]netip.Addr, error) {
	f := strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == '，' || r == ' ' || r == '\t' })
	if len(f) == 0 {
		return nil, errors.New("bad_vip")
	}
	seen := map[netip.Addr]bool{}
	var out []netip.Addr
	for _, x := range f {
		a, err := netip.ParseAddr(x)
		if err != nil {
			return nil, errors.New("bad_vip")
		}
		a = a.Unmap()
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	if len(out) > maxVIPs {
		return nil, errors.New("bad_vip")
	}
	return out, nil
}

// billingLookup answers GET /api/billing/lookup?q=…: what the typed
// text names — one IP, several IPs billed together, a CIDR range, a
// product line or a named IP group — settled by the server so the
// page opens the right bill. Input that cannot be an address is
// refused plainly; input that nearly is (full-width punctuation, a
// CIDR with host bits, leading zeros) is refused with the nearest
// spelling that works, never silently reinterpreted.
func (s *Server) billingLookup(w http.ResponseWriter, r *http.Request) {
	if !s.registeredOnly(w, "billing") {
		return
	}
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	obj, suggestion, ok := s.lookupObject(q)
	if !ok {
		extra := map[string]any(nil)
		if suggestion != "" {
			extra = map[string]any{"suggestion": suggestion}
		}
		writeErr(w, http.StatusBadRequest, "bad_ip", extra)
		return
	}
	if ro, isRO := s.roRole(userOf(r)); isRO {
		if obj.Kind != ro.Kind || obj.Name != ro.Object {
			writeErr(w, http.StatusForbidden, "readonly_scope", nil)
			return
		}
		if ok, retry := s.roRL.allow(ro.User, s.clientIP(r), time.Now()); !ok {
			w.Header().Set("Retry-After", strconv.Itoa(retry))
			writeErr(w, http.StatusTooManyRequests, "rate_limited", nil)
			return
		}
		s.audit("billing lookup user=%s from=%s for %s %s", ro.User, s.clientIP(r), obj.Kind, obj.Name)
	}
	out := map[string]any{"kind": obj.Kind, "name": obj.Name}
	if obj.Prefix.IsValid() {
		out["prefix"] = obj.Prefix.String()
	}
	if len(obj.Addrs) > 0 {
		addrs := make([]string, len(obj.Addrs))
		for i, a := range obj.Addrs {
			addrs[i] = a.String()
		}
		out["addrs"] = addrs
	}
	if obj.Kind == "vip" && len(obj.Addrs) == 1 {
		a := obj.Addrs[0]
		if p, ok := s.Inv.ProductOf(a); ok {
			out["product"] = p.Name
		}
		if h := s.Inv.Host(a); h != "" {
			out["host"] = h
		}
		if n, ok := s.Inv.Network(a); ok {
			out["network"] = n.Name
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// lookupObject settles typed text into a billing object, or refuses
// it with a suggestion when a near spelling would work.
func (s *Server) lookupObject(q string) (billingObject, string, bool) {
	if q == "" {
		return billingObject{}, "", false
	}
	if obj, err := s.resolveBillingObject(map[string]string{"product": q}); err == nil {
		return obj, "", true
	}
	for _, n := range s.Inv.Networks() {
		if n.Name == q {
			return billingObject{Kind: "group", Name: n.Name, Prefix: n.Prefix}, "", true
		}
	}
	if pool, ok := s.Inv.Pool(q); ok {
		return billingObject{Kind: "pool", Name: pool.Name, Addrs: pool.Addrs}, "", true
	}
	// full-width punctuation is a typing habit, not an address: the
	// normalized spelling is offered, not taken
	norm := strings.NewReplacer("，", ",", "。", ".", "：", ":", "／", "/", "　", " ").Replace(q)
	if norm != q {
		if _, _, ok := s.lookupObject(norm); ok {
			return billingObject{}, norm, false
		}
		return billingObject{}, "", false
	}
	if strings.Contains(q, "/") {
		p, err := netip.ParsePrefix(q)
		if err != nil {
			// a bare address with a stray slash, or a mask that is
			// not a number: offer the /24 (IPv6 /64) it stands in
			if a, aerr := netip.ParseAddr(strings.SplitN(q, "/", 2)[0]); aerr == nil {
				bits := 24
				if a.Is6() {
					bits = 64
				}
				return billingObject{}, netip.PrefixFrom(a.Unmap(), bits).Masked().String(), false
			}
			return billingObject{}, "", false
		}
		if p != p.Masked() {
			// host bits set: which range was meant is the caller's
			// to confirm, so the masked range is a suggestion
			return billingObject{}, p.Masked().String(), false
		}
		return billingObject{Kind: "subnet", Name: p.String(), Prefix: p}, "", true
	}
	addrs, err := parseVIPs(q)
	if err == nil {
		names := make([]string, len(addrs))
		for i, a := range addrs {
			names[i] = a.String()
		}
		return billingObject{Kind: "vip", Name: strings.Join(names, ","), Addrs: addrs}, "", true
	}
	// leading zeros read as octal to some tools and decimal to
	// others; the plain spelling is offered instead of guessing
	if fixed := stripLeadingZeros(q); fixed != q {
		if _, _, ok := s.lookupObject(fixed); ok {
			return billingObject{}, fixed, false
		}
	}
	return billingObject{}, "", false
}

func stripLeadingZeros(q string) string {
	parts := strings.FieldsFunc(q, func(r rune) bool { return r == ',' || r == ' ' || r == '\t' })
	for i, p := range parts {
		octets := strings.Split(p, ".")
		if len(octets) != 4 {
			continue
		}
		for j, o := range octets {
			for len(o) > 1 && o[0] == '0' {
				o = o[1:]
			}
			octets[j] = o
		}
		parts[i] = strings.Join(octets, ".")
	}
	return strings.Join(parts, ",")
}

// percentile95 is the nearest-rank 95th percentile: sorted, the top 5%
// of the samples are the ones left out, and the next one is the figure.
// It sorts vals in place.
func percentile95(vals []float64) float64 {
	if len(vals) == 0 {
		return 0
	}
	sort.Float64s(vals)
	k := int(math.Ceil(0.95*float64(len(vals)))) - 1
	return vals[max(k, 0)]
}
