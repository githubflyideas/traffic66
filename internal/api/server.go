// Package api serves the JSON API and the embedded web UI.
package api

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/githubflyideas/traffic66/internal/snmp"
	"github.com/githubflyideas/traffic66/internal/tlscert"

	"github.com/githubflyideas/traffic66/internal/auth"
	"github.com/githubflyideas/traffic66/internal/billing"
	"github.com/githubflyideas/traffic66/internal/collector"
	"github.com/githubflyideas/traffic66/internal/detect"
	"github.com/githubflyideas/traffic66/internal/dnsres"
	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/license"
	"github.com/githubflyideas/traffic66/internal/notify"
	"github.com/githubflyideas/traffic66/internal/pipeline"
	"github.com/githubflyideas/traffic66/internal/sandbox"
	"github.com/githubflyideas/traffic66/internal/store"
	"github.com/githubflyideas/traffic66/internal/web"
)

// extRoutes add routes from parts that are compiled in separately.
var extRoutes []func(s *Server, mux *http.ServeMux, api, adminAPI func(string, http.HandlerFunc))

// Server wires the API together.
type Server struct {
	// setMu makes each change of a settings file one step: write the file
	// and apply it. Two at once could otherwise write in one order and
	// apply in the other, and after a restart the file says something the
	// running program never did. geoMu does the same for the address
	// databases, whose update downloads first and should not hold up the
	// other settings meanwhile.
	setMu, geoMu sync.Mutex
	// repMu guards the scheduled report's settings and what it has sent
	// (reportmail.go); repMem holds them when there is no data directory.
	repMu  sync.Mutex
	repMem *reportMailFile

	Store   *store.Store
	Pipe    *pipeline.Pipeline
	Col     *collector.Collector
	Inv     *enrich.Inventory
	Cust    *billing.Book // customers, contracts and kept invoices; nil without a data directory
	Cost    *billing.Book // suppliers, links and their contracts, with the cost statements kept
	ASN     *enrich.ASNDB
	Thr     *enrich.Threats
	DNS     *dnsres.Resolver
	Det     *detect.Detector
	Notify  *notify.Notifier // the traffic alerts sent by email and webhook; nil: none
	SB      *sandbox.Sandbox // offline analysis of capture files
	Offline bool             // started on capture files (traffic66 file.pcap): no live data
	License *license.Checker // trial or licence state for the page footer
	// AutoLogin is a one-time token: /auto?t=<it> signs the browser in once.
	AutoLogin string
	Static    fs.FS
	Version   string
	BuildKind string // "official" for what we release, "community" otherwise
	// Cert describes the certificate the web UI is served with, nil over
	// plain HTTP. The settings page shows its fingerprint so somebody can
	// check the one their browser warned about.
	Cert *tlscert.Info
	SSL  *tlscert.Manager
	// PublicURL is the address the browser uses (-public-url), when it is
	// set: behind a reverse proxy, the origin of a change must be it.
	PublicURL *url.URL
	// TrustedProxies are the reverse proxies whose X-Forwarded-For is
	// believed when naming the client a request came from
	// (-trusted-proxies). The zero value trusts nobody.
	TrustedProxies TrustedProxies
	Demo           bool
	Users          map[string]string          // fixed passwords (tests)
	Check          func(user, pw string) bool // login check; replaces Users when set
	Exists         func(user string) bool     // whether a user still exists; signed-in sessions of deleted users end
	LocalTok       string                     // token for the TUI on this machine
	// Accounts is the password file: changing passwords and managing users
	// from the web UI. Nil in tests and when it does not apply.
	Accounts *auth.FileChecker
	Capture  func() []CaptureInfo
	SNMP     func() []snmp.Status
	// CheckGated is Check that says busy instead of waiting long when the
	// program is already hashing as many passwords as it allows; optional.
	CheckGated func(user, password string) (ok, busy bool)
	Guard      *store.DiskGuard // keeps free space on the data disk; may be nil
	Started    time.Time
	DataDir    string
	// Listen is the UDP collectors, for the first-run guide on Overview.
	Listen []ListenInfo

	mu       sync.Mutex
	sessions map[string]session
	// admission places for the pages that read the database (admit.go)
	admitOnce sync.Once
	admitCh   chan struct{}
	// the traffic limits' status is kept for half a minute, and one
	// trial of a limit runs at a time
	watchMu    sync.Mutex
	watchCache map[string]watchCached
	watchBusy  atomic.Bool
	fails      failLimiter
	rates      rates
	src        srcRates
	// acctMu serialises changes to the account file, so the user limit
	// is checked against the same file the write then lands in.
	acctMu sync.Mutex
	// the API tokens (tokens.json), re-read when the file changes
	tokMu     sync.Mutex
	toks      []auth.Token
	tokStamp  string
	tokLoaded bool
	// the read-only accounts' roles (readonly.json), kept the same way,
	// and their query rate limit
	roMu sync.Mutex
	roSt roStore
	roRL roRate
}

type session struct {
	user string
	exp  time.Time
	// mustChange: signed in with the default password; only changing it
	// is allowed until then
	mustChange bool
	// dir: signed in from the directory, not from the password file;
	// dirAdmin: as one of its administrators (see directory.go)
	dir, dirAdmin bool
}

type ctxKey struct{}

// audit records a security event in the server log: sign-ins, sign-outs
// and everything that happens to accounts. It is the record an operator
// answers "who did that?" from, so it names the user and, for sign-ins,
// the address — never a password or a token.
func (s *Server) audit(format string, args ...any) {
	log.Printf("audit: "+format, args...)
}

// userOf returns the signed-in user of a request ("" for the TUI token).
func userOf(r *http.Request) string {
	u, _ := r.Context().Value(ctxKey{}).(string)
	return u
}

// localKey marks a request that arrived on this machine's own token
// rather than as a signed-in user: the TUI, and the subcommands that
// read the data directory. It is a key of its own rather than a reserved
// user name, so no account can be named to impersonate it.
type localKey struct{}

// local reports whether the request carries this machine's token.
func local(r *http.Request) bool {
	v, _ := r.Context().Value(localKey{}).(bool)
	return v
}

// allowedBeforeChange are the calls a session that must change its
// password may make.
var allowedBeforeChange = map[string]bool{"/api/me": true, "/api/password": true, "/api/status": true}

// CaptureInfo describes a local capture interface.
type CaptureInfo struct {
	Iface   string `json:"iface"`
	Method  string `json:"method"`
	Packets uint64 `json:"packets"`
	Dropped uint64 `json:"dropped"`
	Flows   int    `json:"active_flows"`
	Err     string `json:"error,omitempty"`
}

const cookieName = "t66s"

// apiVersion is the version of the HTTP API — the family's "API rules
// v1", the same rules fogping, pingping, vrf-ping and vyos-sflow follow:
// every /api answer carries it in the API-Version header, the current
// version also answers under /api/v1/, errors are one JSON shape —
// {"error", "code"}: a sentence for a person, a stable code for a
// program — a wrong method is a 405 that says what is allowed, and
// programs authenticate with scoped tokens, not a browser session.
const apiVersion = "1"

