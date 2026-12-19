// Command traffic66 is a flow analytics tool: it collects sFlow, NetFlow
// and IPFIX, stores them in an embedded DuckDB and serves a web UI and a
// terminal UI.
package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/githubflyideas/traffic66/internal/api"
	"github.com/githubflyideas/traffic66/internal/auth"
	"github.com/githubflyideas/traffic66/internal/billing"
	"github.com/githubflyideas/traffic66/internal/capture"
	"github.com/githubflyideas/traffic66/internal/collector"
	"github.com/githubflyideas/traffic66/internal/detect"
	"github.com/githubflyideas/traffic66/internal/dnsres"
	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/license"
	"github.com/githubflyideas/traffic66/internal/notify"
	"github.com/githubflyideas/traffic66/internal/pipeline"
	"github.com/githubflyideas/traffic66/internal/sandbox"
	"github.com/githubflyideas/traffic66/internal/sim"
	"github.com/githubflyideas/traffic66/internal/snmp"
	"github.com/githubflyideas/traffic66/internal/store"
	"github.com/githubflyideas/traffic66/internal/tlscert"
	"github.com/githubflyideas/traffic66/internal/tui"
	"github.com/githubflyideas/traffic66/internal/web"
)

// version is the release this build claims. The release workflow sets it
// at link time; left unset, as a plain `go build`
// leaves it, it is filled in by buildVersion so a hand-built binary says
// what it is rather than naming a release it is not.
var version = ""

// devVersion is the series being developed, the newest heading in
// CHANGELOG.md. TestDevVersionMatchesChangelog keeps the two in step.
const devVersion = "2.31.1"

func init() {
	if version == "" {
		version = buildVersion()
	}
}

// buildVersion describes a build whose version was not set at link time: the
// series under development, and the commit it came from when the checkout
// carried one.
func buildVersion() string {
	v := devVersion + "-dev"
	bi, ok := debug.ReadBuildInfo()
	if !ok {
		return v
	}
	var rev string
	var modified bool
	for _, s := range bi.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			modified = s.Value == "true"
		}
	}
	if rev == "" {
		return v
	}
	if len(rev) > 7 {
		rev = rev[:7]
	}
	if modified {
		rev += "-dirty"
	}
	return v + "+" + rev
}

// buildKind separates the binaries we release from one somebody built
// themselves. It is set at link time by the release workflow and says
// "official"; anything built from a plain checkout says "community". It
// grants nothing and withholds nothing — a licence does that — but a bug
// report is worth very different things depending on which is running, and
// support and upgrade promises only cover what we built.
var buildKind = "community"

const usage = `traffic66 %s — flow analytics for sFlow, NetFlow and IPFIX

Usage:
  traffic66 [serve] [flags]     collect flows and serve the web UI (default)
  traffic66 FILE.pcap [...]     analyse up to 3 capture files (pcap, pcapng) in the web UI
  traffic66 demo [flags]        run with a built-in simulated network
  traffic66 tui [flags]         terminal UI (connects to a running traffic66)
  traffic66 simulate -to HOST   send simulated exports to another collector
  traffic66 passwd [flags]      set the login password
  traffic66 gen-token [flags]   make an API token for a program
  traffic66 backup [flags]      snapshot the data directory, with checksums
  traffic66 restore [flags] FILE  check a snapshot and restore it
  traffic66 interfaces          list interfaces usable for local capture
  traffic66 version

Run "traffic66 help <command>" (or "traffic66 <command> -h") for a command's examples and flags.
`

// commandOf splits the command from its arguments: serve when the first
// argument is a flag, except --version and --help, which are commands and
// not flags of serve.
func commandOf(args []string) (string, []string) {
	if len(args) == 0 {
		return "serve", args
	}
	a := strings.ToLower(args[0])
	switch a {
	case "-version", "--version", "-v", "-h", "-help", "--help":
		return a, args[1:]
	}
	if strings.HasPrefix(a, "-") {
		return "serve", args
	}
	return a, args[1:]
}

func main() {
	log.SetFlags(log.LstdFlags)
	args := cleanArgs(os.Args[1:])
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") && !slices.Contains(commands, strings.ToLower(args[0])) && looksLikeCapture(args[0]) {
		runOffline(args)
		return
	}
	cmd, args := commandOf(args)
	switch cmd {
	case "serve", "demo":
		demo := cmd == "demo"
		run := func() { serve(args, demo) }
		switch {
		case runService(run): // started by the Windows service manager
		case startedByDoubleClick() && runTray(run): // from Explorer: behind a tray icon
		default:
			run()
		}
	case "tui":
		runTUI(args)
	case "simulate":
		simulate(args)
	case "passwd":
		passwd(args)
	case "gen-token":
		genToken(args)
	case "backup":
		backupCmd(args)
	case "restore":
		restoreCmd(args)
	case "interfaces":
		if wantsHelp(args) {
			printHelp(os.Stdout, "interfaces", nil)
			return
		}
		list, err := capture.Interfaces()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		for _, i := range list {
			fmt.Println(i)
		}
	case "version", "-version", "--version", "-v":
		if wantsHelp(args) {
			printHelp(os.Stdout, "version", nil)
			return
		}
		fmt.Printf("traffic66 %s (%s build)\n", version, buildKind)
	case "help", "-h", "-help", "--help":
		// traffic66 help <command>: that command's help
		if len(args) > 0 {
			c := strings.ToLower(args[0])
			switch c {
			case "serve", "demo", "tui", "simulate", "passwd", "gen-token", "backup", "restore":
				os.Args = []string{os.Args[0], c, "-h"}
				main()
				return
			case "interfaces", "version", "pcap":
				printHelp(os.Stdout, c, nil)
				return
			}
		}
		fmt.Printf(usage, version)
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q", cmd)
		if s := nearestCommand(cmd); s != "" {
			fmt.Fprintf(os.Stderr, " (did you mean %q?)", s)
		}
		fmt.Fprint(os.Stderr, "\n\n")
		fmt.Printf(usage, version)
		os.Exit(2)
	}
}

var commands = []string{"serve", "demo", "tui", "simulate", "passwd", "gen-token", "backup", "restore", "interfaces", "version", "help"}

// cleanArgs undoes what copying a command from a web page or chat often adds:
// full-width or non-breaking spaces, quotes around a word, full-width dashes
// and a trailing full stop. Arguments that were only such characters are
// dropped; an empty argument is kept.
func cleanArgs(in []string) []string {
	out := make([]string, 0, len(in))
	for _, orig := range in {
		if orig == "" { // an empty value given on purpose, e.g. -listen ""
			out = append(out, orig)
			continue
		}
		a := strings.TrimFunc(orig, func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune("'\"`‘’“”「」『』", r)
		})
		a = strings.TrimRight(a, ".。,，;；")
		a = strings.TrimFunc(a, func(r rune) bool {
			return unicode.IsSpace(r) || strings.ContainsRune("'\"`‘’“”「」『』", r)
		})
		if strings.HasPrefix(a, "－") || strings.HasPrefix(a, "—") || strings.HasPrefix(a, "–") {
			_, n := utf8.DecodeRuneInString(a)
			a = "-" + a[n:]
		}
		if a != "" {
			out = append(out, a)
		}
	}
	return out
}

