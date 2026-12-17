package api

import (
	"net/http"
	"sort"
	"strings"

	"github.com/githubflyideas/traffic66/internal/store"
)

// The machine-readable description of the HTTP API. The routes come from
// apiRouteTable, the table the 405 fallback answers from, and each route's
// parameters, request body and answer from apiDocs below; a test checks
// that every route has an entry and that the query parameters listed are
// exactly the ones its handler reads, so the document cannot drift from
// what the server does.

// pdoc is one parameter.
type pdoc struct {
	name, in, typ, desc string
	required            bool
	enum                []string
}

func qp(name, typ, desc string) pdoc { return pdoc{name: name, in: "query", typ: typ, desc: desc} }

func qreq(name, typ, desc string) pdoc {
	return pdoc{name: name, in: "query", typ: typ, desc: desc, required: true}
}

func qenum(name, desc string, required bool, values ...string) pdoc {
	return pdoc{name: name, in: "query", typ: "string", desc: desc, required: required, enum: values}
}

// rdoc is what one route takes and answers.
type rdoc struct {
	summary  string
	params   []pdoc
	body     map[string]any // the JSON request body's schema; nil for none
	rawBody  string         // instead of JSON: the media type of an upload
	resp     map[string]any // the 200 answer's JSON schema; nil for {}
	respType string         // instead of JSON: the media type of the 200 answer
	public   bool           // no sign-in needed
}