// Handler returns the HTTP handler.
func (s *Server) Handler() http.Handler {
	if s.DataDir != "" {
		s.fails.keep(filepath.Join(s.DataDir, "signins.json"))
	}
	s.sessions = map[string]session{}
	if s.Started.IsZero() {
		s.Started = time.Now()
	}
	go s.sampleRates()
	go s.statementLoop()
	mux := http.NewServeMux()
	mux.Handle("POST /api/login", s.sameOriginOnly(s.login))
	mux.Handle("POST /api/logout", s.sameOriginOnly(s.logout))
	mux.HandleFunc("GET /auto", s.autoLogin)
	mux.HandleFunc("GET /logo", s.logo)
	mux.HandleFunc("GET /api/loginhint", s.loginHint)
	mux.HandleFunc("GET /tls.crt", s.certDownload)
	mux.HandleFunc("GET /healthz", s.healthz)
	// Any other method on these paths is an API-shaped refusal, not the
	// static server's plain-text 404: the mux would otherwise hand the
	// path to the "/" file handler, which knows nothing about it.
	mux.HandleFunc("/healthz", s.methodNotAllowedGET)
	mux.HandleFunc("/auto", s.methodNotAllowedGET)
	mux.HandleFunc("/logo", s.methodNotAllowedGET)
	mux.HandleFunc("/tls.crt", s.methodNotAllowedGET)
	api := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.auth(h)) }
	// adminAPI is api plus the administrator check. The permission belongs
	// in this table rather than inside each handler: a new route's gate is
	// then a decision someone makes while writing the route down, instead
	// of one they can forget to make at all.
	adminAPI := func(pattern string, h http.HandlerFunc) { api(pattern, s.adminOnly(h)) }
	setting := func(mu *sync.Mutex, h http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			defer mu.Unlock()
			h(w, r)
		}
	}
	api("GET /api/status", s.status)
	api("GET /metrics", s.metrics)
	api("GET /api/manual", s.manual)
	api("GET /api/manual/images/{name}", s.manualImage)
	api("GET /api/me", s.me)
	api("POST /api/password", s.changePassword)
	api("GET /api/users", s.listUsers)
	api("POST /api/users", s.putUser)
	api("DELETE /api/users", s.deleteUser)
	adminAPI("GET /api/tokens", s.listTokens)
	adminAPI("POST /api/tokens", s.createToken)
	adminAPI("DELETE /api/tokens", s.deleteToken)
	// The API description is public: a program deciding whether it can
	// talk to this server has nothing to sign in with yet. It is in
	// apiRouteTable like every other route, so the table test still
	// guards it; only the sign-in wrapper is skipped.
	mux.HandleFunc("GET /api/openapi.json", s.openapi)
	api("GET /api/overview", s.data((*Server).overview))
	api("GET /api/topn", s.data((*Server).topn))
	api("GET /api/sankey", s.data((*Server).sankey))
	api("GET /api/series", s.data((*Server).series))
	api("GET /api/records", s.data((*Server).records))
	api("GET /api/threats", s.data((*Server).threats))
	api("GET /api/rings", s.data((*Server).rings))
	api("GET /api/geolines", s.data((*Server).geoLines))
	api("GET /api/report", s.data((*Server).report))
	api("GET /api/export/rollups", s.admit(s.exportRollups))
	api("GET /api/ifaces", s.ifaces)
	api("GET /api/recon", s.paidOnly("recon", s.recon))
	api("GET /api/sources", s.sources)
	adminAPI("POST /api/sources/block", s.postBlock)
	adminAPI("DELETE /api/sources/block", s.deleteBlock)
	api("POST /api/resolve", s.resolve)
	api("GET /api/inventory", s.paidOnly("inventory", s.getInventory))
	adminAPI("POST /api/inventory", s.paidOnly("inventory", s.putInventory))
	adminAPI("POST /api/iface", s.paidOnly("inventory", s.putIface))
	api("GET /api/racks", s.getRacks)
	api("GET /api/threats/lists", s.getThreatLists)
	adminAPI("POST /api/threats/lists", setting(&s.setMu, s.putThreatList))
	adminAPI("POST /api/threats/trusted", setting(&s.setMu, s.putTrusted))
	adminAPI("POST /api/threats/retro", s.paidOnly("retro", s.retroSearch))
	api("GET /api/geopolicy", s.getGeoPolicy)
	adminAPI("POST /api/geopolicy", s.paidOnly("geopolicy", setting(&s.setMu, s.putGeoPolicy)))
	adminAPI("DELETE /api/threats/lists", setting(&s.setMu, s.deleteThreatList))
	adminAPI("POST /api/racks/device", s.paidOnly("inventory", s.putRackDevice))
	adminAPI("POST /api/racks/iface", s.paidOnly("inventory", s.putRackIface))
	api("GET /api/findings", s.paidOnly("findings", s.data((*Server).findings)))
	api("POST /api/findings", s.paidOnly("findings", s.data((*Server).setFindings)))
	api("GET /api/watches", s.paidOnly("findings", s.watches))
	api("POST /api/watches/test", s.paidOnly("findings", s.watchTest))
	api("GET /api/watches/suggest", s.paidOnly("findings", s.watchSuggest))
	adminAPI("GET /api/notify", s.paidOnly("findings", s.getNotify))
	adminAPI("POST /api/notify", s.paidOnly("findings", setting(&s.setMu, s.putNotify)))
	adminAPI("POST /api/notify/test", s.paidOnly("findings", s.testNotify))
	adminAPI("GET /api/report/mail", s.paidOnly("findings", s.getReportMail))
	adminAPI("POST /api/report/mail", s.paidOnly("findings", setting(&s.setMu, s.putReportMail)))
	adminAPI("POST /api/report/mail/send", s.paidOnly("findings", s.sendReportNow))
	api("GET /api/cleanup", s.getCleanup)
	adminAPI("POST /api/cleanup", s.postCleanup)
	adminAPI("POST /api/cleanup/exporter", s.postPurgeExporter)
	adminAPI("POST /api/cleanup/billing", s.postPurgeBilling)
	api("GET /api/sandbox", s.getSandbox)
	api("POST /api/sandbox/files", s.putSandboxFile)
	adminAPI("DELETE /api/sandbox/files", s.deleteSandbox)
	api("POST /api/sandbox/active", s.putSandboxActive)
	adminAPI("POST /api/license", setting(&s.setMu, s.putLicense))
	adminAPI("GET /api/ssl", s.getSSL)
	adminAPI("POST /api/ssl", setting(&s.setMu, s.postSSL))
	adminAPI("GET /api/ssl/cert", s.getSSLCert)
	adminAPI("POST /api/logo", setting(&s.setMu, s.putLogo))
	adminAPI("DELETE /api/logo", setting(&s.setMu, s.deleteLogo))
	api("GET /api/geo", s.getGeo)
	adminAPI("POST /api/geo", setting(&s.geoMu, s.putGeo))
	adminAPI("DELETE /api/geo", setting(&s.geoMu, s.deleteGeo))
	adminAPI("POST /api/geo/dbip", setting(&s.geoMu, s.updateDBIP))
	api("GET /api/billing", s.admit(s.billing))
	api("GET /api/billing/overview", s.admit(s.billingOverviewPage))
	api("GET /api/billing/lookup", s.billingLookup)
	api("GET /api/billing/export", s.admit(s.billingExport))
	api("GET /api/billing/book", s.custAPI().on(s.custAPI().custBook))
	adminAPI("POST /api/billing/customers", s.custAPI().on(setting(&s.setMu, s.custAPI().custPutCustomer)))
	adminAPI("POST /api/billing/contracts", s.custAPI().on(setting(&s.setMu, s.custAPI().custPutContract)))
	api("GET /api/billing/invoices", s.custAPI().on(s.custAPI().custInvoices))
	api("GET /api/billing/invoices/preview", s.custAPI().on(s.custAPI().custPreview))
	api("GET /api/billing/invoice", s.custAPI().on(s.custAPI().custInvoice))
	adminAPI("POST /api/billing/invoices/freeze", s.custAPI().on(setting(&s.setMu, s.custAPI().custFreeze)))
	adminAPI("POST /api/billing/invoices/void", s.custAPI().on(setting(&s.setMu, s.custAPI().custVoid)))
	adminAPI("GET /api/billing/verify", s.custAPI().on(s.custAPI().custVerify))
	adminAPI("GET /api/billing/audit", s.custAPI().on(s.custAPI().custAudit))
	adminAPI("GET /api/cost/book", s.costOn(s.costAPI().custBook))
	adminAPI("POST /api/cost/suppliers", s.costOn(setting(&s.setMu, s.costAPI().custPutCustomer)))
	adminAPI("POST /api/cost/contracts", s.costOn(setting(&s.setMu, s.costAPI().custPutContract)))
	adminAPI("POST /api/cost/links", s.costOn(setting(&s.setMu, s.costPutLink)))
	adminAPI("DELETE /api/cost/links", s.costOn(setting(&s.setMu, s.costDeleteLink)))
	adminAPI("POST /api/cost/recon", s.costOn(setting(&s.setMu, s.costPutRecon)))
	adminAPI("GET /api/cost/invoices", s.costOn(s.costAPI().custInvoices))
	adminAPI("GET /api/cost/invoices/preview", s.costOn(s.costAPI().custPreview))
	adminAPI("GET /api/cost/invoice", s.costOn(s.costAPI().custInvoice))
	adminAPI("POST /api/cost/invoices/freeze", s.costOn(setting(&s.setMu, s.costAPI().custFreeze)))
	adminAPI("POST /api/cost/invoices/void", s.costOn(setting(&s.setMu, s.costAPI().custVoid)))
	adminAPI("GET /api/cost/verify", s.costOn(s.costAPI().custVerify))
	adminAPI("GET /api/cost/audit", s.costOn(s.costAPI().custAudit))
	adminAPI("GET /api/cost/margin", s.costOn(s.margin))
	api("GET /api/statements", s.paidOnly("statements", s.getStatements))
	api("GET /api/statements/file", s.paidOnly("statements", s.getStatementFile))
	api("GET /api/statements/verify", s.paidOnly("statements", s.verifyStatements))
	adminAPI("POST /api/statements", s.paidOnly("statements", s.postStatement))
	adminAPI("GET /api/readonly", s.listReadonly)
	adminAPI("POST /api/readonly", s.createReadonly)
	adminAPI("POST /api/readonly/update", s.updateReadonly)
	adminAPI("POST /api/readonly/password", s.resetReadonlyPassword)
	adminAPI("DELETE /api/readonly", s.deleteReadonly)
	for _, f := range extRoutes {
		f(s, mux, api, adminAPI)
	}
	// What the mux would otherwise send to the static files: an API path
	// with the wrong method, or one that does not exist. Both are API
	// answers, in the API's shape.
	mux.HandleFunc("/api/", s.apiFallback)
	mux.HandleFunc("/metrics", s.apiFallback)
	static := http.FileServer(http.FS(s.Static))
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", web.CSP)
		w.Header().Set("X-Frame-Options", "DENY") // browsers that predate frame-ancestors
		// no-cache on every file: after an upgrade the browser must not keep
		// the old app.js or app.css (the embedded files carry no date to
		// revalidate against, so a cached copy could outlive the program)
		w.Header().Set("Cache-Control", "no-cache")
		// The pages and their files are only read. Anything else, and a
		// path no file answers, is refused in the API's shape rather
		// than with the file server's plain-text page (or a directory
		// listing).
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			utilHeaders(w)
			w.Header().Set("Allow", "GET, HEAD")
			writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
		if !s.staticExists(r.URL.Path) {
			utilHeaders(w)
			writeErr(w, http.StatusNotFound, "not_found", nil)
			return
		}
		if (r.URL.Path == "/" || r.URL.Path == "/index.html") && s.serveBrandedIndex(w, r) {
			return
		}
		static.ServeHTTP(w, r)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Served over TLS with a trusted certificate, the address is
		// pinned to TLS for a day: a browser that has seen it is told not
		// to come back over plain HTTP. (Through a proxy the forwarded
		// scheme counts, the same signal the session cookie's Secure
		// flag follows; see ViaHTTPS.) A day, not a year: HTTPS can be
		// switched off in the settings page, and a long pin would then
		// keep every browser that saw it out. A self-signed certificate
		// is not pinned at all — it is the switchable default, not a
		// commitment.
		if s.ViaHTTPS(r) && !s.selfSigned() {
			w.Header().Set("Strict-Transport-Security", "max-age=86400")
		}
		// Every answer, the API's JSON and /metrics included, is to be
		// taken as the type it says it is.
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if strings.HasPrefix(r.URL.Path, "/api/") || r.URL.Path == "/metrics" {
			w.Header().Set("API-Version", apiVersion)
			// The mux would answer an unclean API path (/api/../x,
			// /api//status) with a redirect and an HTML page. An API
			// address is used as written, so it is simply not found.
			if !cleanPath(r.URL.Path) {
				writeErr(w, http.StatusNotFound, "not_found", nil)
				return
			}
			// /api/v1/… names the version in the address; it is the same
			// API, so the prefix is rewritten away and the table above
			// answers. The unprefixed address stays the current version.
			if strings.HasPrefix(r.URL.Path, "/api/v1/") {
				r = r.Clone(r.Context())
				r.URL.Path = "/api/" + strings.TrimPrefix(r.URL.Path, "/api/v1/")
			}
		}
		mux.ServeHTTP(w, r)
	})
}