// nearestCommand returns the command within two edits of s, if any.
func nearestCommand(s string) string {
	best, bestD := "", 3
	for _, c := range commands {
		if d := editDistance(s, c); d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

type serveFlags struct {
	addr, data, listen, user, password, asn, inventory string
	tlsCert, tlsKey, publicURL, trustedProxies         string
	tls, http                                          bool
	dnsUpstream                                        string
	noDNS                                              bool
	threats                                            multiFlag
	captures                                           multiFlag
	retention                                          int
	archive                                            string
	minFree                                            string
	mem                                                float64
	l2                                                 int
	hold                                               time.Duration
	s3                                                 *s3Flags
	s3Every                                            time.Duration
	s3Keep                                             int
	s3Archive                                          bool
}

// Parts compiled in separately add their flags and start with the
// collector, once the licence and the detector exist. Their flags show
// in help under an Enterprise group named by their prefix (ldap-*,
// syslog-*); see extFlagGroups.
var (
	extFlags []func(fs *flag.FlagSet)
	extServe []func(x serveExt) (stop func())
)

type serveExt struct {
	data string
	lic  *license.Checker
	det  *detect.Detector
}

func serve(args []string, demo bool) {
	doubleClick = startedByDoubleClick()
	cmdName := "serve"
	if demo {
		cmdName = "demo"
	}
	fs := flag.NewFlagSet(cmdName, flag.ExitOnError)
	var f serveFlags
	defData := defaultDir("traffic66-data")
	if demo {
		defData = defaultDir("traffic66-demo")
	}
	fs.StringVar(&f.addr, "addr", ":8066", "web UI and API address")
	fs.StringVar(&f.data, "data", defData, "data directory")
	fs.BoolVar(&f.tls, "tls", false, "serve the web UI over HTTPS with a certificate traffic66 keeps in the data directory (a fresh installation already starts on HTTPS; see -http)")
	fs.BoolVar(&f.http, "http", false, "serve the web UI over plain HTTP for this run, whatever Settings says (behind a reverse proxy that ends TLS, or on a trusted internal network)")
	fs.StringVar(&f.tlsCert, "tls-cert", "", "serve the web UI over HTTPS with this certificate")
	fs.StringVar(&f.tlsKey, "tls-key", "", "the private key for -tls-cert")
	fs.StringVar(&f.publicURL, "public-url", "", "the address browsers use behind a reverse proxy, e.g. https://traffic66.example.org (see the manual)")
	fs.StringVar(&f.trustedProxies, "trusted-proxies", "", "reverse proxies whose X-Forwarded-For (the client), X-Forwarded-Proto (the scheme) and X-Forwarded-Host are believed, IP addresses or CIDR ranges, comma separated; the scheme and host are also believed from a proxy on this machine (see the manual)")
	before := map[string]bool{}
	fs.VisitAll(func(fl *flag.Flag) { before[fl.Name] = true })
	for _, x := range extFlags {
		x(fs)
	}
	groups := append([]flagGroup{}, serveFlagGroups...)
	groups = append(groups, extFlagGroups(fs, before)...)
	fs.StringVar(&f.listen, "listen", defaultListen, "UDP collectors as name=addr, comma separated; empty disables collecting")
	fs.StringVar(&f.user, "user", "admin", "login user")
	fs.StringVar(&f.password, "password", "", "login password for this run (deprecated: visible in the process list; use TRAFFIC66_PASSWORD or the password file)")
	fs.StringVar(&f.asn, "asn", "", "ASN/country table (TSV: start end asn cc org, optionally .gz); default <data>/asn.tsv[.gz] if present")
	fs.StringVar(&f.inventory, "inventory", "", "inventory file with network, device and host names (default <data>/inventory.txt)")
	fs.Var(&f.threats, "threat", "threat list as name=path (repeatable); default <data>/threats/*.txt")
	fs.Var(&f.captures, "capture", "capture locally on this interface (repeatable); see 'traffic66 interfaces'")
	fs.IntVar(&f.retention, "retention-days", 7, "days of flow detail to keep (summaries keep 180 days)")
	fs.StringVar(&f.archive, "archive-dir", "", "move flow files past their retention here instead of deleting them (Enterprise, MSP; see the manual)")
	fs.StringVar(&f.minFree, "min-free", "auto", "free space to keep on the data disk, such as 5GB; auto is a twentieth of the disk, between 1 and 5 GB; 0 turns it off (see the manual)")
	fs.Float64Var(&f.mem, "memory", 0.10, "share of physical memory for the database cache, and the same again as a soft limit for the program (see the manual)")
	fs.IntVar(&f.l2, "l2-overhead", 18, "bytes added per packet to IP-layer counts to match interface counters")
	fs.DurationVar(&f.hold, "sampling-wait", 5*time.Minute, "how long to hold NetFlow/IPFIX records waiting for the sampling rate")
	fs.StringVar(&f.dnsUpstream, "dns-upstream", "", "DNS server for reverse lookups (registered installations)")
	fs.BoolVar(&f.noDNS, "no-dns", false, "disable reverse lookups")
	f.s3 = addS3Flags(fs)
	fs.DurationVar(&f.s3Every, "s3-every", defaultS3Every, "with -s3-bucket, take an S3 backup this often; 0 takes none")
	fs.BoolVar(&f.s3Archive, "s3-archive", false, "send the flow files of -archive-dir in S3 backups too; a restore puts them in the folder archive of the data directory")
	fs.IntVar(&f.s3Keep, "s3-keep", defaultS3Keep, "S3 backups to keep; older ones are deleted after each backup; 0 keeps all")
	withHelp(fs, cmdName, groups)
	fs.Parse(args)
	if f.password != "" && offline == nil {
		fmt.Fprintln(os.Stderr, "traffic66: warning: -password is deprecated: a password on the command line is visible in the process list; use TRAFFIC66_PASSWORD or the password file instead")
	}
	if demo {
		// The demo shows every page, because what it shows is simulated.
		// That only holds if nothing real can reach it: it takes no flows
		// from devices and captures from no interface, whatever the flags
		// say. Otherwise "traffic66 demo" would be the registered pages
		// on real traffic with no licence.
		if f.listen != "" && f.listen != defaultListen || len(f.captures) > 0 {
			fmt.Fprintln(os.Stderr, "traffic66: the demo uses simulated traffic only; -listen and -capture are ignored")
		}
		f.listen, f.captures = "", nil
	}
	if demo {
		if err := claimDemoDir(f.data); err != nil {
			fmt.Fprintf(os.Stderr, "traffic66: %v\n", err)
			os.Exit(2)
		}
	}
	if err := f.check(); err != nil {
		fmt.Fprintf(os.Stderr, "traffic66: %v\n", err)
		fmt.Fprintln(os.Stderr, "traffic66: older versions may have ignored this and started anyway; fix the option (see traffic66 -h) and start again")
		os.Exit(2)
	}
	if err := checkS3(f.s3, f.s3Every, f.s3Keep); err != nil {
		fmt.Fprintf(os.Stderr, "traffic66: %v\n", err)
		os.Exit(2)
	}

	// Check the web address before anything else starts, so a bad or busy
	// -addr fails before the collectors report that they are listening. The
	// real listener is opened later, once the server is ready to answer.
	if l, err := net.Listen("tcp", f.addr); err != nil {
		fatalf("web: %v; choose another address with -addr", err)
	} else {
		l.Close()
	}

	// A fresh installation is one with neither a password file nor a
	// database yet, judged before this start creates either. It
	// starts on HTTPS with a self-signed certificate; an installation
	// that already exists keeps the scheme it has until its owner
	// switches in Settings, so an upgrade never moves anybody.
	freshInstall := isFreshInstall(f.data)
	if err := makeDataDir(f.data); err != nil {
		fatalf("cannot create the data directory: %v; choose one with -data", err)
	}
	trayLog(f.data)
	// settled in a file of its own before anything else is written, so a
	// first start that stops half-way is still a first start next time
	httpsPending, err := httpsDefaultPending(f.data, freshInstall)
	if err != nil {
		fatalf("cannot write in the data directory: %v; choose one with -data", err)
	}
	// a certificate that cannot be used stops the start before any port is
	// opened or anything is written
	var tlsCfg *tls.Config
	var tlsInfo tlscert.Info
	if f.tls || f.tlsCert != "" || f.tlsKey != "" {
		var err error
		if tlsCfg, tlsInfo, err = tlscert.Load(f.data, f.tlsCert, f.tlsKey); err != nil {
			fatalf("web: %v", err)
		}
	}
	if demo {
		prepareDemo(f.data)
	}
	setGoMemoryLimit(f.mem)
	st, err := store.Open(store.Options{Dir: f.data, MemoryFraction: f.mem, RawDays: f.retention, Version: version})
	if err != nil {
		fatalf("store: %v%s", err, storeHelp(err, f.data))
	}
	defer func() {
		if err := st.Close(); err != nil {
			log.Printf("store close: %v", err)
		}
	}()

	invPath := f.inventory
	if invPath == "" {
		invPath = filepath.Join(f.data, "inventory.txt")
	}
	inv, err := enrich.LoadInventory(invPath)
	if err != nil {
		fatalf("inventory %s: %v", invPath, err)
	}
	// the priced objects' 5-minute samples are materialised from
	// here on (and backfilled over the records that remain)
	book, err := billing.Open(filepath.Join(f.data, "billing"))
	if err != nil {
		fatalf("billing: %v", err)
	}
	(&api.Server{Store: st, Inv: inv, Cust: book}).SyncCustomerObjects()
	asn := enrich.NewASNDB()
	asnPath := f.asn
	if asnPath == "" {
		for _, p := range []string{"asn.tsv", "asn.tsv.gz", "ip2asn-combined.tsv.gz"} {
			if _, err := os.Stat(filepath.Join(f.data, p)); err == nil {
				asnPath = filepath.Join(f.data, p)
				break
			}
		}
	}
	if asnPath != "" {
		if err := asn.LoadFile(asnPath); err != nil {
			log.Printf("ASN table %s: %v", asnPath, err)
		} else {
			log.Printf("ASN table: %d ranges from %s", asn.Size(), asnPath)
		}
	}
	for _, err := range asn.LoadMMDBs(f.data) {
		log.Printf("geo database %v", err)
	}
	if err := asn.LoadDBIP(f.data); err != nil {
		log.Printf("%v", err)
	}
	for _, src := range asn.Sources() {
		if src.Built.IsZero() { // a table with no build date
			log.Printf("geo database: %s %s (%s)", src.Kind, src.File, src.Type)
		} else {
			log.Printf("geo database: %s %s (%s, built %s)", src.Kind, src.File, src.Type, src.Built.Format("2006-01-02"))
		}
	}
	thr := enrich.NewThreats()
	threatFiles := map[string]string{}
	if matches, _ := filepath.Glob(filepath.Join(f.data, "threats", "*.txt")); len(matches) > 0 {
		for _, m := range matches {
			threatFiles[strings.TrimSuffix(filepath.Base(m), ".txt")] = m
		}
	}
	for _, t := range f.threats {
		name, path, ok := strings.Cut(t, "=")
		if !ok {
			name, path = strings.TrimSuffix(filepath.Base(t), filepath.Ext(t)), t
		}
		threatFiles[name] = path
	}
	for name, path := range threatFiles {
		fh, err := os.Open(path)
		if err != nil {
			log.Printf("threat list %s: %v", path, err)
			continue
		}
		n, err := thr.Add(name, fh)
		fh.Close()
		if err != nil {
			log.Printf("threat list %s: %v", path, err)
			continue
		}
		log.Printf("threat list %s: %d entries", name, n)
	}
	thr.SetASN(asn)
	if err := api.LoadThreatSettings(f.data, thr); err != nil {
		log.Printf("trusted addresses: %v", err)
	}

	pipe := pipeline.New(pipeline.Config{L2Overhead: f.l2, L2Given: true}, st, inv, asn, thr)
	pipe.Recover(time.Now())
	st.Warm()
	col := collector.New(pipe)
	blocked, err := collector.NewBlocklist(f.data)
	if err != nil {
		fatalf("blocklist: %v", err)
	}
	col.Block = blocked
	if n := len(blocked.List()); n > 0 {
		log.Printf("collector: dropping datagrams from %d blocked source(s); see %s",
			n, filepath.Join(f.data, collector.BlockFile))
	}
	col.NF.HoldFor = f.hold
	col.SetSampling(inv.Unsampled())

	ctx, stop := signal.NotifyContext(baseCtx, os.Interrupt, syscall.SIGTERM)
	defer stop()

	guard := &store.DiskGuard{St: st, Dir: f.data}
	if !demo && offline == nil {
		floor, err := parseMinFree(f.minFree, f.data)
		if err != nil {
			fatalf("-min-free: %v", err)
		}
		guard.MinFree = floor
		if floor > 0 {
			log.Printf("disk guard: keeping %d MB free on the data disk", floor>>20)
		}
		go guard.Run(ctx)
	}

	licDir := f.data
	if offline != nil {
		// the data directory is temporary: keep the installation in the user's config
		if d, err := os.UserConfigDir(); err == nil && os.MkdirAll(filepath.Join(d, "traffic66"), 0o755) == nil {
			licDir = filepath.Join(d, "traffic66")
		}
	}
	lic, err := license.Open(licDir)
	if err != nil {
		log.Printf("license: %v", err)
		lic = nil
	}

	if dir, ok := archiveDir(f, lic); ok {
		st.SetArchive(dir)
		log.Printf("store: flow files past %d days are moved to %s, not deleted; traffic66 never deletes from there", f.retention, dir)
	} else if f.archive != "" {
		log.Printf("store: -archive-dir needs an Enterprise or MSP registration; expired flow files are deleted")
	}
	if !demo && offline == nil {
		install := ""
		if lic != nil {
			install = lic.Install
		}
		if stop := startS3Backups(f.s3, f.s3Every, f.s3Keep, f.s3Archive, st, f.data, guard.MinFree, install); stop != nil {
			defer stop() // before the store closes: a backup in progress ends first
		}
	}

	det := detect.New(st, inv, detect.Config{})
	// the volume rules (watch lines) belong to the registered pages, as
	// the findings they make do
	det.Paid = func() bool { return demo || (lic != nil && lic.State().Allowed(license.FeatPages)) }
	if err := api.LoadGeoPolicy(f.data, det); err != nil {
		log.Printf("country/region policy: %v", err)
	}
	// the traffic alerts: email and webhook, for the rises and falls of
	// the busy VIPs that the alert rule finds
	alerts, err := notify.Load(f.data)
	if err != nil {
		log.Printf("alerts: %v; they stay off until saved again", err)
	}
	det.SetAuto(api.NotifyRule(alerts.Config()))
	det.Listen(alerts.Handle)
	go alerts.Run(ctx)
	if offline == nil {
		for _, x := range extServe {
			if stop := x(serveExt{data: f.data, lic: lic, det: det}); stop != nil {
				defer stop()
			}
		}
	}
	if demo {
		backfillDemo(pipe, st)
	}
	pipeDone := make(chan struct{})
	go func() {
		defer close(pipeDone)
		pipe.Run(ctx)
	}()
	go det.Loop(ctx)

	var listens []api.ListenInfo
	for _, part := range strings.Split(f.listen, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, addr, ok := strings.Cut(part, "=")
		if !ok {
			name, addr = "udp", part
		}
		l, err := col.Listen(addr, name)
		if err != nil {
			// a collector that cannot listen would leave traffic66 running
			// and showing nothing; say so and stop instead
			fatalf("collector %s: %v; fix or remove it in -listen", name, err)
		}
		log.Printf("collector: %s listening on UDP %s", name, addr)
		if host, port, err := net.SplitHostPort(addr); err == nil {
			listens = append(listens, api.ListenInfo{Name: name, Port: port, Host: host})
		}
		go col.Serve(ctx, l)
	}
	go func() {
		t := time.NewTicker(10 * time.Second)
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-t.C:
				col.Tick(now)
			}
		}
	}()

	poller := &snmp.Poller{
		Interval: time.Minute,
		Targets: func() []snmp.Target {
			var out []snmp.Target
			for _, t := range inv.SNMPTargets() {
				out = append(out, snmp.Target{Exporter: t.Exporter, Host: t.Host, Community: t.Community})
			}
			return out
		},
		Emit: pipe.SubmitCounters,
		Names: func(exp netip.Addr, ifs []snmp.Interface) {
			for _, it := range ifs {
				inv.SetAutoIface(exp, it.Index, it.Name, it.Speed)
			}
		},
	}

	var caps []*capture.Capture
	for _, ifc := range f.captures {
		c, err := capture.Start(ctx, ifc, pipe)
		if err != nil {
			log.Printf("capture %s: %v (not capturing on it; run 'traffic66 interfaces' to list usable interfaces)", ifc, err)
			continue
		}
		log.Printf("capture: %s via %s", ifc, c.Method)
		caps = append(caps, c)
	}

	if demo {
		s := sim.New(time.Now(), uint64(time.Now().UnixNano()))
		go s.Live(ctx, func(b []byte, from netip.Addr) { col.Handle(b, from, time.Now()) }, 90*time.Second)
		startDemoAgents(ctx, s)
		log.Printf("demo: simulated exporters are running (core router, switch, firewall, branch router)")
	}
	go func() {
		if demo { // let the simulated devices count a few seconds first
			select {
			case <-ctx.Done():
				return
			case <-time.After(10 * time.Second):
			}
		}
		poller.Run(ctx)
	}()

	checker := loginChecker(f.data, f.user, f.password, demo)
	tok := randomHex(24)
	tokPath := filepath.Join(f.data, ".tui-token")
	os.WriteFile(tokPath, []byte(tok), 0o600)

	var dns *dnsres.Resolver
	if f.noDNS {
		dns = dnsres.New(dnsres.Options{PerSecond: 1e-9, Upstream: "127.0.0.1:1"})
	} else {
		registered := lic != nil && lic.State().Registered()
		opt, ignored := dnsOptions(f, registered)
		if len(ignored) > 0 {
			log.Printf("dns: %s need a registered installation; reverse lookups use the system resolver, %g a second, cached %s",
				strings.Join(ignored, ", "), opt.PerSecond, opt.TTL)
		}
		dns = dnsres.New(opt)
	}
	srv := &api.Server{Store: st, Pipe: pipe, Col: col, Inv: inv, ASN: asn, Thr: thr, DNS: dns, Det: det, Notify: alerts, Static: web.FS(), Version: version, BuildKind: buildKind,
		Demo: demo, Check: checker.Check, CheckGated: checker.CheckGated, Exists: checker.Exists, Accounts: checker, LocalTok: tok, DataDir: f.data, Started: time.Now(), Listen: listens}
	srv.Guard = guard
	srv.Cust = book
	go srv.RunReports(ctx)
	costBook, err := billing.Open(filepath.Join(f.data, "cost"))
	if err != nil {
		fatalf("cost: %v", err)
	}
	srv.Cost = costBook
	srv.SNMP = poller.Status
	srv.PublicURL, _ = parsePublicURL(f.publicURL)
	srv.TrustedProxies, _ = api.ParseTrustedProxies(f.trustedProxies)
	publicURL = f.publicURL
	srv.License = lic
	if lic != nil {
		go lic.Loop(ctx.Done(), 4*time.Hour)
	}
	if offline != nil {
		srv.SB = sandbox.NewWith(filepath.Join(f.data, "sandbox"), inv, asn, thr, sandbox.LocalLimits, 0.25)
		srv.Offline = true
		srv.AutoLogin = randomHex(16)
		for _, p := range offline.files {
			if _, err := srv.SB.AddPath(p); err != nil {
				fatalf("%v", err)
			}
		}
	} else {
		srv.SB = sandbox.New(filepath.Join(f.data, "sandbox"), inv, asn, thr)
	}
	defer srv.SB.Close()
	if demo {
		demoSample(f.data, srv.SB)
	}
	srv.Capture = func() []api.CaptureInfo {
		var out []api.CaptureInfo
		for _, c := range caps {
			out = append(out, api.CaptureInfo{Iface: c.Iface, Method: c.Method, Packets: c.Packets.Load(), Dropped: c.Dropped.Load(), Flows: c.Active(), Err: c.Err()})
		}
		return out
	}
	sslMgr, err := tlscert.NewManager(f.data)
	if err != nil {
		fatalf("ssl: %v", err)
	}
	sslMgr.SetACMEAllowed(demo || (lic != nil && lic.State().Registered()))
	srv.SSL = sslMgr
	if f.http {
		sslMgr.SetHTTPLocked()
		log.Printf("web UI: plain HTTP for this run (-http); sign-ins and data cross the network unencrypted")
	} else if httpsPending && !demo && offline == nil && tlsCfg == nil {
		if on, err := sslMgr.EnsureDefaultSelf(); err != nil {
			// HTTPS by default must not keep a fresh installation
			// from starting at all: say so and serve plain HTTP,
			// which Settings can switch on once the cause is fixed.
			// It stays pending: the next start tries again, unless
			// the owner has chosen in Settings by then.
			log.Printf("web UI: could not start on HTTPS (%v); serving plain HTTP, switch it on in Settings -> SSL Certificate", err)
		} else {
			if on {
				st := sslMgr.Status()
				log.Printf("web UI: HTTPS with a self-signed certificate made here, valid for %s until %s", strings.Join(st.Names, ", "), st.NotAfter.Format("2006-01-02"))
				log.Printf("web UI certificate fingerprint (SHA-256): %s", st.Fingerprint)
				log.Printf("your browser will warn about it once; check that fingerprint, download the certificate in Settings -> SSL Certificate to trust it, or switch to plain HTTP there")
			}
			// switched on now, or a configuration was already saved
			// (the owner chose): settled either way
			if err := markHTTPSDefaultDone(f.data); err != nil {
				log.Printf("web UI: could not record the HTTPS default as settled: %v", err)
			}
		}
	}
	ln, err := net.Listen("tcp", f.addr)
	if err != nil {
		fatalf("web: %v", err)
	}
	scheme := "http"
	if tlsCfg != nil {
		info := tlsInfo
		sslMgr.SetCLICert(tlsCfg, info)
		ln = tls.NewListener(ln, tlsCfg)
		scheme = "https"
		srv.Cert = &info
		if info.SelfSigned {
			log.Printf("web UI certificate: made here, valid for %s until %s", strings.Join(info.Names, ", "), info.NotAfter.Format("2006-01-02"))
			log.Printf("web UI certificate fingerprint (SHA-256): %s", info.Fingerprint)
			log.Printf("your browser will warn about it once; check that fingerprint, or add %s to your trusted certificates", info.CertPath)
		}
	} else {
		ln = tlscert.SniffListener(ln, sslMgr.TLSConfig(), 10*time.Second)
		if st := sslMgr.Status(); st.Active {
			scheme = "https"
		}
	}
	// No overall read timeout: a capture upload legitimately takes long.
	// Idle connections are dropped, and the one unauthenticated route that
	// reads a body (sign-in) puts its own deadline on it.
	sslMgr.SetViaHTTPS(srv.ViaHTTPS)
	hs := &http.Server{Handler: sslMgr.HTTPHandler(srv.Handler()), ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute}
	go hs.Serve(ln)
	log.Printf("web UI: %s://%s", scheme, displayAddr(ln.Addr()))
	if offline != nil {
		u := "http://" + displayAddr(ln.Addr())
		_, port, _ := net.SplitHostPort(ln.Addr().String())
		fmt.Printf("\ntraffic66 %s: analysing %d capture file(s); nothing is collected or sent\n", version, len(offline.files))
		fmt.Printf("  Web UI    %s  (port %s, this computer only)\n", u, port)
		fmt.Printf("  Sign in   user %s, password %s\n", f.user, f.password)
		fmt.Printf("  Open      %s/auto?t=%s  (signs in once)\n", u, srv.AutoLogin)
		fmt.Printf("  Stop      Ctrl+C; the imported data is deleted, your files are kept\n\n")
		if offline.browser {
			tui.OpenBrowser(u + "/auto?t=" + srv.AutoLogin)
		}
	}
	if offline == nil {
		printStartup(os.Stdout, scheme, ln.Addr(), listens, demo, f.user, firstStart)
	}
	if web := scheme + "://" + displayAddr(ln.Addr()); trayReady(web) {
		log.Printf("opening the web UI in your browser; Exit in the tray icon's menu stops traffic66")
	} else if doubleClick {
		log.Printf("opening the web UI in your browser; close this window to stop traffic66")
		tui.OpenBrowser(web)
	}

	<-ctx.Done()
	log.Printf("shutting down")
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	hs.Shutdown(sctx)
	cancel()
	<-pipeDone
	pipe.Stop()
	os.Remove(tokPath)
}