// schema helpers
func sStr(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func sInt(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }
func sBool(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func sTime(desc string) map[string]any {
	return map[string]any{"type": "string", "format": "date-time", "description": desc}
}
func sArr(items map[string]any, desc string) map[string]any {
	return map[string]any{"type": "array", "items": items, "description": desc}
}
func sAny(desc string) map[string]any { return map[string]any{"type": "object", "description": desc} }
func sRef(name string) map[string]any { return map[string]any{"$ref": "#/components/schemas/" + name} }

// sObj is an object with the given properties; required names follow.
func sObj(props map[string]any, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

// The query window every flow query reads (parseQuery).
var windowParams = []pdoc{
	qenum("range", "window ending now; ignored when from and to are given; an unknown value is 400 bad_range. Default 24h", false, rangeNames()...),
	qp("from", "integer", "window start, unix milliseconds (with to; at most 30 days, longer windows are cut to whole hours)"),
	qp("to", "integer", "window end, unix milliseconds (with from)"),
	qp("tz", "integer", "the viewer's zone, minutes east of UTC (-840 to 840), for day columns"),
	qp("f", "string", `filters, a JSON array of {"f": field, "v": value, "neg": bool}, at most 20; fields such as ip, port, asn, proto, cc, app, dir, iface, vlan`),
	qenum("dup", "1 counts the flows a second exporter reported again (normally left out)", false, "1"),
}

var dsParam = qenum("ds", "sb reads the imported capture files (offline analysis) instead of the live data", false, "sb")

func rangeNames() []string {
	out := make([]string, 0, len(ranges))
	for k := range ranges {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func with(groups ...[]pdoc) []pdoc {
	var out []pdoc
	for _, g := range groups {
		out = append(out, g...)
	}
	return out
}

func one(p ...pdoc) []pdoc { return p }

var limitParamDoc = qp("limit", "integer", "rows, 1 to 1000")

var (
	okResp    = sObj(map[string]any{"ok": sStr("saved, deleted or voided")})
	okTrue    = sObj(map[string]any{"ok": sBool("true")})
	billObj   = []pdoc{qp("product", "string", "a product line name"), qp("pool", "string", "a billing pool"), qp("ip", "string", "one address"), qp("vip", "string", "comma-separated addresses billed together"), qp("group", "string", "a named IP group"), qp("subnet", "string", "a CIDR range")}
	monthDoc  = qp("month", "string", "calendar month YYYY-MM in the viewer's zone, instead of from/to")
	billRange = []pdoc{qp("from", "integer", "start, unix milliseconds"), qp("to", "integer", "end, unix milliseconds"), qp("tz", "integer", "the viewer's zone, minutes east of UTC"), monthDoc}
	overview  = []pdoc{
		qenum("group_by", "grouping of the rows: product lines, billing pools, IP groups, single IPs, subnets, or every object; default product. A read-only account always gets its bound object only", false, "product", "pool", "group", "ip", "subnet", "object"),
		qenum("granularity", "series and trend bucket; default day", false, "day", "month"),
		qp("search", "string", "rows whose name or label contains this; the summary stays the whole scope's"),
		qenum("sort", "row order; default bytes", false, "bytes", "in_bytes", "out_bytes", "name", "share", "delta_pct", "amount"),
		qenum("order", "default desc, asc for sort=name", false, "asc", "desc"),
		qp("limit", "integer", "rows per page (total_rows says how many there are)"),
		qp("offset", "integer", "first row of the page"),
	}
	atDoc       = qp("at", "string", "a day in the cycle, YYYY-MM-DD or unix milliseconds; default today")
	invoiceList = sObj(map[string]any{"invoices": sArr(sRef("InvoiceRecord"), "newest first, without the measurements")})
	roBodyDoc   = sObj(map[string]any{"user": sStr("account name"), "password": sStr("at least 10 characters"), "kind": map[string]any{"type": "string", "enum": []string{"vip", "product"}, "description": "what the account may see"}, "object": sStr("the address list or product line it is bound to"), "disabled": sBool("signing in refused while true")}, "user")
)

// apiDocs is what each route takes and answers, by "METHOD /path".
var apiDocs = map[string]rdoc{
	// sign-in and accounts
	"POST /api/login":               {summary: "sign in; sets the session cookie", public: true, body: sObj(map[string]any{"user": sStr(""), "password": sStr("")}, "user", "password"), resp: sObj(map[string]any{"user": sStr("the signed-in user"), "must_change": sBool("the default password must be changed first")})},
	"POST /api/logout":              {summary: "sign out; clears the session cookie", public: true},
	"GET /api/loginhint":            {summary: "what the sign-in page shows: whether the default password is still in use", public: true, resp: sObj(map[string]any{"default": sBool("the installation still has its first password"), "demo": sBool("the demo installation"), "brand": sAny("product name and logo shown on the page")})},
	"GET /api/openapi.json":         {summary: "this document", public: true, resp: sAny("OpenAPI 3.1 document")},
	"GET /api/status":               {summary: "the installation's state: version, collectors, storage, licence", resp: sObj(map[string]any{"version": sStr(""), "uptime": sInt("seconds"), "records_per_sec": map[string]any{"type": "number"}, "rows_per_sec": map[string]any{"type": "number"}, "disk_bytes": sInt(""), "disk_free": sInt(""), "retention_days": sInt(""), "sources": sArr(sAny("an exporter"), ""), "license": sAny("trial or licence state"), "paid": sBool("a licence is installed")})},
	"GET /metrics":                  {summary: "Prometheus metrics", respType: "text/plain; version=0.0.4"},
	"GET /api/manual":               {summary: "the user manual as Markdown", params: one(qp("lang", "string", "language code such as zh or ja; default en")), respType: "text/markdown; charset=utf-8"},
	"GET /api/manual/images/{name}": {summary: "an image of the manual", respType: "image/png"},
	"GET /api/me":                   {summary: "the signed-in user", resp: sObj(map[string]any{"user": sStr(""), "admin": sBool(""), "must_change": sBool(""), "fixed": sBool("accounts come from -password"), "ldap": sBool("signed in from the directory"), "readonly": sBool("a read-only customer account"), "kind": sStr("read-only: vip or product"), "object": sStr("read-only: the bound object")})},
	"POST /api/password":            {summary: "change the signed-in user's password", body: sObj(map[string]any{"old": sStr("current password"), "new": sStr("new password, at least 10 characters")}, "old", "new")},
	"GET /api/users":                {summary: "the accounts", resp: sObj(map[string]any{"users": sArr(sStr(""), ""), "admin": sStr("the administrator"), "limit": sInt("accounts this edition allows; 0 for no limit")})},
	"POST /api/users":               {summary: "add an account, or reset its password (administrator)", body: sObj(map[string]any{"user": sStr(""), "password": sStr("at least 10 characters"), "reset": sBool("replace the password of an existing account")}, "user", "password")},
	"DELETE /api/users":             {summary: "delete an account (administrator); its sessions and tokens end", params: one(qp("user", "string", "the account (or {\"user\"} in the body)")), body: sObj(map[string]any{"user": sStr("")})},
	"GET /api/tokens":               {summary: "the API tokens, never their secrets (administrator, signed-in session only)", resp: sObj(map[string]any{"tokens": sArr(sRef("Token"), "")})},
	"POST /api/tokens":              {summary: "make an API token; the secret is shown this once (administrator, signed-in session only)", body: sObj(map[string]any{"name": sStr("what it is for, up to 64 characters"), "scope": map[string]any{"type": "string", "enum": []string{"read", "write"}, "description": "read may only GET; default read"}, "user": sStr("the user it signs in as; default the caller"), "expires_at": sTime("when it stops working (RFC 3339); or"), "expires_in_days": sInt("days from now it stops working, 1 to 3650; none for no expiry")}, "name"), resp: sObj(map[string]any{"token": sStr("the secret, t66_…"), "entry": sRef("Token")})},
	"DELETE /api/tokens":            {summary: "revoke an API token (administrator, signed-in session only)", params: one(qreq("id", "string", "the token's id"))},

	// flow data
	"GET /api/overview":         {summary: "totals, series and top lists for the window, with a comparison", params: with(windowParams, one(dsParam, qenum("base", "comparison basis; week and avg4 need a licence; default auto", false, "auto", "week", "avg4"))), resp: sObj(map[string]any{"from": sInt("unix ms"), "to": sInt("unix ms"), "totals": sRef("Totals"), "series": sRef("Series"), "basis": sStr("comparison basis used"), "base_totals": sRef("Totals"), "baseline": sArr(map[string]any{"type": "number"}, "the comparison series"), "peak_bps": map[string]any{"type": "number"}, "peak_at": sInt("unix ms"), "now_bps": map[string]any{"type": "number"}, "dir": sAny("split by direction")})},
	"GET /api/topn":             {summary: "a ranking of one dimension", params: with(windowParams, one(dsParam, qenum("dim", "what is ranked", true, store.Dimensions()...), qenum("by", "measure ranked by; default wire", false, store.Rankings()...), qenum("asc", "1 ranks the smallest first", false, "1"), limitParamDoc)), resp: sObj(map[string]any{"dim": sStr(""), "rows": sArr(sRef("TopRow"), ""), "rollup": sBool("answered from summaries, not flow records"), "source": sStr("detail or the summary read"), "rolled_from": sInt("unix ms"), "rolled_to": sInt("unix ms"), "partial_from": sInt("unix ms: detail data starts after the window's start")})},
	"GET /api/sankey":           {summary: "flow paths: three columns and the traffic between them", params: with(windowParams, one(dsParam, qenum("by", "the columns; default host", false, store.SankeyModes()...))), resp: sObj(map[string]any{"by": sStr(""), "seg_app": sArr(sRef("SankeyLink"), "first column to second"), "app_cc": sArr(sRef("SankeyLink"), "second column to third")})},
	"GET /api/series":           {summary: "a measure over time split by a dimension", params: with(windowParams, one(dsParam, qenum("by", "the split; ifload is interface load, ifsplit one line per interface of the scope", true, append(store.SeriesKeys(), "ifload", "ifsplit")...), qenum("dir", "with by=ifsplit: in (entered through the interface) or out (left through it)", false, "in", "out"), qenum("measure", "bits (wire) or packets per second; default wire", false, "wire", "pkts"), qp("top", "integer", "values kept, 1 to 20; default 8"))), resp: sRef("Series")},
	"GET /api/records":          {summary: "flow records, newest first", params: with(windowParams, one(dsParam, limitParamDoc, qp("offset", "integer", "rows skipped"), qenum("stats", "1 answers counts and a histogram instead of rows", false, "1"))), resp: sObj(map[string]any{"rows": sArr(sRef("Record"), ""), "detail_from": sInt("unix ms: the oldest flow record kept"), "source": sStr("rollup_only when no flow records cover the window"), "total": sInt("with stats=1"), "flows": sInt("with stats=1"), "hist": sArr(sInt(""), "with stats=1")})},
	"GET /api/threats":          {summary: "traffic with addresses on the threat lists", params: with(windowParams, one(dsParam, limitParamDoc)), resp: sObj(map[string]any{"rows": sArr(sRef("TopRow"), ""), "lists": sAny("entries per list"), "list_info": sAny(""), "trusted_entries": sInt("")})},
	"GET /api/rings":            {summary: "two-level split: an inner dimension and an outer one within each value", params: with(windowParams, one(dsParam, qenum("inner", "inner ring", true, store.RingKeys()...), qenum("outer", "outer ring, not the inner one", true, store.RingKeys()...))), resp: sObj(map[string]any{"inner": sArr(sAny(""), ""), "outer": sArr(sAny(""), ""), "total": sInt("")})},
	"GET /api/geolines":         {summary: "traffic by country pair for the map", params: with(windowParams, one(dsParam)), resp: sObj(map[string]any{"lines": sArr(sAny(""), ""), "origins": sArr(sAny(""), "")})},
	"GET /api/report":           {summary: "a printable report of the window", params: with(windowParams, one(dsParam, qp("if", "string", "one interface, exporter/ifindex"))), resp: sAny("totals, series, interfaces and findings")},
	"GET /api/export/rollups":   {summary: "hourly interface totals as CSV (up to the summary retention)", params: windowParams, respType: "text/csv; charset=utf-8"},
	"GET /api/ifaces":           {summary: "the exporters' interfaces with their traffic", params: windowParams, resp: sObj(map[string]any{"ifaces": sArr(sRef("Interface"), ""), "default": sStr("the default interface view")})},
	"GET /api/recon":            {summary: "one interface's SNMP counters against its flows (licence)", params: with(windowParams, one(qreq("exporter", "string", "exporter address"), qreq("ifindex", "integer", "interface number"))), resp: sAny("counter and flow volumes side by side")},
	"GET /api/sources":          {summary: "the exporters sending to the collectors", resp: sAny("exporters with rates and warnings")},
	"POST /api/sources/block":   {summary: "ignore an exporter (administrator)", body: sObj(map[string]any{"exporter": sStr("address"), "note": sStr("")}, "exporter"), resp: sObj(map[string]any{"blocked": sArr(sAny(""), "")})},
	"DELETE /api/sources/block": {summary: "stop ignoring an exporter (administrator)", params: one(qreq("exporter", "string", "address")), resp: sObj(map[string]any{"blocked": sArr(sAny(""), "")})},
	"POST /api/resolve":         {summary: "reverse DNS names of addresses", body: sObj(map[string]any{"ips": sArr(sStr(""), "addresses")}, "ips"), resp: map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}, "description": "address → name"}},

	// inventory, racks, threats, findings
	"GET /api/inventory":        {summary: "the inventory file: product lines, pools, groups, limits (licence)", resp: sObj(map[string]any{"text": sStr("")})},
	"POST /api/inventory":       {summary: "replace the inventory file (administrator, licence)", body: sObj(map[string]any{"text": sStr("the whole file")}, "text"), resp: okResp},
	"POST /api/iface":           {summary: "name an interface (administrator, licence)", body: sObj(map[string]any{"exporter": sStr(""), "ifindex": sInt(""), "name": sStr(""), "tag": sStr(""), "default": sBool("the default interface view")}, "exporter", "ifindex"), resp: okResp},
	"GET /api/racks":            {summary: "devices by room and rack", resp: sObj(map[string]any{"devices": sArr(sAny(""), ""), "admin": sBool("")})},
	"POST /api/racks/device":    {summary: "describe a device and its ports (administrator, licence)", body: sObj(map[string]any{"exporter": sStr(""), "name": sStr(""), "room": sStr(""), "rack": sStr(""), "ifaces": sArr(sObj(map[string]any{"ifindex": sInt(""), "name": sStr(""), "isp": sStr(""), "circuit": sStr("")}), "at most 4096")}, "exporter"), resp: okTrue},
	"POST /api/racks/iface":     {summary: "describe one port (administrator, licence)", body: sObj(map[string]any{"exporter": sStr(""), "ifindex": sInt(""), "name": sStr(""), "isp": sStr(""), "circuit": sStr("")}, "exporter", "ifindex"), resp: okTrue},
	"GET /api/threats/lists":    {summary: "the threat lists", resp: sAny("lists with sizes, notes and expiry")},
	"POST /api/threats/lists":   {summary: "add or replace a threat list (administrator)", body: sObj(map[string]any{"name": sStr("letters, digits, . _ -, up to 40"), "text": sStr("addresses, networks and AS numbers, one per line"), "note": sStr(""), "expires": sStr("YYYY-MM-DD, or empty for none"), "file": sStr("")}, "name"), resp: sObj(map[string]any{"name": sStr(""), "entries": sInt(""), "lists": sAny("")})},
	"DELETE /api/threats/lists": {summary: "delete a threat list (administrator)", params: one(qreq("name", "string", "")), resp: sObj(map[string]any{"lists": sAny("")})},
	"POST /api/threats/trusted": {summary: "replace the trusted addresses (administrator)", body: sObj(map[string]any{"text": sStr("addresses and networks, one per line")}, "text"), resp: sObj(map[string]any{"trusted_entries": sInt("")})},
	"POST /api/threats/retro":   {summary: "search the kept flows for a threat list's addresses (administrator, licence)", body: sObj(map[string]any{"name": sStr("the list")}, "name"), resp: sAny("matches with their first and last contact")},
	"GET /api/geopolicy":        {summary: "the countries/regions traffic with is reported", resp: sObj(map[string]any{"countries": sArr(sStr("ISO 3166 code"), ""), "editable": sBool("")})},
	"POST /api/geopolicy":       {summary: "replace the country/region policy (administrator, licence)", body: sObj(map[string]any{"countries": sArr(sStr("two-letter ISO 3166 code, each once"), "")}, "countries"), resp: sObj(map[string]any{"countries": sArr(sStr(""), "")})},
	"GET /api/findings":         {summary: "attacks and anomalies found (licence)", params: with(windowParams, one(dsParam, qenum("status", "default open", false, "open", "done", "false", "all"), qp("ip", "string", "only findings about this address"), qp("limit", "integer", "rows, 1 to 1000; default 500"))), resp: sObj(map[string]any{"findings": sArr(sRef("Finding"), ""), "open": sObj(map[string]any{"high": sInt(""), "medium": sInt(""), "low": sInt("")}), "notice": sAny(""), "detector": sAny("")})},
	"POST /api/findings":        {summary: "mark findings open, done or false (licence)", params: one(dsParam), body: sObj(map[string]any{"ids": sArr(sInt(""), ""), "status": map[string]any{"type": "string", "enum": []string{"open", "done", "false"}}}, "ids", "status"), resp: okTrue},
	"GET /api/watches":          {summary: "the traffic limits and how they stand (licence)", resp: sObj(map[string]any{"watches": sArr(sAny(""), ""), "paid": sBool("")})},
	"GET /api/notify":           {summary: "the traffic alert settings (mail password left out), the sending so far and the addresses watched (administrator, licence)", resp: sObj(map[string]any{"config": sAny("enabled, min_base_bps, surge_pct, drop_pct, for_min, per_hour, smtp, smtp_tls, smtp_user, from, to, webhook, webhook_format"), "has_pass": sBool(""), "stats": sAny(""), "watching": sArr(sAny("addr, product, peak_bps"), ""), "picked_at": sTime(""), "formats": sArr(sStr(""), "")})},
	"POST /api/notify":          {summary: "replace the traffic alert settings; an empty smtp_pass keeps the saved one (administrator, licence)", body: sObj(map[string]any{"enabled": sBool(""), "min_base_bps": sInt("usual traffic an address must reach, bits per second"), "surge_pct": sInt("rise over the usual, percent; 0: off"), "drop_pct": sInt("fall under the usual, percent; 0: off"), "for_min": sInt("minutes, 5 to 60"), "per_hour": sInt("messages at most in any hour"), "smtp": sStr("host:port"), "smtp_tls": sStr("starttls, tls or none"), "smtp_user": sStr(""), "smtp_pass": sStr(""), "clear_pass": sBool(""), "from": sStr(""), "to": sArr(sStr("email address"), ""), "webhook": sStr("http or https URL"), "webhook_format": sStr("json, wecom, dingtalk, feishu or slack")}), resp: sAny("as GET /api/notify")},
	"POST /api/notify/test":     {summary: "send a test alert with the saved settings (administrator, licence)", resp: sObj(map[string]any{"sent": sBool("")})},
	"POST /api/watches/test":    {summary: "try a traffic limit line against the past days; nothing is saved (licence)", body: sObj(map[string]any{"line": sStr("a limit line as in the inventory"), "days": sInt("days tried")}, "line"), resp: sObj(map[string]any{"watch": sAny(""), "result": sAny("")})},
	"GET /api/watches/suggest":  {summary: "propose a ceiling and a floor from how the traffic ran (licence)", params: one(qreq("target", "string", "product line, pool or group"), qenum("dir", "default total", false, "in", "out", "total"), qp("days", "integer", "days looked at")), resp: sAny("proposed limits")},

	// housekeeping, sandbox, settings
	"GET /api/cleanup":           {summary: "disk use and what can be deleted", resp: sObj(map[string]any{"options": sArr(sAny(""), ""), "disk_bytes": sInt(""), "oldest": sTime(""), "exporters": sArr(sAny(""), "")})},
	"POST /api/cleanup":          {summary: "delete flow data older than some days, 0 for all; billing figures stay (administrator)", body: sObj(map[string]any{"days": sInt("0 or more"), "confirm": sBool("must be true"), "all": sBool("must be true with days 0; not for an API token")}, "days", "confirm"), resp: sRef("PurgeSize")},
	"POST /api/cleanup/billing":  {summary: "delete billing summaries and cost samples older than some days, 0 for all (administrator, signed in)", body: sObj(map[string]any{"days": sInt("0 or more"), "confirm": sBool("must be true"), "all": sBool("must be true with days 0")}, "days", "confirm"), resp: sObj(map[string]any{"rows": sInt("")})},
	"POST /api/cleanup/exporter": {summary: "delete all data of one exporter (administrator)", body: sObj(map[string]any{"exporter": sStr("address"), "confirm": sBool("must be true")}, "exporter", "confirm"), resp: sRef("PurgeSize")},
	"GET /api/sandbox":           {summary: "the imported capture files", resp: sAny("files and limits")},
	"POST /api/sandbox/files":    {summary: "import a capture file (.pcap, .pcapng)", params: one(qreq("name", "string", "file name")), rawBody: "application/octet-stream", resp: sObj(map[string]any{"file": sAny(""), "sandbox": sAny("")})},
	"DELETE /api/sandbox/files":  {summary: "remove an imported capture file (administrator)", params: one(qreq("name", "string", "file name")), resp: sAny("the files left")},
	"POST /api/sandbox/active":   {summary: "choose the capture file the pages read with ds=sb", params: one(qreq("name", "string", "file name")), resp: sAny("the files")},
	"POST /api/license":          {summary: "install a licence (administrator)", body: sObj(map[string]any{"text": sStr("the licence file's text")}, "text"), resp: sObj(map[string]any{"license": sAny("")})},
	"GET /api/ssl":               {summary: "HTTPS and SSL certificate status (administrator)", resp: sObj(map[string]any{"mode": sStr("off, self, upload or acme"), "redirect": sBool(""), "sans": sArr(sStr(""), ""), "domains": sArr(sStr(""), ""), "email": sStr(""), "cli_locked": sBool(""), "cli_http": sBool("plain HTTP locked by the -http flag"), "active": sBool(""), "self_signed": sBool(""), "names": sArr(sStr(""), ""), "not_after": sTime(""), "fingerprint": sStr(""), "error": sStr("")})},
	"POST /api/ssl":              {summary: "configure HTTPS and SSL certificate (administrator; automatic ACME certificates need registration)", body: sObj(map[string]any{"mode": sStr("off, self, upload or acme"), "redirect": sBool(""), "sans": sArr(sStr(""), ""), "domains": sArr(sStr(""), ""), "email": sStr(""), "cert_pem": sStr(""), "key_pem": sStr("")}, "mode"), resp: sAny("updated SSL status")},
	"GET /api/ssl/cert":          {summary: "download the active certificate PEM (administrator)", resp: sObj(map[string]any{"pem": sStr(""), "filename": sStr("")})},
	"POST /api/logo":             {summary: "set the logo (administrator, licence): PNG, SVG, JPEG, WebP or GIF, at most 1 MB", rawBody: "application/octet-stream", resp: sObj(map[string]any{"ok": sBool(""), "type": sStr("file type")})},
	"DELETE /api/logo":           {summary: "remove the logo (administrator)", resp: okTrue},
	"GET /api/geo":               {summary: "the address databases in use", resp: sObj(map[string]any{"sources": sArr(sAny(""), "")})},
	"POST /api/geo":              {summary: "install a MaxMind .mmdb or an IP-to-ASN table, optionally gzipped (administrator)", rawBody: "application/octet-stream", resp: sObj(map[string]any{"installed": sStr("file name"), "sources": sArr(sAny(""), "")})},
	"DELETE /api/geo":            {summary: "remove an installed address database (administrator)", params: one(qreq("file", "string", "file name")), resp: sObj(map[string]any{"sources": sArr(sAny(""), "")})},
	"POST /api/geo/dbip":         {summary: "download the latest DB-IP Lite databases (administrator); 502 upstream if the download fails", resp: sObj(map[string]any{"sources": sArr(sAny(""), "")})},

	// bandwidth billing
	"GET /api/billing":          {summary: "volume and 95th percentile of one object (licence for groups and pricing)", params: with(billObj, billRange), resp: sAny("volumes, percentile and, when priced, charge, currency and sample counts")},
	"GET /api/billing/overview": {summary: "all billed objects grouped, with a summary", params: with(overview, billRange), resp: sAny("rows, summary (amount, prev_amount, forecast_amount), series")},
	"GET /api/billing/lookup":   {summary: "find what an address, range or name is billed under", params: one(qreq("q", "string", "an IP, comma-separated IPs, a CIDR range, a product line, pool or group name; a near miss is 400 bad_ip with a suggestion")), resp: sAny("the matching objects")},
	"GET /api/billing/export": {summary: "the billing figures as a file", params: with(billObj, billRange, overview, one(
		qenum("format", "default csv", false, "csv", "json"),
		qenum("split", "one file per group in a zip", false, "group"),
		qp("filename", "string", "file name template with {object} {group} {month} {date} {from} {to}; an unusable name is 400 bad_filename with a suggestion"))), respType: "text/csv; charset=utf-8"},
	"GET /api/billing/book":             {summary: "the customers and their contracts (licence)", resp: sObj(map[string]any{"customers": sArr(sRef("Customer"), ""), "contracts": sArr(sRef("Contract"), "")})},
	"POST /api/billing/customers":       {summary: "add or change a customer (administrator, licence)", body: sRef("Customer"), resp: okResp},
	"POST /api/billing/contracts":       {summary: "add or change a contract (administrator, licence)", body: sRef("Contract"), resp: okResp},
	"GET /api/billing/invoices":         {summary: "the kept invoices (licence)", params: one(qp("contract", "string", "one contract's; default all")), resp: invoiceList},
	"GET /api/billing/invoices/preview": {summary: "work out a cycle's invoice without keeping it (licence)", params: one(qreq("contract", "string", ""), atDoc), resp: sObj(map[string]any{"invoice": sAny(""), "points": sArr(sAny(""), "the measurements it rests on")})},
	"GET /api/billing/invoice":          {summary: "one kept invoice (licence)", params: one(qreq("number", "string", "invoice number"), qenum("format", "default json", false, "json", "csv")), resp: sRef("InvoiceRecord")},
	"POST /api/billing/invoices/freeze": {summary: "freeze a cycle's invoice (administrator, licence)", body: sRef("FreezeRequest"), resp: sRef("InvoiceRecord")},
	"POST /api/billing/invoices/void":   {summary: "void a kept invoice (administrator, licence)", body: sRef("VoidRequest"), resp: okResp},
	"GET /api/billing/verify":           {summary: "check the kept invoices against their checksums (administrator)", resp: sObj(map[string]any{"ok": sBool(""), "problems": sArr(sStr(""), "")})},
	"GET /api/billing/audit":            {summary: "the book's audit log, newest first (administrator)", params: one(qp("object", "string", "one object's entries"), qp("limit", "integer", "entries")), resp: sArr(sRef("AuditEntry"), "")},
	"GET /api/cost/book":                {summary: "suppliers, links and cost contracts (administrator, licence)", resp: sObj(map[string]any{"customers": sArr(sRef("Customer"), "the suppliers"), "contracts": sArr(sRef("Contract"), ""), "links": sArr(sRef("Link"), ""), "recon": sArr(sRef("Recon"), "")})},
	"POST /api/cost/suppliers":          {summary: "add or change a supplier (administrator, licence)", body: sRef("Customer"), resp: okResp},
	"POST /api/cost/contracts":          {summary: "add or change a cost contract; its objects are links (administrator, licence)", body: sRef("Contract"), resp: okResp},
	"POST /api/cost/links":              {summary: "add or change a link: an interface whose traffic is bought (administrator, licence)", body: sRef("Link"), resp: okResp},
	"DELETE /api/cost/links":            {summary: "remove a link no contract bills (administrator, licence)", params: one(qreq("name", "string", "")), resp: okResp},
	"POST /api/cost/recon":              {summary: "record what a supplier billed for a cycle (administrator, licence)", body: sRef("Recon"), resp: okResp},
	"GET /api/cost/invoices":            {summary: "the kept cost statements (administrator, licence)", params: one(qp("contract", "string", "one contract's; default all")), resp: invoiceList},
	"GET /api/cost/invoices/preview":    {summary: "work out a cycle's cost without keeping it (administrator, licence)", params: one(qreq("contract", "string", ""), atDoc), resp: sObj(map[string]any{"invoice": sAny(""), "points": sArr(sAny(""), "")})},
	"GET /api/cost/invoice":             {summary: "one kept cost statement (administrator, licence)", params: one(qreq("number", "string", ""), qenum("format", "default json", false, "json", "csv")), resp: sRef("InvoiceRecord")},
	"POST /api/cost/invoices/freeze":    {summary: "freeze a cycle's cost statement (administrator, licence)", body: sRef("FreezeRequest"), resp: sRef("InvoiceRecord")},
	"POST /api/cost/invoices/void":      {summary: "void a kept cost statement (administrator, licence)", body: sRef("VoidRequest"), resp: okResp},
	"GET /api/cost/verify":              {summary: "check the kept cost statements (administrator)", resp: sObj(map[string]any{"ok": sBool(""), "problems": sArr(sStr(""), "")})},
	"GET /api/cost/audit":               {summary: "the cost book's audit log (administrator)", params: one(qp("object", "string", ""), qp("limit", "integer", "")), resp: sArr(sRef("AuditEntry"), "")},
	"GET /api/cost/margin":              {summary: "revenue against cost per customer for the cycle containing a day (administrator, licence)", params: one(atDoc), resp: sAny("customers with revenue, shared cost and margin")},
	"GET /api/statements":               {summary: "the frozen monthly statements (licence)", resp: sObj(map[string]any{"statements": sArr(sAny(""), "")})},
	"GET /api/statements/file":          {summary: "one frozen statement (licence)", params: one(qreq("month", "string", "YYYY-MM"), qreq("file", "string", "the statement's .json file name"), qenum("format", "default json", false, "json", "csv")), resp: sAny("the statement")},
	"GET /api/statements/verify":        {summary: "check the frozen statements against their checksums (licence)", resp: sObj(map[string]any{"statements": sArr(sAny(""), ""), "checked": sInt(""), "changed": sArr(sStr(""), "")})},
	"POST /api/statements":              {summary: "freeze a finished month's statements now (administrator, licence)", params: one(qreq("month", "string", "YYYY-MM"), qp("tz", "integer", "the zone, minutes east of UTC")), resp: sObj(map[string]any{"month": sStr(""), "frozen": sArr(sStr(""), "")})},
	"GET /api/readonly":                 {summary: "the read-only customer accounts (administrator)", resp: sObj(map[string]any{"accounts": sArr(sAny(""), ""), "registered": sBool(""), "per_minute": sInt("query rate limit")})},
	"POST /api/readonly":                {summary: "add a read-only account bound to an object (administrator, licence)", body: roBodyDoc, resp: sObj(map[string]any{"user": sStr(""), "kind": sStr(""), "object": sStr("")})},
	"POST /api/readonly/update":         {summary: "change a read-only account's object or disable it (administrator)", body: roBodyDoc},
	"POST /api/readonly/password":       {summary: "set a read-only account's password (administrator)", body: roBodyDoc},
	"DELETE /api/readonly":              {summary: "delete a read-only account (administrator)", params: one(qreq("user", "string", ""))},

	// the scheduled report by email
	"GET /api/report/mail":       {summary: "the scheduled report settings and the sending so far (administrator, licence)", resp: sObj(map[string]any{"config": sAny("enabled, period, hour, to"), "state": sAny("sent_period, sent_from, last_sent, last_error, last_error_at"), "periods": sArr(sStr(""), ""), "mail_set": sBool("a mail server is set for the traffic alerts"), "alert_to": sArr(sStr(""), "")})},
	"POST /api/report/mail":      {summary: "replace the scheduled report settings (administrator, licence)", body: sObj(map[string]any{"enabled": sBool(""), "period": sStr("day, week or month"), "hour": sInt("0 to 23, on the server's clock"), "to": sArr(sStr("email address; empty: the traffic alert recipients"), "")}, "period"), resp: sAny("as GET /api/report/mail")},
	"POST /api/report/mail/send": {summary: "send the report of the latest whole period now (administrator, licence)", resp: sObj(map[string]any{"sent": sBool(""), "period": sStr("")})},
}

// The utility paths outside /api/: served by this same program, so a
// client reading only this document should still learn they exist. They
// are not in apiRouteTable — that table is the API's. All four are public:
// a health probe, the one-click sign-in, the logo and the TLS certificate
// are handed to anyone who asks, the certificate because somebody who
// does not trust it yet cannot sign in to fetch it.
var utilityDocs = map[string]rdoc{
	"GET /healthz": {summary: "health probe: 200 while storage answers, 503 storage_unhealthy otherwise", public: true, resp: sObj(map[string]any{"status": sStr("ok"), "version": sStr("")})},
	"GET /auto":    {summary: "one-click sign-in with the one-time token printed for capture files; redirects to the page", public: true, params: one(qreq("t", "string", "the one-time token")), respType: "text/html"},
	"GET /logo":    {summary: "the installation's logo image", public: true, params: one(qenum("dark", "1 for the dark-theme variant of a generated logo", false, "1")), respType: "image/*"},
	"GET /tls.crt": {summary: "the self-signed TLS certificate the web UI is served with, for trust stores; 404 over plain HTTP", public: true, respType: "application/x-pem-file"},
}

// openapiSchemas are the shared schemas the routes refer to.
func openapiSchemas() map[string]any {
	return map[string]any{
		"Error": sObj(map[string]any{
			"error":   sStr("a short sentence for a person; for a validation failure, what was wrong"),
			"code":    sStr("stable machine-readable code, snake_case; programs branch on this"),
			"message": sStr("only where a handler adds detail of its own"),
			"kind":    sStr("only for 503 database: memory or storage"),
			"limit":   sInt("only for 413 too_big: the size limit in bytes"),
		}, "error", "code"),
		"Token":         sObj(map[string]any{"id": sStr(""), "name": sStr(""), "user": sStr(""), "scope": map[string]any{"type": "string", "enum": []string{"read", "write"}}, "created": sTime(""), "last_used": sTime(""), "expires_at": sTime("absent: no expiry")}),
		"Totals":        sObj(map[string]any{"bytes": sInt("IP bytes"), "wire": sInt("bytes on the wire"), "pkts": sInt(""), "flows": sInt(""), "hosts": sInt(""), "peers": sInt(""), "countries": sInt("")}),
		"TopRow":        sObj(map[string]any{"key": sStr(""), "key2": sStr(""), "key3": sStr(""), "extra": sStr(""), "bytes": sInt(""), "wire": sInt(""), "pkts": sInt(""), "flows": sInt(""), "peers": sInt(""), "internal": sInt("")}),
		"Series":        sObj(map[string]any{"step": sInt("seconds per point"), "times": sArr(sInt("unix ms"), ""), "names": sArr(sStr(""), ""), "values": sArr(sArr(map[string]any{"type": "number"}, ""), "one row per name"), "totals": sArr(sInt(""), ""), "distinct": sInt(""), "partial_from": sInt("")}),
		"SankeyLink":    sObj(map[string]any{"source": sStr("node in the left column"), "target": sStr("node in the right column"), "value": sInt("bytes on the wire")}, "source", "target", "value"),
		"Record":        sObj(map[string]any{"ts": sTime(""), "client": sStr(""), "server": sStr(""), "cport": sInt(""), "port": sInt(""), "proto": sInt(""), "app": sStr(""), "cc": sStr(""), "asn": sInt(""), "encap": sStr(""), "wire": sInt(""), "pkts": sInt(""), "exporter": sStr(""), "in_if": sInt(""), "out_if": sInt(""), "vlan": sInt("")}),
		"Finding":       sObj(map[string]any{"id": sInt(""), "kind": sStr(""), "sev": sInt(""), "src": sStr(""), "dst": sStr(""), "port": sInt(""), "first": sTime(""), "last": sTime(""), "hits": sInt(""), "ev": sAny("evidence"), "status": sStr("")}),
		"Interface":     sObj(map[string]any{"exporter": sStr(""), "ifindex": sInt(""), "speed": sInt("bits per second"), "counters": sBool("SNMP counters are read"), "in_wire": sInt(""), "out_wire": sInt(""), "peer": sStr("")}),
		"PurgeSize":     sObj(map[string]any{"files": sInt(""), "bytes": sInt(""), "rows": sInt("")}),
		"Customer":      sObj(map[string]any{"id": sStr(""), "name": sStr(""), "currency": sStr("ISO 4217"), "exponent": sInt("decimal places of the smallest unit"), "tax_rate": sStr("decimal fraction such as 0.06"), "tz_seconds": sInt("zone cycles are cut in, seconds east of UTC"), "note": sStr(""), "disabled": sBool("")}, "id", "name", "currency"),
		"Contract":      sObj(map[string]any{"id": sStr(""), "customer": sStr("customer or supplier id"), "name": sStr(""), "start": sStr("first day billed, YYYY-MM-DD"), "end": sStr("first day not billed"), "cycle_day": sInt("1 to 28"), "items": sArr(sObj(map[string]any{"id": sStr(""), "name": sStr(""), "objects": sArr(sStr("product lines, or links in a cost contract"), ""), "combine": map[string]any{"type": "string", "enum": []string{"pool", "separate"}}, "rule": sAny("the tariff: measure, percentile, direction, unit, tiers"), "prorate": sBool("")}), ""), "fees": sArr(sAny("fixed charge"), ""), "adjust": sArr(sAny("adjustment"), ""), "disabled": sBool("")}, "id", "customer", "start", "items"),
		"Link":          sObj(map[string]any{"name": sStr("letters, digits, space . _ -, up to 64"), "exporter": sStr("device address"), "ifindex": sInt("interface number"), "note": sStr("up to 500 characters")}, "name", "exporter", "ifindex"),
		"Recon":         sObj(map[string]any{"contract": sStr(""), "cycle": sStr("first day of the cycle, YYYY-MM-DD"), "amount": sInt("billed, in the smallest currency unit"), "figure": sStr("the measured figure on their bill"), "note": sStr("")}, "contract", "cycle", "amount"),
		"InvoiceRecord": sObj(map[string]any{"number": sStr(""), "version": sInt(""), "status": sStr("frozen or void"), "invoice": sAny("lines and totals"), "points": sArr(sAny(""), "the measurements")}),
		"FreezeRequest": sObj(map[string]any{"contract": sStr(""), "at": sStr("a day in the cycle, YYYY-MM-DD or unix ms"), "partial": sBool("freeze a cycle with gaps in its measurements"), "revise": sBool("make a new version of a frozen one"), "reason": sStr("required with revise")}, "contract"),
		"VoidRequest":   sObj(map[string]any{"number": sStr(""), "reason": sStr("")}, "number", "reason"),
		"AuditEntry":    sObj(map[string]any{"at": sTime(""), "actor": sStr(""), "from": sStr(""), "kind": sStr(""), "object": sStr(""), "action": sStr(""), "detail": sAny(""), "prev": sStr("hash of the entry before"), "hash": sStr("")}),
	}
}

func (d rdoc) operation(method, pat string) map[string]any {
	var params []map[string]any
	for _, seg := range strings.Split(strings.Trim(pat, "/"), "/") {
		if strings.HasPrefix(seg, "{") {
			params = append(params, map[string]any{"name": strings.Trim(seg, "{}"), "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
		}
	}
	for _, p := range d.params {
		sch := map[string]any{"type": p.typ}
		if len(p.enum) > 0 {
			sch["enum"] = p.enum
		}
		m := map[string]any{"name": p.name, "in": p.in, "schema": sch}
		if p.desc != "" {
			m["description"] = p.desc
		}
		if p.required {
			m["required"] = true
		}
		params = append(params, m)
	}
	errRef := func(desc string) map[string]any {
		return map[string]any{"description": desc, "content": map[string]any{"application/json": map[string]any{"schema": sRef("Error")}}}
	}
	ok := map[string]any{"description": "ok"}
	switch {
	case d.respType != "":
		ok["content"] = map[string]any{d.respType: map[string]any{}}
	case d.resp != nil:
		ok["content"] = map[string]any{"application/json": map[string]any{"schema": d.resp}}
	default:
		ok["content"] = map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object"}}}
	}
	resp := map[string]any{
		"200": ok,
		"400": errRef("the request is wrong: a missing or malformed parameter or body (bad_request and specific codes)"),
		"404": errRef("not found"),
		"405": errRef("wrong method; the Allow header names the right ones"),
		"500": errRef("the server failed (internal, file)"),
		"503": errRef("the database could not answer (database, with kind)"),
	}
	if !d.public {
		resp["401"] = errRef("not signed in, or the token is invalid or expired (login, token_invalid, token_expired)")
		resp["403"] = errRef("not allowed: token_scope, not_admin, session_required, not_registered, readonly_scope, cross_origin")
	}
	op := map[string]any{"summary": d.summary, "operationId": operationID(method, pat), "responses": resp}
	if len(params) > 0 {
		op["parameters"] = params
	}
	switch {
	case d.body != nil:
		op["requestBody"] = map[string]any{"required": method != "DELETE", "content": map[string]any{"application/json": map[string]any{"schema": d.body}}}
		resp["413"] = errRef("the body is over its size limit (too_big)")
	case d.rawBody != "":
		op["requestBody"] = map[string]any{"required": true, "content": map[string]any{d.rawBody: map[string]any{"schema": map[string]any{"type": "string", "format": "binary"}}}}
		resp["413"] = errRef("the upload is over its size limit (too_big, file_limit)")
	case method == "POST" || method == "DELETE":
		op["requestBody"] = map[string]any{"required": false, "description": "no body is read", "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object", "maxProperties": 0}}}}
	}
	if d.public {
		op["security"] = []map[string][]string{}
	} else {
		op["security"] = []map[string][]string{{"bearerAuth": {}}, {"cookieAuth": {}}, {"basicAuth": {}}}
	}
	return op
}

// operationID is a stable name for a route: get_api_billing_invoices.
func operationID(method, pat string) string {
	r := strings.NewReplacer("/", "_", "{", "", "}", "", ".", "_", "-", "_")
	return strings.ToLower(method) + strings.TrimRight(r.Replace(pat), "_")
}

// openapi serves the document.
func (s *Server) openapi(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, openapiDoc())
}

func openapiDoc() map[string]any {
	paths := map[string]map[string]any{}
	add := func(key string, d rdoc) {
		method, pat, _ := strings.Cut(key, " ")
		m := paths[pat]
		if m == nil {
			m = map[string]any{}
			paths[pat] = m
		}
		m[strings.ToLower(method)] = d.operation(method, pat)
	}
	for _, rt := range apiRouteTable {
		key := rt.method + " " + rt.pat
		d, ok := apiDocs[key]
		if !ok {
			d = rdoc{summary: key} // the test refuses a route without an entry
		}
		add(key, d)
	}
	for k, d := range utilityDocs {
		add(k, d)
	}
	return map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":   "traffic66 API",
			"version": apiVersion,
			"description": "Every /api route also answers under /api/v1/…; every /api response carries an API-Version header. " +
				"Errors are JSON {\"error\": sentence, \"code\": code} — a short sentence for a person, a stable snake_case code for a program: " +
				"400 for a wrong request (with what was wrong), 401 not signed in or token invalid/expired, 403 not allowed, 404, 405 with an Allow header, " +
				"409 unavailable on this installation, 413 too_big, 429 rate limited, 500 internal, 502 upstream, 503 database. " +
				"Routes need a session cookie, HTTP Basic credentials or a scoped API token (Authorization: Bearer t66_…; read tokens may only GET; " +
				"tokens may carry an expiry and cannot manage tokens). Routes with security: [] are public.",
		},
		"servers": []map[string]any{{"url": "/", "description": "this installation; every /api/… path also answers as /api/v1/…"}},
		"paths":   paths,
		"components": map[string]any{
			"schemas": openapiSchemas(),
			"securitySchemes": map[string]any{
				"bearerAuth": map[string]any{"type": "http", "scheme": "bearer", "description": "API token from the account page or `traffic66 gen-token`"},
				"cookieAuth": map[string]any{"type": "apiKey", "in": "cookie", "name": cookieName},
				"basicAuth":  map[string]any{"type": "http", "scheme": "basic"},
			},
		},
	}
}