// cleanPath reports whether p is already in the form the mux would
// redirect to: no empty, "." or ".." segments (a trailing slash is kept).
func cleanPath(p string) bool {
	c := path.Clean(p)
	if strings.HasSuffix(p, "/") && c != "/" {
		c += "/"
	}
	return c == p
}

// staticExists reports whether a GET of p is answered by a page or a file
// of the web UI: a file, or a directory with an index.html.
func (s *Server) staticExists(p string) bool {
	name := strings.TrimPrefix(path.Clean("/"+p), "/")
	if name == "" {
		return true
	}
	if s.Static == nil {
		return false
	}
	fi, err := fs.Stat(s.Static, name)
	if err != nil {
		return false
	}
	if fi.IsDir() {
		_, err = fs.Stat(s.Static, name+"/index.html")
		return err == nil
	}
	return true
}

// apiRouteTable is the route table once more, as path templates, for the
// one job the mux cannot do itself: telling a caller who used the wrong
// method on a real path apart from one who asked for a path that does
// not exist. Keep it in step with Handler().
var apiRouteTable = []struct{ method, pat string }{
	{"POST", "/api/login"}, {"POST", "/api/logout"}, {"GET", "/api/loginhint"},
	{"GET", "/api/status"}, {"GET", "/metrics"}, {"GET", "/api/manual"},
	{"GET", "/api/manual/images/{name}"}, {"GET", "/api/me"}, {"POST", "/api/password"},
	{"GET", "/api/users"}, {"POST", "/api/users"}, {"DELETE", "/api/users"},
	{"GET", "/api/tokens"}, {"POST", "/api/tokens"}, {"DELETE", "/api/tokens"},
	{"GET", "/api/openapi.json"},
	{"GET", "/api/overview"}, {"GET", "/api/topn"}, {"GET", "/api/sankey"},
	{"GET", "/api/series"}, {"GET", "/api/records"}, {"GET", "/api/threats"},
	{"GET", "/api/rings"}, {"GET", "/api/geolines"}, {"GET", "/api/report"},
	{"GET", "/api/export/rollups"}, {"GET", "/api/ifaces"}, {"GET", "/api/recon"},
	{"GET", "/api/sources"}, {"POST", "/api/sources/block"}, {"DELETE", "/api/sources/block"},
	{"POST", "/api/resolve"}, {"GET", "/api/inventory"}, {"POST", "/api/inventory"},
	{"POST", "/api/iface"}, {"GET", "/api/racks"}, {"GET", "/api/threats/lists"}, {"POST", "/api/threats/lists"},
	{"POST", "/api/threats/trusted"}, {"POST", "/api/threats/retro"},
	{"GET", "/api/geopolicy"}, {"POST", "/api/geopolicy"},
	{"DELETE", "/api/threats/lists"}, {"POST", "/api/racks/device"}, {"POST", "/api/racks/iface"},
	{"GET", "/api/findings"}, {"POST", "/api/findings"},
	{"GET", "/api/watches"}, {"POST", "/api/watches/test"}, {"GET", "/api/watches/suggest"},
	{"GET", "/api/notify"}, {"POST", "/api/notify"}, {"POST", "/api/notify/test"},
	{"GET", "/api/report/mail"}, {"POST", "/api/report/mail"}, {"POST", "/api/report/mail/send"}, {"GET", "/api/cleanup"},
	{"POST", "/api/cleanup"}, {"POST", "/api/cleanup/exporter"}, {"POST", "/api/cleanup/billing"}, {"GET", "/api/sandbox"},
	{"POST", "/api/sandbox/files"}, {"DELETE", "/api/sandbox/files"}, {"POST", "/api/sandbox/active"},
	{"POST", "/api/license"}, {"POST", "/api/logo"}, {"DELETE", "/api/logo"},
	{"GET", "/api/ssl"}, {"POST", "/api/ssl"}, {"GET", "/api/ssl/cert"},
	{"GET", "/api/geo"}, {"POST", "/api/geo"}, {"DELETE", "/api/geo"}, {"POST", "/api/geo/dbip"},
	{"GET", "/api/billing"}, {"GET", "/api/billing/overview"}, {"GET", "/api/billing/lookup"}, {"GET", "/api/billing/export"},
	{"GET", "/api/billing/book"}, {"POST", "/api/billing/customers"}, {"POST", "/api/billing/contracts"},
	{"GET", "/api/billing/invoices"}, {"GET", "/api/billing/invoices/preview"}, {"GET", "/api/billing/invoice"},
	{"POST", "/api/billing/invoices/freeze"}, {"POST", "/api/billing/invoices/void"},
	{"GET", "/api/billing/verify"}, {"GET", "/api/billing/audit"},
	{"GET", "/api/cost/book"}, {"POST", "/api/cost/suppliers"}, {"POST", "/api/cost/contracts"},
	{"POST", "/api/cost/links"}, {"DELETE", "/api/cost/links"}, {"POST", "/api/cost/recon"},
	{"GET", "/api/cost/invoices"}, {"GET", "/api/cost/invoices/preview"}, {"GET", "/api/cost/invoice"},
	{"POST", "/api/cost/invoices/freeze"}, {"POST", "/api/cost/invoices/void"},
	{"GET", "/api/cost/verify"}, {"GET", "/api/cost/audit"}, {"GET", "/api/cost/margin"},
	{"GET", "/api/statements"}, {"GET", "/api/statements/file"}, {"GET", "/api/statements/verify"}, {"POST", "/api/statements"},
	{"GET", "/api/readonly"}, {"POST", "/api/readonly"}, {"POST", "/api/readonly/update"},
	{"POST", "/api/readonly/password"}, {"DELETE", "/api/readonly"},
}