// startDemoAgents serves the simulated devices' interface counters over
// SNMP so the demo reconciles NetFlow and IPFIX the way a real network does.
func startDemoAgents(ctx context.Context, s *sim.Sim) {
	for dev, addr := range sim.SNMPAgents {
		ua, err := net.ResolveUDPAddr("udp", addr)
		if err != nil {
			continue
		}
		conn, err := net.ListenUDP("udp", ua)
		if err != nil {
			log.Printf("demo: SNMP agent for %s on %s: %v", dev, addr, err)
			continue
		}
		a := &snmp.Agent{Community: "demo", View: func() []snmp.VarBind {
			var rows []snmp.InterfaceRow
			for _, c := range s.DeviceCounters(time.Now(), dev) {
				name, alias := sim.IfAlias(dev, c.IfIndex)
				rows = append(rows, snmp.InterfaceRow{Index: c.IfIndex, Name: name, Alias: alias, SpeedMbps: c.Speed / 1e6,
					InOctets: c.InOctets, OutOctets: c.OutOctets, InPkts: c.InPkts, OutPkts: c.OutPkts})
			}
			return snmp.InterfaceView(rows)
		}}
		go a.Serve(ctx, conn)
	}
}

func displayAddr(a net.Addr) string {
	s := a.String()
	if strings.HasPrefix(s, "[::]:") || strings.HasPrefix(s, "0.0.0.0:") {
		return "127.0.0.1:" + s[strings.LastIndexByte(s, ':')+1:]
	}
	return s
}