// matchTemplate reports whether path fits a route template; a {name}
// segment stands for any one segment.
func matchTemplate(pat, path string) bool {
	p, q := strings.Split(pat, "/"), strings.Split(path, "/")
	if len(p) != len(q) {
		return false
	}
	for i := range p {
		if strings.HasPrefix(p[i], "{") {
			if q[i] == "" {
				return false
			}
			continue
		}
		if p[i] != q[i] {
			return false
		}
	}
	return true
}

// apiFallback answers the API requests no route took: a real path with
// the wrong method (405, naming what is allowed) or a path that does not
// exist (404) — both as JSON with a stable code, never the static
// server's plain-text page.
func (s *Server) apiFallback(w http.ResponseWriter, r *http.Request) {
	var allow []string
	for _, rt := range apiRouteTable {
		if rt.method != r.Method && !(r.Method == http.MethodHead && rt.method == http.MethodGet) &&
			matchTemplate(rt.pat, r.URL.Path) && !slices.Contains(allow, rt.method) {
			allow = append(allow, rt.method)
		}
	}
	if len(allow) > 0 {
		w.Header().Set("Allow", strings.Join(allow, ", "))
		writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	writeErr(w, http.StatusNotFound, "not_found", nil)
}

// failLimiter locks out one account from one client address after
// repeated failed logins. The account is part of the key: failures
// against one user never lock another user out, not even from the
// same address — behind a reverse proxy that address may be every
// user's.
type failLimiter struct {
	mu sync.Mutex
	m  map[string]*failState // one account at one address
	ip map[string]*failState // one address, whatever the names it tried
	// good is the accounts that signed in from an address (key failKey),
	// and when they last did. Failures under other names that lock the
	// address do not lock them out: behind a shared address one client's
	// guessing would otherwise shut out everyone, the admin included.
	// Their own failures still lock them (m).
	good map[string]time.Time
	// file is where good is kept between runs ("" keeps it in memory only).
	file string
	now  func() time.Time
}

// keep reads the accounts remembered in file and writes the table back to
// it from then on.
func (f *failLimiter) keep(file string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.file = file
	b, err := os.ReadFile(file)
	if err != nil {
		return
	}
	var saved map[string]int64
	if json.Unmarshal(b, &saved) != nil {
		return
	}
	now := f.clock()
	if f.good == nil {
		f.good = map[string]time.Time{}
	}
	for k, at := range saved {
		t := time.Unix(at, 0)
		if now.Sub(t) <= goodFor && len(f.good) < maxGood {
			f.good[k] = t
		}
	}
}

// saveGood writes the remembered accounts; f.mu is held. A failed write is
// logged and otherwise ignored: the table is still right in memory.
func (f *failLimiter) saveGood() {
	if f.file == "" {
		return
	}
	saved := make(map[string]int64, len(f.good))
	for k, t := range f.good {
		saved[k] = t.Unix()
	}
	b, err := json.Marshal(saved)
	if err == nil {
		tmp := f.file + ".tmp"
		if err = os.WriteFile(tmp, b, 0o600); err == nil {
			err = os.Rename(tmp, f.file)
		}
	}
	if err != nil {
		log.Printf("sign-in memory: %v", err)
	}
}

type failState struct {
	n           int
	first, lock time.Time
}

const (
	maxFails   = 5
	failWindow = time.Minute
	lockFor    = time.Minute
	// maxFailsIP is how many failures one address may make in failWindow,
	// under any names, before it is refused for lockFor. Well above what
	// people mistyping behind one shared address reach.
	maxFailsIP = 30
	// goodFor is how long an account that signed in from an address is
	// remembered there; maxGood bounds how many such pairs are kept.
	goodFor = 30 * 24 * time.Hour
	maxGood = 10000
)

// clientIP names the client a request is accounted to: the address
// its failed logins are charged to and a read-only account is
// rate-limited by. Normally that is the direct peer. When the peer is
// a trusted proxy (-trusted-proxies), X-Forwarded-For is read from the
// end: each proxy appends the address it was reached from, so the last
// address not itself a trusted proxy is the client. Addresses before it
// were written by the client or by proxies we do not know, and could
// say anything. Any other peer's X-Forwarded-For is ignored.
func (s *Server) clientIP(r *http.Request) string {
	client := remoteHost(r)
	if !s.TrustedProxies.trusted(client) {
		return client
	}
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(hops[i]))
		if ip == nil {
			break
		}
		client = ip.String()
		if !s.TrustedProxies.trusted(client) {
			break
		}
	}
	return client
}

// remoteHost is the host part of the request's direct peer address.
func remoteHost(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (f *failLimiter) clock() time.Time {
	if f.now != nil {
		return f.now()
	}
	return time.Now()
}

// failKey is the map key one account at one address is counted under.
func failKey(ip, user string) string { return ip + "\x00" + user }

// blocked reports whether this account from this address is locked out.
func (f *failLimiter) blocked(ip, user string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.clock()
	key := failKey(ip, user)
	if st := f.m[key]; st != nil && now.Before(st.lock) {
		return true
	}
	if st := f.ip[ip]; st != nil && now.Before(st.lock) {
		seen, ok := f.good[key]
		return !ok || now.Sub(seen) > goodFor
	}
	return false
}

// fail records a failed attempt.
func (f *failLimiter) fail(ip, user string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.clock()
	if f.m == nil {
		f.m = map[string]*failState{}
	}
	if f.ip == nil {
		f.ip = map[string]*failState{}
	}
	if len(f.m) > 10000 || len(f.ip) > 10000 { // forget stale entries
		for _, m := range []map[string]*failState{f.m, f.ip} {
			for k, v := range m {
				if now.Sub(v.first) > failWindow && now.After(v.lock) {
					delete(m, k)
				}
			}
		}
	}
	sip := f.ip[ip]
	if sip == nil || now.Sub(sip.first) > failWindow {
		sip = &failState{first: now}
		f.ip[ip] = sip
	}
	if sip.n++; sip.n >= maxFailsIP {
		sip.lock = now.Add(lockFor)
		sip.n, sip.first = 0, now
	}
	key := failKey(ip, user)
	st := f.m[key]
	if st == nil || now.Sub(st.first) > failWindow {
		st = &failState{first: now}
		f.m[key] = st
	}
	st.n++
	if st.n >= maxFails {
		st.lock = now.Add(lockFor)
		st.n, st.first = 0, now
	}
}

func (f *failLimiter) ok(ip, user string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := failKey(ip, user)
	delete(f.m, key)
	now := f.clock()
	if f.good == nil {
		f.good = map[string]time.Time{}
	}
	if _, ok := f.good[key]; !ok && len(f.good) >= maxGood {
		// forget the stale, else the one seen longest ago
		var oldest string
		var at time.Time
		for k, t := range f.good {
			if now.Sub(t) > goodFor {
				delete(f.good, k)
				continue
			}
			if oldest == "" || t.Before(at) {
				oldest, at = k, t
			}
		}
		if len(f.good) >= maxGood {
			delete(f.good, oldest)
		}
	}
	// a pair seen before is written again only when its date is a day old
	prev, had := f.good[key]
	f.good[key] = now
	if !had || now.Sub(prev) > 24*time.Hour {
		f.saveGood()
	}
}

// busyLogin answers a sign-in that found every place for hashing taken: it
// is not a refusal of the password, and counts for nothing against it.
func busyLogin(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "2")
	writeErr(w, http.StatusServiceUnavailable, "login_busy", nil)
}

func tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "60")
	writeErr(w, http.StatusTooManyRequests, "too_many_logins", nil)
}

func (s *Server) auth(next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.markHeader(w)
		if !s.sameOrigin(r) {
			writeErr(w, http.StatusForbidden, "cross_origin", nil)
			return
		}
		bearer := bearerToken(r)
		if bearer != "" && s.LocalTok != "" &&
			subtle.ConstantTimeCompare([]byte(bearer), []byte(s.LocalTok)) == 1 {
			next(w, r.WithContext(context.WithValue(r.Context(), localKey{}, true)))
			return
		}
		// An API token stands in for its user, within its scope: a read
		// token may only look. It is how programs use the API — the
		// browser session below is for people.
		if strings.HasPrefix(bearer, "t66_") {
			ent, refused := s.tokenAuth(bearer)
			if refused != "" {
				writeErr(w, http.StatusUnauthorized, refused, nil)
				return
			}
			if ent.Scope != "write" && r.Method != http.MethodGet && r.Method != http.MethodHead {
				writeErr(w, http.StatusForbidden, "token_scope", nil)
				return
			}
			if !s.roAllowed(w, r, ent.User) {
				return
			}
			ctx := context.WithValue(r.Context(), ctxKey{}, ent.User)
			next(w, r.WithContext(context.WithValue(ctx, tokenKey{}, true)))
			return
		}
		if u, p, ok := r.BasicAuth(); ok {
			ip := s.clientIP(r)
			if s.fails.blocked(ip, u) {
				tooMany(w)
				return
			}
			ok, busy := s.checkPasswordGated(u, p)
			if busy {
				busyLogin(w)
				return
			}
			if !ok {
				s.fails.fail(ip, u)
				writeErr(w, http.StatusUnauthorized, "not_signed_in", nil)
				return
			}
			s.fails.ok(ip, u)
			// The forced password change applies to Basic auth as well as
			// to sessions.
			if s.mustChangeNow(p) && !allowedBeforeChange[r.URL.Path] {
				writeErr(w, http.StatusForbidden, "change_password", nil)
				return
			}
			if !s.roAllowed(w, r, u) {
				return
			}
			next(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
			return
		}
		if c, err := r.Cookie(cookieName); err == nil {
			s.mu.Lock()
			se, ok := s.sessions[c.Value]
			if ok && !se.dir && s.Exists != nil && !s.Exists(se.user) {
				delete(s.sessions, c.Value)
				ok = false
			}
			if ok && se.dir {
				// Asked without holding the lock: the answer can take a
				// round trip to the directory. A session that changed
				// meanwhile is simply checked again on its next request.
				s.mu.Unlock()
				res := DirRefused
				if extRecheck != nil && !s.localName(se.user) {
					res = extRecheck(s, se.user)
				}
				s.mu.Lock()
				switch res {
				case DirMember, DirAdmin:
					se.dirAdmin = res == DirAdmin
				case DirUnavailable:
				default:
					s.audit("session ended (directory refused) user=%s", se.user)
					delete(s.sessions, c.Value)
					ok = false
				}
			}
			if ok && time.Now().Before(se.exp) {
				se.exp = time.Now().Add(12 * time.Hour)
				s.sessions[c.Value] = se
				s.mu.Unlock()
				if se.mustChange && !allowedBeforeChange[r.URL.Path] {
					writeErr(w, http.StatusForbidden, "change_password", nil)
					return
				}
				if !s.roAllowed(w, r, se.user) {
					return
				}
				ctx := context.WithValue(r.Context(), ctxKey{}, se.user)
				if se.dir {
					ctx = context.WithValue(ctx, dirKey{}, se.dirAdmin)
				}
				next(w, r.WithContext(ctx))
				return
			}
			s.mu.Unlock()
		}
		writeErr(w, http.StatusUnauthorized, "not_signed_in", nil)
	})
}

// tokenKey marks a request authenticated by an API token.
type tokenKey struct{}

// viaToken reports whether the request came in on an API token.
func viaToken(r *http.Request) bool {
	v, _ := r.Context().Value(tokenKey{}).(bool)
	return v
}