func randomHex(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func prepareDemo(dir string) {
	write := func(name, content string) {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err == nil {
			return
		}
		os.MkdirAll(filepath.Dir(p), 0o755)
		os.WriteFile(p, []byte(content), 0o644)
	}
	write("inventory.txt", sim.Inventory())
	write("asn.tsv", sim.ASNTable())
	c2, scan := sim.ThreatList()
	write("threats/c2.txt", c2)
	write("threats/scanner.txt", scan)
}

// demoSample puts the example capture into the sandbox once, so that offline
// analysis can be tried at once; deleting it keeps it deleted.
func demoSample(dir string, sb *sandbox.Sandbox) {
	mark := filepath.Join(dir, "sandbox-sample")
	if _, err := os.Stat(mark); err == nil {
		return
	}
	var buf bytes.Buffer
	if err := sandbox.Sample(&buf, time.Now().Add(-2*time.Hour).Truncate(time.Minute)); err != nil {
		log.Printf("demo: example capture: %v", err)
		return
	}
	if _, err := sb.Add(sandbox.SampleName, &buf, true); err != nil {
		log.Printf("demo: example capture: %v", err)
		return
	}
	os.WriteFile(mark, nil, 0o644)
}

// demoSessionScale divides the simulated sessions of the demo's history (the
// simulator's default is 4): a tenth of the sessions (each kind of traffic
// keeps at least one a minute) carrying the same bytes, so the
// first start is quick even on a slow disk. The live exporters keep the
// default.
const demoSessionScale = 40

func backfillDemo(pipe *pipeline.Pipeline, st *store.Store) {
	var n int64
	st.DB.QueryRow(`SELECT (SELECT count(*) FROM hot) + (SELECT count(*) FROM segments)`).Scan(&n)
	now := time.Now()
	if n > 0 {
		// fill the time the demo was stopped, so restarting it leaves no gap
		var last time.Time
		if st.DB.QueryRow(`SELECT max(ts) FROM hot`).Scan(&last) != nil || last.IsZero() || now.Sub(last) > 24*time.Hour {
			log.Printf("demo: existing data found, skipping backfill")
			return
		}
		s := sim.New(now, 67)
		s.SessionScale = demoSessionScale
		from := last.Add(time.Minute).Truncate(time.Minute)
		for to := now.Truncate(time.Minute); from.Before(to); from, to = to, time.Now().Truncate(time.Minute) {
			s.Backfill(from, to, true, func(r []flow.Record, c []flow.IfCounters) {
				pipe.Ingest(r)
				pipe.IngestCounters(c)
			})
		}
		pipe.FlushRows()
		pipe.FlushRollups()
		log.Printf("demo: filled the time since %s", last.Local().Format("15:04"))
		return
	}
	s := sim.New(now, 66)
	s.SessionScale = demoSessionScale
	emit := func(recs []flow.Record, ctrs []flow.IfCounters) {
		pipe.Ingest(recs)
		pipe.IngestCounters(ctrs)
	}
	log.Printf("demo: generating one day of history plus the same day last week; the web UI opens when it is done…")
	// Backfill calls back once per simulated minute: two days of them. On a
	// slow disk this takes minutes, and one log line with no progress reads
	// as a hang, so say how far it is every 10%.
	const total = 2 * 24 * 60
	done, shown := 0, 0
	progress := func() {
		done++
		if p := done * 10 / total; p > shown && p < 10 {
			shown = p
			log.Printf("demo: generating history %d%%", p*10)
		}
	}
	week := 7 * 24 * time.Hour
	j := 0
	s.Backfill(now.Add(-24*time.Hour-week), now.Add(-week), false, func(r []flow.Record, c []flow.IfCounters) {
		pipe.Ingest(r)
		progress()
		j++
		if j%30 == 0 {
			pipe.FlushRows()
		}
	})
	pipe.FlushRows()
	pipe.FlushRollups()
	s2 := sim.New(now, 67)
	s2.SessionScale = demoSessionScale
	i := 0
	feed := func(r []flow.Record, c []flow.IfCounters) {
		emit(r, c)
		progress()
		i++
		if i%30 == 0 {
			pipe.FlushRows()
		}
	}
	to := now.Truncate(time.Minute)
	s2.Backfill(now.Add(-24*time.Hour), to, true, feed)
	// the minutes that passed while generating, so the charts have no gap
	// where the live exporters take over
	if t := time.Now().Truncate(time.Minute); t.After(to) {
		s2.Backfill(to, t, true, feed)
	}
	pipe.FlushRows()
	pipe.FlushRollups()
	if err := st.Seal(now); err != nil {
		log.Printf("demo: seal: %v", err)
	}
	log.Printf("demo: history ready (%d records, %d rows)", pipe.Records.Load(), pipe.Rows.Load())
}

func runTUI(args []string) {
	fs := withHelp(flag.NewFlagSet("tui", flag.ExitOnError), "tui")
	server := fs.String("server", "http://127.0.0.1:8066", "traffic66 web address")
	data := fs.String("data", "", "data directory of a local traffic66 (for automatic login)")
	user := fs.String("user", "", "login user (not needed for a local traffic66)")
	pass := fs.String("password", "", "login password (deprecated: visible in the process list; use TRAFFIC66_PASSWORD)")
	lang := fs.String("lang", "", "language code, e.g. en, zh, ja, ko; empty uses the environment")
	fs.Parse(args)
	if *pass != "" {
		fmt.Fprintln(os.Stderr, "traffic66: warning: -password is deprecated: a password on the command line is visible in the process list; use TRAFFIC66_PASSWORD instead")
	} else {
		*pass = os.Getenv("TRAFFIC66_PASSWORD")
	}
	opt := tui.Options{URL: strings.TrimRight(*server, "/"), User: *user, Password: *pass, Lang: *lang}
	if *user == "" {
		for _, d := range []string{*data, defaultDir("traffic66-data"), defaultDir("traffic66-demo"), "traffic66-data", "traffic66-demo"} {
			if d == "" {
				continue
			}
			if b, err := os.ReadFile(filepath.Join(d, ".tui-token")); err == nil {
				opt.Token = strings.TrimSpace(string(b))
				break
			}
		}
	}
	if err := tui.Run(context.Background(), opt); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func simulate(args []string) {
	fs := withHelp(flag.NewFlagSet("simulate", flag.ExitOnError), "simulate")
	to := fs.String("to", "127.0.0.1", "collector host; sFlow goes to :6343, NetFlow to :2055, IPFIX to :4739")
	fs.Parse(args)
	conn, err := net.ListenUDP("udp", nil)
	if err != nil {
		log.Fatal(err)
	}
	dest := func(port int) *net.UDPAddr {
		a, err := net.ResolveUDPAddr("udp", net.JoinHostPort(*to, fmt.Sprint(port)))
		if err != nil {
			log.Fatal(err)
		}
		return a
	}
	sf, nfv, ipf := dest(6343), dest(2055), dest(4739)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	s := sim.New(time.Now(), uint64(time.Now().UnixNano()))
	log.Printf("sending simulated exports to %s (Ctrl+C to stop)", *to)
	// UDP gives no word back from the collector, so what can be reported is
	// what this side saw: how much went out, and any send that failed
	// (no route, a local firewall), the first at once and then a summary.
	var sent, failed int
	var lastErr error
	report := time.NewTicker(30 * time.Second)
	defer report.Stop()
	s.Live(ctx, func(b []byte, from netip.Addr) {
		select {
		case <-report.C:
			if failed > 0 {
				log.Printf("sent %d packets, %d failed (last: %v)", sent, failed, lastErr)
			} else {
				log.Printf("sent %d packets", sent)
			}
		default:
		}
		d := nfv
		switch {
		case len(b) >= 4 && b[0] == 0 && b[1] == 0 && b[2] == 0 && b[3] == 5:
			d = sf
		case len(b) >= 2 && b[1] == 10:
			d = ipf
		}
		if _, err := conn.WriteToUDP(b, d); err != nil {
			if failed == 0 {
				log.Printf("sending to %v failed: %v", d, err)
			}
			failed++
			lastErr = err
			return
		}
		sent++
	}, 90*time.Second)
}

// defaultDir is name next to the executable, so the data directory does not
// depend on the folder traffic66 is started from (a service starts in / or
// C:\Windows\System32).
func defaultDir(name string) string {
	exe, err := os.Executable()
	if err != nil {
		return name
	}
	if r, err := filepath.EvalSymlinks(exe); err == nil {
		exe = r
	}
	return filepath.Join(filepath.Dir(exe), name)
}

// loginChecker decides where the password comes from: -password, then
// TRAFFIC66_PASSWORD, then the password file in the data directory. On the
// very first start it creates the file with the default password, which
// the web UI asks to change at the first sign-in (except in the demo).
func loginChecker(dir, user, flagPw string, demo bool) *auth.FileChecker {
	pw := flagPw
	if pw == "" {
		pw = os.Getenv("TRAFFIC66_PASSWORD")
	}
	if pw != "" {
		log.Printf("login: only user %q, with the password given at start; the password file and the user pages are not used in this run", user)
		fixedPassword = true
		return auth.NewFileChecker(dir, map[string]string{user: pw})
	}
	file := filepath.Join(dir, auth.FileName)
	es, err := auth.Load(dir)
	if err != nil {
		fatalf("%s: %v", file, err)
	}
	if len(es) == 0 {
		if err := auth.Set(dir, user, auth.DefaultPassword); err != nil {
			fatalf("saving the password: %v", err)
		}
		firstStart = true
		if demo {
			log.Printf("demo: sign in as user %q with password %q", user, auth.DefaultPassword)
		} else {
			log.Printf("first start: sign in as user %q with password %q; a new password is asked for at the first sign-in", user, auth.DefaultPassword)
		}
	} else {
		if err := auth.RecordAdmin(dir, user); err != nil {
			fatalf("%s: %v", file, err)
		}
		var users []string
		for _, e := range es {
			users = append(users, e.User)
		}
		log.Printf("login: user %s, password from %s (change it with: traffic66 passwd -data %s)", strings.Join(users, ", "), file, quoteArg(dir))
	}
	return auth.NewFileChecker(dir, nil)
}

func quoteArg(s string) string {
	if strings.ContainsAny(s, " \t\"'") {
		return `"` + s + `"`
	}
	return s
}

// genToken makes an API token for a program: it signs in as its user,
// within its scope (read: only look; write: everything the user may do),
// with "Authorization: Bearer <token>". The secret is printed once —
// the data directory keeps only its hash. A running traffic66 picks the
// token up from the file; revoke it on the account page, with the API,
// or by taking its line out of tokens.json.
func genToken(args []string) {
	fs := withHelp(flag.NewFlagSet("gen-token", flag.ExitOnError), "gen-token")
	data := fs.String("data", defaultDir("traffic66-data"), "data directory")
	user := fs.String("user", "admin", "the user the token signs in as")
	name := fs.String("name", "", "what the token is for, e.g. zabbix")
	scope := fs.String("scope", "read", "read (only look) or write (everything the user may do)")
	list := fs.Bool("list", false, "list the tokens (names and scopes, never the secrets)")
	revoke := fs.String("revoke", "", "revoke the token with this id")
	days := fs.Int("days", 0, "the token stops working after this many days (1-3650; 0: no expiry)")
	fs.Parse(args)
	if *days < 0 || *days > 3650 {
		fmt.Fprintln(os.Stderr, "-days is 1 to 3650, or 0 for no expiry")
		os.Exit(2)
	}
	toks, err := auth.LoadTokens(*data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *list {
		if len(toks) == 0 {
			fmt.Printf("no tokens in %s\n", filepath.Join(*data, auth.TokensFileName))
			return
		}
		for _, t := range toks {
			exp := "no expiry"
			if !t.Expires.IsZero() {
				exp = "expires " + t.Expires.Format(time.RFC3339)
				if t.Expired(time.Now()) {
					exp = "expired " + t.Expires.Format(time.RFC3339)
				}
			}
			fmt.Printf("%s  %-20s  user %-16s  %-5s  %s\n", t.ID, t.Name, t.User, t.Scope, exp)
		}
		return
	}
	if *revoke != "" {
		kept, found := toks[:0], false
		for _, t := range toks {
			if t.ID == *revoke {
				found = true
				continue
			}
			kept = append(kept, t)
		}
		if !found {
			fmt.Fprintf(os.Stderr, "no token with id %s\n", *revoke)
			os.Exit(1)
		}
		if err := auth.SaveTokens(*data, kept); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("revoked %s\n", *revoke)
		return
	}
	if *name == "" {
		fmt.Fprintln(os.Stderr, "give the token a name with -name, so it can be told apart and revoked later")
		os.Exit(2)
	}
	es, err := auth.Load(*data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	found := false
	for _, e := range es {
		if e.User == *user {
			found = true
		}
	}
	if !found {
		fmt.Fprintf(os.Stderr, "no user %q in %s\n", *user, filepath.Join(*data, auth.FileName))
		os.Exit(1)
	}
	tok, secret, err := auth.NewToken(*user, *name, *scope)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if *days > 0 {
		tok.Expires = time.Now().UTC().AddDate(0, 0, *days).Truncate(time.Second)
	}
	if err := auth.SaveTokens(*data, append(toks, tok)); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("token %s for user %s (%s), shown once — copy it now:\n%s\n", tok.ID, *user, *scope, secret)
}

func passwd(args []string) {
	fs := withHelp(flag.NewFlagSet("passwd", flag.ExitOnError), "passwd")
	data := fs.String("data", defaultDir("traffic66-data"), "data directory")
	user := fs.String("user", "admin", "login user")
	gen := fs.Bool("generate", false, "generate a random password and print it")
	list := fs.Bool("list", false, "list the users")
	del := fs.Bool("delete", false, "delete the user given with -user")
	fs.Parse(args)
	if *user == "" || strings.ContainsAny(*user, ": \t\r\n") || len(*user) > 64 {
		fmt.Fprintln(os.Stderr, "a user name cannot be empty or contain spaces or colons")
		os.Exit(2)
	}
	file := filepath.Join(*data, auth.FileName)
	if *list {
		es, err := auth.Load(*data)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if len(es) == 0 {
			fmt.Printf("no users in %s yet; the first start creates admin\n", file)
			return
		}
		for _, e := range es {
			fmt.Println(e.User)
		}
		return
	}
	if *del {
		if err := auth.Delete(*data, *user); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("deleted %s from %s\n", *user, file)
		return
	}
	if err := makeDataDir(*data); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	pw := os.Getenv("TRAFFIC66_PASSWORD")
	switch {
	case *gen:
		pw = auth.Generate()
	case pw == "":
		a, err := tui.ReadSecret("new password for " + *user + ": ")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if len(a) < 8 {
			fmt.Fprintln(os.Stderr, "use at least 8 characters")
			os.Exit(1)
		}
		b, err := tui.ReadSecret("again: ")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if a != b {
			fmt.Fprintln(os.Stderr, "the passwords differ; nothing changed")
			os.Exit(1)
		}
		pw = a
	}
	es, err := auth.Load(*data)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	added := true
	for _, e := range es {
		if e.User == *user {
			added = false
		}
	}
	if added && len(es) > 0 {
		if lic, err := license.Open(*data); err == nil {
			if n := lic.State().UserLimit(); n > 0 && len(es) >= n {
				fmt.Fprintf(os.Stderr, "this edition allows %d accounts and %d exist; %s was not added\n", n, len(es), *user)
				os.Exit(1)
			}
		}
	}
	if err := auth.Set(*data, *user, pw); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	if *gen {
		fmt.Printf("user %s, password %s\n", *user, pw)
	}
	what := "changed the password of"
	if added {
		what = "added the new user"
	}
	fmt.Printf("%s %s in %s; a running traffic66 uses it from the next login\n", what, *user, filepath.Join(*data, auth.FileName))
}

// doubleClick is set when traffic66 was started from Explorer on Windows:
// it then opens the browser, and an error keeps the window open long
// enough to be read instead of closing it at once.
var doubleClick bool

// baseCtx is what serve runs under: the tray's Exit ends it.
var baseCtx = context.Background()

func fatalf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	log.Print(msg)
	if trayFatal(msg) {
		os.Exit(1)
	}
	if doubleClick {
		fmt.Fprintln(os.Stderr, "\npress Enter to close this window")
		fmt.Scanln()
	}
	os.Exit(1)
}

// setGoMemoryLimit gives the Go side of the program (decoding, the dedup
// table, row batches) a soft memory limit of the same size as the database's
// share, so that -memory bounds the whole process at about twice that share
// instead of only DuckDB. A soft limit makes the garbage collector work
// harder near it; it cannot stop live data from exceeding it. GOMEMLIMIT in
// the environment takes precedence.
func setGoMemoryLimit(frac float64) {
	if os.Getenv("GOMEMLIMIT") != "" {
		return
	}
	lim := int64(float64(store.TotalMemory()) * frac)
	if lim < 256<<20 {
		lim = 256 << 20
	}
	debug.SetMemoryLimit(lim)
	log.Printf("memory: database %d MB and program %d MB (soft), from -memory %.2f", lim>>20, lim>>20, frac)
}

// check refuses settings that cannot work, before anything starts.
func (f *serveFlags) check() error {
	for _, t := range f.threats {
		_, path, ok := strings.Cut(t, "=")
		if !ok {
			path = t
		}
		if _, err := os.Stat(path); err != nil {
			return fmt.Errorf("-threat %q: %v; give name=path to a threat list file", t, err)
		}
	}
	if f.publicURL != "" {
		if _, err := parsePublicURL(f.publicURL); err != nil {
			return err
		}
	}
	if f.trustedProxies != "" {
		if _, err := api.ParseTrustedProxies(f.trustedProxies); err != nil {
			return err
		}
	}
	switch {
	case f.http && (f.tls || f.tlsCert != "" || f.tlsKey != ""):
		return fmt.Errorf("-http and the -tls flags say opposite things; give one or the other")
	case f.retention < 1 || f.retention > 3650:
		return fmt.Errorf("-retention-days %d: use 1 to 3650", f.retention)
	case !(f.mem > 0 && f.mem <= 0.8):
		return fmt.Errorf("-memory %g: use a share of physical memory above 0 and at most 0.8", f.mem)
	case f.l2 < 0 || f.l2 > 64:
		return fmt.Errorf("-l2-overhead %d: use 0 to 64 bytes", f.l2)
	case f.hold < 0 || f.hold > time.Hour:
		return fmt.Errorf("-sampling-wait %s: use 0 to 1h", f.hold)
	}
	for _, part := range strings.Split(f.listen, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, addr, ok := strings.Cut(part, "=")
		if !ok {
			name, addr = "udp", part
		}
		if strings.TrimSpace(name) == "" {
			return fmt.Errorf("-listen %q: the name before = is empty", part)
		}
		if _, port, err := net.SplitHostPort(addr); err != nil || port == "" {
			return fmt.Errorf("-listen %q: give an address with a port, such as sflow=:6343", part)
		}
	}
	return nil
}

// isFreshInstall reports whether the data directory holds no earlier
// installation: no password file and no database. Files a user may
// drop in before the first start (inventory, a licence, a Geo table)
// do not make it an old installation.
func isFreshInstall(dir string) bool {
	for _, name := range []string{auth.FileName, "traffic66.duckdb"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return false
		}
	}
	return true
}

// parsePublicURL reads -public-url: http or https and a host, nothing more
// than an optional port and a trailing slash. Empty gives nil.
func parsePublicURL(v string) (*url.URL, error) {
	if v == "" {
		return nil, nil
	}
	u, err := url.Parse(v)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.User != nil {
		return nil, fmt.Errorf("-public-url %q: give the address browsers use, such as https://traffic66.example.org or https://example.org:8443", v)
	}
	return u, nil
}

// Reverse lookups are part of every installation, at a fixed rate with a
// fixed cache; choosing the upstream server is a registered feature.
const (
	dnsDefaultRate = 20
	dnsDefaultTTL  = 120 * time.Second
)

// dnsOptions turns the -dns-upstream flag into the resolver's options. On
// an unregistered installation the flag is ignored for the system
// resolver, and named so the log can say so.
func dnsOptions(f serveFlags, registered bool) (dnsres.Options, []string) {
	opt := dnsres.Options{PerSecond: dnsDefaultRate, TTL: dnsDefaultTTL}
	if registered {
		opt.Upstream = f.dnsUpstream
		return opt, nil
	}
	if f.dnsUpstream != "" {
		return opt, []string{"-dns-upstream"}
	}
	return opt, nil
}

// defaultListen is the UDP collectors a serving installation opens.
const defaultListen = "sflow=:6343,netflow=:2055,ipfix=:4739"

// demoMarker marks a data directory as one the demo made. The demo opens
// every page with a published password, so it must never be pointed at an
// installation's own data: that would be its history, readable by anyone,
// with the registered pages open.
const demoMarker = ".demo"

// claimDemoDir lets the demo use dir if it is new, empty or already the
// demo's, and marks it; a directory with anything else in it is refused.
func claimDemoDir(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, demoMarker)); err == nil {
		return nil
	}
	if ents, err := os.ReadDir(dir); err == nil && len(ents) > 0 {
		return fmt.Errorf("%s already holds data that is not the demo's; the demo uses a published password and would open it to anyone. Use an empty directory (-data), or run \"traffic66 serve\" for real data", dir)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, demoMarker), []byte("created by traffic66 demo\n"), 0o600)
}