// bearerToken is the credential of an "Authorization: Bearer …" header.
// The scheme's name is case-insensitive (RFC 9110 §11.1), so "bearer"
// and "BEARER" are the same; "" when there is none.
func bearerToken(r *http.Request) string {
	scheme, cred, ok := strings.Cut(strings.TrimSpace(r.Header.Get("Authorization")), " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") {
		return ""
	}
	return strings.TrimSpace(cred)
}

// mustChangeNow reports whether a caller signing in with this password has
// to change it before doing anything else: it is the password every
// installation starts with, and this is neither the demo (deliberately
// open) nor an installation whose accounts came from -password (nothing
// here can change those).
func (s *Server) mustChangeNow(password string) bool {
	return !s.Demo && s.Accounts != nil && !s.Accounts.Fixed() && password == auth.DefaultPassword
}

// checkPasswordGated is checkPassword that says busy, instead of waiting for
// long, when the program is already hashing as many passwords as it allows.
func (s *Server) checkPasswordGated(u, p string) (ok, busy bool) {
	if s.CheckGated != nil {
		return s.CheckGated(u, p)
	}
	return s.checkPassword(u, p), false
}

func (s *Server) checkPassword(u, p string) bool {
	if s.Check != nil {
		return s.Check(u, p)
	}
	want, ok := s.Users[u]
	return ok && subtle.ConstantTimeCompare([]byte(want), []byte(p)) == 1
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	// nobody is signed in yet, so nothing stops a client from sending the
	// headers and then the body one byte an hour; the body is 4 KB at most
	// and gets seconds. (Not every writer can set a deadline: a test's
	// recorder cannot, and that is no reason to refuse.)
	http.NewResponseController(w).SetReadDeadline(time.Now().Add(15 * time.Second))
	var in struct{ User, Password string }
	if err := decodeJSON(w, r, 4096, &in, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	ip := s.clientIP(r)
	if s.fails.blocked(ip, in.User) {
		s.audit("login refused (locked out) user=%s from=%s", in.User, ip)
		tooMany(w)
		return
	}
	isLocal, busy := s.checkPasswordGated(in.User, in.Password)
	if busy {
		busyLogin(w)
		return
	}
	dir, name := DirRefused, in.User
	if !isLocal && extLogin != nil && in.User != "" && in.Password != "" && !s.localName(in.User) {
		name, dir = extLogin(s, r, in.User, in.Password)
		if (dir == DirMember || dir == DirAdmin) && (name == "" || (name != in.User && s.localName(name))) {
			dir = DirRefused // the directory's name for them is a local account's
		}
	}
	if dir == DirUnavailable {
		// not counted as a failure: nothing was learnt about the password
		s.audit("login failed (directory unavailable) user=%s from=%s", in.User, ip)
		writeErr(w, http.StatusServiceUnavailable, "directory_unavailable", nil)
		return
	}
	isDir := dir == DirMember || dir == DirAdmin
	if !isLocal && !isDir {
		s.fails.fail(ip, in.User)
		s.audit("login failed user=%s from=%s", in.User, ip)
		time.Sleep(500 * time.Millisecond)
		writeErr(w, http.StatusUnauthorized, "bad_credentials", nil)
		return
	}
	s.fails.ok(ip, in.User)
	if ro, isRO := s.roRole(in.User); isRO && ro.Disabled {
		s.audit("login refused (account disabled) user=%s from=%s", in.User, ip)
		writeErr(w, http.StatusForbidden, "account_disabled", nil)
		return
	}
	if isDir {
		s.audit("login user=%s from=%s source=directory admin=%t", name, ip, dir == DirAdmin)
		in.User = name
	} else {
		s.audit("login user=%s from=%s", in.User, ip)
	}
	b := make([]byte, 24)
	rand.Read(b)
	tok := hex.EncodeToString(b)
	s.mu.Lock()
	now := time.Now()
	for k, v := range s.sessions {
		if now.After(v.exp) {
			delete(s.sessions, k)
		}
	}
	// the default password of a new installation is changed before
	// anything else (not in the demo, nor with -password)
	// (a directory password is the directory's to change)
	must := !isDir && s.mustChangeNow(in.Password)
	s.sessions[tok] = session{user: in.User, exp: now.Add(12 * time.Hour), mustChange: must, dir: isDir, dirAdmin: dir == DirAdmin}
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true,
		SameSite: http.SameSiteStrictMode, Secure: s.ViaHTTPS(r)})
	writeJSON(w, http.StatusOK, map[string]any{"user": in.User, "must_change": must})
}

// autoLogin signs in with the one-time token printed for traffic66 file.pcap
// and opens the offline analysis.
func (s *Server) autoLogin(w http.ResponseWriter, r *http.Request) {
	t := r.URL.Query().Get("t")
	s.mu.Lock()
	ok := s.AutoLogin != "" && subtle.ConstantTimeCompare([]byte(t), []byte(s.AutoLogin)) == 1
	if ok {
		s.AutoLogin = "" // once
		b := make([]byte, 24)
		rand.Read(b)
		tok := hex.EncodeToString(b)
		s.sessions[tok] = session{user: "admin", exp: time.Now().Add(12 * time.Hour)}
		http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true,
			SameSite: http.SameSiteLaxMode, Secure: s.ViaHTTPS(r)})
	}
	s.mu.Unlock()
	http.Redirect(w, r, "/#v=sandbox", http.StatusSeeOther)
}

// selfSigned reports whether this server's own HTTPS certificate is
// self-signed.
func (s *Server) selfSigned() bool {
	if s.SSL != nil {
		return s.SSL.SelfSigned()
	}
	return s.Cert != nil && s.Cert.SelfSigned
}

// ViaHTTPS reports whether the browser reached us over HTTPS: directly,
// or through a reverse proxy that terminated TLS and says so in
// X-Forwarded-Proto. The header is believed only from a proxy (see
// fromProxy); anyone else could write it. It decides the session
// cookie's Secure attribute and the HSTS header, and the strict-HTTPS
// setting asks it too. A Secure cookie on a plain HTTP installation is
// dropped by the browser and nobody could sign in, and traffic66 is run
// both ways, so this is decided per request rather than configured.
func (s *Server) ViaHTTPS(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	if !s.fromProxy(r) {
		return false
	}
	// Only the last value counts: a proxy that appends puts the scheme it
	// was reached by at the end, after whatever the client wrote.
	return strings.EqualFold(lastValue(r.Header.Values("X-Forwarded-Proto")), "https")
}

// lastValue is the last non-empty element of a header that may be sent
// on several lines, each a comma-separated list.
func lastValue(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		parts := strings.Split(lines[i], ",")
		for j := len(parts) - 1; j >= 0; j-- {
			if v := strings.TrimSpace(parts[j]); v != "" {
				return v
			}
		}
	}
	return ""
}

// fromProxy reports whether the direct peer is a reverse proxy whose
// X-Forwarded-Proto, X-Forwarded-Host and Forwarded are believed: one named in -trusted-proxies, or one
// on this machine (a loopback address), the usual place for a proxy in
// front of a single service.
func (s *Server) fromProxy(r *http.Request) bool {
	peer := remoteHost(r)
	if s.TrustedProxies.trusted(peer) {
		return true
	}
	ip := net.ParseIP(peer)
	return ip != nil && ip.IsLoopback()
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.mu.Lock()
		if se, ok := s.sessions[c.Value]; ok {
			s.audit("logout user=%s", se.user)
		}
		delete(s.sessions, c.Value)
		s.mu.Unlock()
	}
	// The clearing cookie must match the one it replaces on the attributes
	// browsers compare, or the real one is left in place.
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, SameSite: http.SameSiteStrictMode, Secure: s.ViaHTTPS(r)})
	writeJSON(w, http.StatusOK, map[string]string{})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(noNilLists(v)); err != nil {
		log.Printf("api: encode: %v", err)
	}
}

// errMessages is the short English sentence for each stable error code —
// the "error" half of the family's one error shape, {"error", "code"}:
// the sentence is for a person, the code is for a program and never
// changes meaning once published. Pages translate by code; a client that
// only reads the sentence still gets told what happened.
var errMessages = map[string]string{
	"account_disabled":      "account disabled",
	"bad_credentials":       "bad credentials",
	"bad_filename":          "that file name cannot be used",
	"bad_format":            "invalid export format",
	"bad_granularity":       "invalid granularity",
	"bad_group_by":          "invalid grouping",
	"bad_sort":              "invalid sort",
	"bad_split":             "invalid split",
	"bad_exporter":          "invalid exporter",
	"bad_kind":              "invalid kind",
	"bad_name":              "invalid name",
	"bad_range":             "bad range",
	"list_reserved":         "every entry of the list is in private or reserved space (such as 10.0.0.0/8), which is never a threat",
	"month_open":            "the month has not ended yet",
	"trial_busy":            "another trial is running; try again in a moment",
	"overloaded":            "the server is busy with other queries; try again in a few seconds",
	"bad_watch":             "invalid traffic limit",
	"bad_request":           "bad request",
	"bad_ssl":               "the HTTPS settings are not valid",
	"ssl_unavailable":       "HTTPS could not be applied",
	"bad_statement":         "the statement could not be made",
	"bad_scope":             "invalid scope",
	"bad_subnet":            "bad subnet",
	"bad_user":              "invalid user name",
	"bad_vip":               "invalid address",
	"bad_ip":                "not an IP address, IP list or CIDR range",
	"bad_limit":             "bad row limit or offset",
	"change_password":       "password change required",
	"bad_brand":             "the product name or address is not valid",
	"cross_origin":          "cross-origin request refused",
	"database":              "database error",
	"directory_account":     "this account's password is changed in the directory",
	"directory_unavailable": "the directory could not be reached",
	"default_password":      "the password must not be the default one",
	"already_exists":        "already exists",
	"account_limit":         "the account limit of this edition is reached",
	"file_error":            "file error",
	"internal":              "internal server error",
	"unavailable":           "not available on this installation",
	"upstream":              "a service this request depends on failed",
	"token_expired":         "the token has expired",
	"file_limit":            "file limit exceeded",
	"accounts_fixed":        "accounts are fixed by the command line",
	"last_user":             "this is the only user; add another user first",
	"bad_ldap_config":       "the directory settings are not valid",
	"licence_bad_signature": "the licence signature does not verify",
	"licence_expired":       "the licence has expired",
	"licence_invalid":       "the licence is not valid",
	"licence_key_disabled":  "the licence key is disabled",
	"licence_no_keys":       "this release carries no licence keys",
	"licence_not_issued":    "the licence was not issued for this product",
	"licence_other_install": "the licence was issued for another installation",
	"licence_unavailable":   "no licence state on this installation",
	"licence_unknown_key":   "the licence was signed by an unknown key",
	"licence_unreadable":    "the licence could not be read",
	"licence_unsigned":      "the licence is not signed",
	"not_signed_in":         "not signed in",
	"method_not_allowed":    "method not allowed",
	"collector_not_running": "no collector is running",
	"object_required":       "no billing object given",
	"token_not_found":       "no such token",
	"user_not_found":        "no such user",
	"readonly_unreadable":   "the read-only role file cannot be read; fix or remove it first",
	"not_admin":             "administrator only",
	"not_blocked":           "not blocked",
	"bad_capture_file":      "not a capture file: use .pcap or .pcapng",
	"not_found":             "not found",
	"not_registered":        "not registered",
	"rate_limited":          "rate limited",
	"readonly_scope":        "outside this read-only account's scope",
	"cannot_delete_self":    "you cannot delete your own account",
	"session_required":      "API tokens are managed from a signed-in session, not with a token",
	"storage_unhealthy":     "storage unhealthy",
	"token_invalid":         "invalid token",
	"token_scope":           "the token's scope does not allow this",
	"too_big":               "too big: the request body or file is over its size limit",
	"too_many_files":        "too many files",
	"too_many_logins":       "too many sign-in attempts",
	"login_busy":            "sign-in is busy; try again in a moment",
	"password_too_short":    "password too short",
	"product_not_found":     "no such product line",
	"pool_not_found":        "no such billing pool",
	"group_not_found":       "no such IP group",
	"wrong_password":        "the current password is wrong",
}

// writeErr answers with the family's one error shape: {"error", "code"}
// plus any extra fields the caller adds (a limit, a feature name, the
// kind of a database failure). Every error the API sends goes through
// here, so the shape cannot drift between handlers.
func writeErr(w http.ResponseWriter, status int, code string, extra map[string]any) {
	msg, ok := errMessages[code]
	if !ok {
		msg = "request failed"
	}
	body := map[string]any{"error": msg, "code": code}
	for k, v := range extra {
		body[k] = v
	}
	// A refusal that names its reason in "message" says the same in
	// "error": the sentence a person reads must not contradict it (a
	// missing product line is not an "invalid traffic limit").
	if m, ok := extra["message"].(string); ok && m != "" {
		body["error"] = m
	}
	writeJSON(w, status, body)
}

// writeErrMsg is writeErr with a sentence of its own in place of the
// code's standard one: a validation failure says what was wrong.
func writeErrMsg(w http.ResponseWriter, status int, code, msg string) {
	if msg == "" {
		writeErr(w, status, code, nil)
		return
	}
	writeJSON(w, status, map[string]any{"error": msg, "code": code})
}

// duckErr matches DuckDB's error format ("Out of Memory Error: …").
var duckErr = regexp.MustCompile(`\b[A-Z][A-Za-z]* Error: `)

// inputError is a request the caller got wrong: a missing or malformed
// parameter, a body that does not parse, a value out of range. Its
// sentence is ours (never a path or SQL), so it goes back to the caller.
type inputError struct{ code, msg string }

func (e *inputError) Error() string { return e.msg }

// bad marks a sentence as the caller's mistake: 400 bad_request.
func bad(msg string) error { return &inputError{code: "bad_request", msg: msg} }

// badf is bad with formatting.
func badf(format string, a ...any) error { return bad(fmt.Sprintf(format, a...)) }

// unavailable is a request this installation cannot serve at all (the
// feature is not set up here): 409 unavailable, with the reason.
func unavailable(msg string) error { return &inputError{code: "unavailable", msg: msg} }

// upstream is a service this request depends on failing (a download):
// 502 upstream, with the reason.
func upstream(msg string) error { return &inputError{code: "upstream", msg: msg} }

// fail answers a failed request. The client always gets a stable code —
// programs switch on it, pages translate it:
//
//   - the caller's mistake (bad, a store.ParamError, a range): 400 with
//     its sentence; a body over its size limit: 413 too_big;
//   - a file that could not be read or written: 500 file;
//   - the database failing: 503 database, with only its kind;
//   - anything else is the server's own failure: 500 internal. Its text
//     is the server's business (it can name paths, SQL and addresses),
//     so it goes to the log and the client gets the code.
func fail(w http.ResponseWriter, err error) { failAs(w, err, false) }

// failInput is fail for an error that came from checking what the caller
// sent (a password rule, an inventory line, a list that does not parse):
// whatever is not a file or database failure is the caller's mistake, a
// 400 carrying the checker's sentence.
func failInput(w http.ResponseWriter, err error) { failAs(w, err, true) }