// archiveDir is the archive directory when one is asked for and the
// registration allows it (Enterprise, MSP); otherwise the flag is ignored
// and expired flow files are deleted as before.
func archiveDir(f serveFlags, lic *license.Checker) (string, bool) {
	if f.archive == "" || lic == nil {
		return "", false
	}
	st := lic.State()
	if !st.Registered() || st.Tier == license.TierStandard {
		return "", false
	}
	return f.archive, true
}

// parseMinFree reads -min-free: "auto", "0", a number of bytes, or a number
// with KB, MB, GB or TB.
func parseMinFree(v, dir string) (uint64, error) {
	v = strings.TrimSpace(v)
	if v == "" || strings.EqualFold(v, "auto") {
		return store.DefaultMinFree(dir), nil
	}
	mult := uint64(1)
	up := strings.ToUpper(v)
	for _, u := range []struct {
		s string
		m uint64
	}{{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"B", 1}} {
		if strings.HasSuffix(up, u.s) {
			mult, up = u.m, strings.TrimSpace(strings.TrimSuffix(up, u.s))
			break
		}
	}
	n, err := strconv.ParseFloat(up, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%q is not a size; use auto, 0, or a number with KB, MB, GB or TB", v)
	}
	return uint64(n * float64(mult)), nil
}

// storeHelp says what to do when the data cannot be opened. A directory in
// use by another traffic66, and data written by a newer version, already say
// so in their own message; anything else may be a damaged database.
func storeHelp(err error, dir string) string {
	msg := err.Error()
	if errors.Is(err, store.ErrInUse) || strings.Contains(msg, "in use by another") || strings.Contains(msg, "newer") {
		return ""
	}
	return "\nIf the data in " + dir + " is damaged (a full disk, a power cut, a copied directory):" +
		"\n  1. restore the latest snapshot: traffic66 restore -check FILE, then traffic66 restore -force -data " + dir + " FILE" +
		"\n     (the damaged directory is moved aside, never deleted)" +
		"\n  2. with no snapshot, move " + dir + " aside and start with an empty one; nothing is deleted, and the old files stay readable" +
		"\n  A running traffic66 on the same directory, or no free disk space, gives the same message: check those first."
}