func failAs(w http.ResponseWriter, err error, input bool) {
	if errors.Is(err, errBadRange) {
		writeErr(w, http.StatusBadRequest, "bad_range", nil)
		return
	}
	var mbe *http.MaxBytesError
	if errors.As(err, &mbe) {
		writeErr(w, http.StatusRequestEntityTooLarge, "too_big", map[string]any{"limit": mbe.Limit})
		return
	}
	var ie *inputError
	if errors.As(err, &ie) {
		status := http.StatusBadRequest
		switch ie.code {
		case "unavailable":
			status = http.StatusConflict
		case "upstream":
			status = http.StatusBadGateway
		}
		writeErrMsg(w, status, ie.code, ie.msg)
		return
	}
	var spe *store.ParamError
	if errors.As(err, &spe) {
		writeErrMsg(w, http.StatusBadRequest, "bad_request", spe.Msg)
		return
	}
	msg := err.Error()
	kind := ""
	switch {
	case strings.Contains(msg, "Out of Memory") || strings.Contains(msg, "memory_limit") || strings.Contains(msg, "failed to allocate"):
		kind = "memory"
	case duckErr.MatchString(msg) || strings.Contains(msg, "database") || strings.Contains(msg, "driver:"):
		kind = "storage"
	}
	var pe *fs.PathError
	var le *os.LinkError
	if kind == "" && (errors.As(err, &pe) || errors.As(err, &le)) {
		// a file could not be read or written: the reason goes to the log,
		// not the server's paths to the browser
		log.Printf("api: %v", err)
		writeErr(w, http.StatusInternalServerError, "file_error", nil)
		return
	}
	var se *os.SyscallError
	var ne net.Error
	var xe *exec.Error
	if kind == "" && input && (errors.As(err, &se) || errors.As(err, &ne) || errors.As(err, &xe)) {
		// a system or network failure is not the caller's mistake, and
		// its text can name paths and addresses
		log.Printf("api: internal: %v", err)
		writeErr(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	if kind == "" && input {
		writeErrMsg(w, http.StatusBadRequest, "bad_request", msg)
		return
	}
	if kind == "" {
		log.Printf("api: internal: %v", err)
		writeErr(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	log.Printf("api: database (%s): %v", kind, err)
	w.Header().Set("Retry-After", "30")
	writeErr(w, http.StatusServiceUnavailable, "database", map[string]any{"kind": kind})
}

// decodeJSON reads a JSON body of at most limit bytes into v. A body over
// the limit is a *http.MaxBytesError (fail answers 413); any other failure
// is the caller's mistake, with the sentence given.
func decodeJSON(w http.ResponseWriter, r *http.Request, limit int64, v any, msg string) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit)).Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			return err
		}
		return bad(msg)
	}
	return nil
}

// rates samples pipeline counters once per second.
type rates struct {
	mu                 sync.Mutex
	recPerSec, rowRate float64
	lastRec, lastRow   uint64
}

func (s *Server) sampleRates() {
	t := time.NewTicker(time.Second)
	n := 0
	for now := range t.C {
		if n++; n%5 == 0 {
			s.sampleSources(now)
		}
		if s.Pipe == nil {
			continue
		}
		rec, row := s.Pipe.Records.Load(), s.Pipe.Rows.Load()
		s.rates.mu.Lock()
		s.rates.recPerSec = s.rates.recPerSec*0.8 + float64(rec-s.rates.lastRec)*0.2
		s.rates.rowRate = s.rates.rowRate*0.8 + float64(row-s.rates.lastRow)*0.2
		s.rates.lastRec, s.rates.lastRow = rec, row
		s.rates.mu.Unlock()
	}
}

// writeErrWindow is how long a failed write keeps the installation
// unhealthy: a failure that is not repeated for that long has passed.
const writeErrWindow = 10 * time.Minute

// healthz is for probes and load balancers: no sign-in, no data. 200 while
// the database answers, no write failed in the last writeErrWindow and the
// disk is not below its floor with nothing left to give up, 503 otherwise.
// It is outside /api/, so it sets the version and safety headers itself
// rather than getting them from the API wrapper.
func (s *Server) healthz(w http.ResponseWriter, r *http.Request) {
	utilHeaders(w)
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if s.Store == nil || s.Store.DB.PingContext(ctx) != nil || (s.Pipe != nil && s.Pipe.RecentWriteError(writeErrWindow)) || s.guardState().Low {
		writeErr(w, http.StatusServiceUnavailable, "storage_unhealthy", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.Version})
}

// utilHeaders sets the version and safety headers on paths outside
// /api/, which do not go through the API wrapper.
func utilHeaders(w http.ResponseWriter) {
	w.Header().Set("API-Version", apiVersion)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
}

// methodNotAllowedGET answers any non-GET method on a documented
// GET-only path: 405, Allow: GET, in the family's error shape.
func (s *Server) methodNotAllowedGET(w http.ResponseWriter, r *http.Request) {
	utilHeaders(w)
	w.Header().Set("Allow", http.MethodGet)
	writeErr(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
}

// sameOrigin refuses a change requested by a page from another origin: a
// browser sends Origin and Sec-Fetch-Site with such requests, and the
// session cookie would otherwise go with them. Reads, and programs that
// send neither header (the terminal UI, scripts), are not affected.
//
// The origin must name the host the browser asked for: the request's Host,
// the address given with -public-url, or the one a reverse proxy passes on
// in X-Forwarded-Host or Forwarded (host=). Those two headers are read only
// from a proxy whose X-Forwarded-Proto is believed (fromProxy), the same
// boundary for every forwarded header; from anyone else they are ignored.
// A port is compared as well, the scheme's default port (443, 80) being
// the same as none.
func (s *Server) sameOrigin(r *http.Request) bool {
	if r.Method == http.MethodGet || r.Method == http.MethodHead || r.Method == http.MethodOptions {
		return true
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site == "cross-site" || site == "same-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false
	}
	want := hostKey(u.Host, u.Scheme)
	if p := s.PublicURL; p != nil && u.Scheme == p.Scheme && want == hostKey(p.Host, p.Scheme) {
		return true
	}
	hosts := []string{r.Host}
	if s.fromProxy(r) {
		hosts = append(hosts, lastValue(r.Header.Values("X-Forwarded-Host")), forwardedHost(r.Header.Values("Forwarded")))
	}
	for _, h := range hosts {
		if h != "" && hostKey(h, u.Scheme) == want {
			return true
		}
	}
	return false
}

// hostKey is host[:port] in one form: lower case, without the scheme's
// default port, IPv6 addresses in brackets.
func hostKey(h, scheme string) string {
	h = strings.ToLower(strings.TrimSpace(h))
	host, port, err := net.SplitHostPort(h)
	if err != nil {
		host, port = strings.Trim(h, "[]"), ""
	}
	if (scheme == "https" && port == "443") || (scheme == "http" && port == "80") {
		port = ""
	}
	host = strings.TrimSuffix(host, ".")
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		return host + ":" + port
	}
	return host
}

// forwardedHost reads host= from the last element of a Forwarded header
// (RFC 7239), the one the proxy in front of us wrote.
func forwardedHost(lines []string) string {
	for _, pair := range strings.Split(lastValue(lines), ";") {
		k, val, ok := strings.Cut(strings.TrimSpace(pair), "=")
		if ok && strings.EqualFold(k, "host") {
			return strings.Trim(val, `"`)
		}
	}
	return ""
}

// sameOriginOnly applies sameOrigin to a handler that needs no session:
// signing in or out from another site's page is refused too.
func (s *Server) sameOriginOnly(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.sameOrigin(r) {
			writeErr(w, http.StatusForbidden, "cross_origin", nil)
			return
		}
		h(w, r)
	})
}
