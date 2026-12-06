//go:build linux || darwin

package accuracy

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"net"
	"net/netip"
	"os"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/collector"
	"github.com/githubflyideas/traffic66/internal/encode"
	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/pipeline"
	"github.com/githubflyideas/traffic66/internal/store"
)

// loadSetup applies the program's memory rules (database share and the same
// soft limit for Go, each at least 256 MB) and skips machines too small for
// a load test, so an undersized runner is not mistaken for a product failure.
func loadSetup(t *testing.T) float64 {
	if os.Getenv("T66_LOAD") == "" {
		t.Skip("set T66_LOAD=1 to run the load test")
	}
	total := store.TotalMemory()
	if total < 1500<<20 {
		t.Skipf("load test needs at least 1.5 GB of memory; this machine has %d MB", total>>20)
	}
	frac := 0.10
	if v, err := strconv.ParseFloat(os.Getenv("T66_LOAD_MEMORY"), 64); err == nil {
		frac = v
	}
	if os.Getenv("GOMEMLIMIT") == "" {
		lim := int64(float64(total) * frac)
		if lim < 256<<20 {
			lim = 256 << 20
		}
		debug.SetMemoryLimit(lim)
	}
	return frac
}

func cpuTime() time.Duration {
	var ru syscall.Rusage
	syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return time.Duration(ru.Utime.Nano() + ru.Stime.Nano())
}

// TestLoadUDP sends IPFIX over UDP at the design rate and checks that
// nothing is dropped. Run with T66_LOAD=1 (optionally T66_LOAD_RATE, _SECS).
func TestLoadUDP(t *testing.T) {
	frac := loadSetup(t)
	rate, _ := strconv.Atoi(os.Getenv("T66_LOAD_RATE"))
	if rate == 0 {
		rate = 5000
	}
	secs, _ := strconv.Atoi(os.Getenv("T66_LOAD_SECS"))
	if secs == 0 {
		secs = 60
	}
	st, err := store.Open(store.Options{Dir: t.TempDir(), RawDays: 30, MemoryFraction: frac})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := pipeline.New(pipeline.Config{}, st, enrich.NewInventory(), enrich.NewASNDB(), enrich.NewThreats())
	c := collector.New(p)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go p.Run(ctx)
	l, err := c.Listen("127.0.0.1:0", "ipfix")
	if err != nil {
		t.Fatal(err)
	}
	go c.Serve(ctx, l)
	conn, err := net.Dial("udp", l.LocalAddr())
	if err != nil {
		t.Fatal(err)
	}
	rng := rand.New(rand.NewPCG(7, 8))
	const perMsg = 30
	msgs := rate / perMsg
	cpu0 := cpuTime()
	start := time.Now()
	var seq uint32
	sent := 0
	tick := time.NewTicker(time.Second / time.Duration(msgs))
	defer tick.Stop()
	for i := 0; i < msgs*secs; i++ {
		<-tick.C
		m := encode.NewIPFIX()
		if i%100 == 0 {
			m.AddTemplate(ipfixTmpl)
			m.AddTemplate(ipfixOpt)
			m.AddData(ipfixOpt.ID, []encode.Values{{encode.U(9, 4), encode.U(1, 4), encode.U(0, 4)}})
		}
		var recs []encode.Values
		for j := 0; j < perMsg; j++ {
			cl := netip.AddrFrom4([4]byte{10, 1, byte(rng.IntN(20)), byte(rng.IntN(250))})
			sv := netip.AddrFrom4([4]byte{byte(1 + rng.IntN(220)), byte(rng.IntN(256)), byte(rng.IntN(256)), byte(1 + rng.IntN(250))})
			pk := 1 + rng.IntN(30)
			recs = append(recs, encode.Values{encode.A(cl), encode.A(sv), encode.U(uint64(1024+rng.IntN(60000)), 2), encode.U([]uint64{443, 80, 53, 22, 8801}[rng.IntN(5)], 2),
				encode.U(6, 1), encode.U(uint64(pk*(40+rng.IntN(1460))), 8), encode.U(uint64(pk), 8), encode.U(1, 4), encode.U(2, 4)})
		}
		m.AddData(ipfixTmpl.ID, recs)
		conn.Write(m.IPFIX(uint32(time.Now().Unix()), seq, 9))
		seq += uint32(m.DataRecords())
		sent += perMsg
	}
	time.Sleep(3 * time.Second)
	el := time.Since(start)
	p.FlushRows()
	cpu := cpuTime() - cpu0
	got := p.Records.Load()
	t.Logf("sent %d records in %s (%.0f/s); pipeline saw %d, dropped %d, undecoded datagrams %d, lost per sequence %d",
		sent, el.Round(time.Second), float64(sent)/el.Seconds(), got, p.Dropped.Load(), l.Undecoded.Load(), c.Sources()[0].LostRecords)
	t.Logf("CPU %.0f%% of one core (including the sender)", cpu.Seconds()/el.Seconds()*100)
	logPeakMemory(t)
	if p.Dropped.Load() > 0 || got < uint64(sent) {
		t.Errorf("records were lost: sent %d, processed %d, dropped %d", sent, got, p.Dropped.Load())
	}
}

// TestLoadQueries bulk-loads hours of flows at the design rate and times
// the queries the UI makes. Run with T66_LOAD=1 T66_LOAD_HOURS=n
// (T66_LOAD_MEMORY sets the database's memory share, GOMEMLIMIT the Go one).
func TestLoadQueries(t *testing.T) {
	frac := loadSetup(t)
	hours, _ := strconv.Atoi(os.Getenv("T66_LOAD_HOURS"))
	if hours == 0 {
		hours = 1
	}
	dir := os.Getenv("T66_LOAD_DIR")
	if dir == "" {
		dir = t.TempDir()
	}
	st, err := store.Open(store.Options{Dir: dir, RawDays: 30, MemoryFraction: frac})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := pipeline.New(pipeline.Config{}, st, enrich.NewInventory(), enrich.NewASNDB(), enrich.NewThreats())
	rng := rand.New(rand.NewPCG(9, 10))
	end := time.Now().UTC().Truncate(time.Hour)
	begin := end.Add(-time.Duration(hours) * time.Hour)
	exp := netip.MustParseAddr("10.0.0.1")
	servers := make([]netip.Addr, 50000)
	for i := range servers {
		servers[i] = netip.AddrFrom4([4]byte{byte(1 + rng.IntN(220)), byte(rng.IntN(256)), byte(rng.IntN(256)), byte(1 + rng.IntN(250))})
	}
	spoofed := os.Getenv("T66_LOAD_SPOOFED") != "" // every remote address different, as in a spoofed flood
	// Each client talks to its own ~100 servers per hour, drawn from the
	// popular ones, as on real networks. T66_LOAD_UNIQUE=1 makes every flow a
	// new conversation (worst case).
	unique := os.Getenv("T66_LOAD_UNIQUE") != ""
	peersOf := map[netip.Addr][]netip.Addr{}
	t0 := time.Now()
	var n int
	for m := begin; m.Before(end); m = m.Add(time.Minute) {
		// one minute at the design rate, written in chunks as the live
		// pipeline does, so the test itself fits on small machines
		const chunk = 20000
		recs := make([]flow.Record, 0, chunk)
		for i := 0; i < 5000*60; i++ {
			ts := m.Add(time.Duration(rng.IntN(60000)) * time.Millisecond)
			cl := netip.AddrFrom4([4]byte{10, 1, byte(rng.IntN(20)), byte(rng.IntN(250))})
			// popular servers get most flows, like real traffic
			sv := servers[int(float64(len(servers))*rng.Float64()*rng.Float64()*rng.Float64())]
			if !unique && !spoofed {
				ps := peersOf[cl]
				if len(ps) < 100 {
					peersOf[cl] = append(ps, sv)
				} else {
					sv = ps[rng.IntN(len(ps))]
				}
			}
			if spoofed {
				sv = netip.AddrFrom4([4]byte{byte(1 + rng.IntN(220)), byte(rng.IntN(256)), byte(rng.IntN(256)), byte(1 + rng.IntN(250))})
			}
			pk := uint64(1 + rng.IntN(30))
			recs = append(recs, flow.Record{Start: ts.Add(-time.Duration(rng.IntN(30)) * time.Second), End: ts, Src: cl, Dst: sv,
				SrcPort: uint16(1024 + rng.IntN(60000)), DstPort: []uint16{443, 80, 53, 22, 8801}[rng.IntN(5)], Proto: 6,
				Bytes: pk * uint64(40+rng.IntN(1460)), Packets: pk, Mult: 100, Sampling: 100, SamplingKnown: true,
				InIf: 1, OutIf: 2, Exporter: exp, Source: flow.SrcIPFIX})
			if len(recs) == chunk || i == 5000*60-1 {
				p.Ingest(recs)
				p.FlushRows()
				n += len(recs)
				recs = recs[:0]
			}
		}
		p.FlushRollups() // the live pipeline flushes rollups every minute too
		if m.Minute() == 59 {
			if err := st.Seal(m.Add(2 * time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
	}
	p.FlushRollups()
	st.Seal(end.Add(time.Hour))
	load := time.Since(t0)
	u := st.Usage()
	logPeakMemory(t)
	t.Logf("loaded %d records (%d rows) over %d h in %s = %.0f records/s; disk %.2f GB (%.1f bytes/row)",
		n, p.Rows.Load(), hours, load.Round(time.Second), float64(n)/load.Seconds(), float64(u.DiskBytes)/1e9, float64(u.DiskBytes)/float64(p.Rows.Load()))

	timeIt := func(name string, f func() error) {
		t0 := time.Now()
		if err := f(); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		t.Logf("%-40s %6d ms", name, time.Since(t0).Milliseconds())
	}
	full := store.Query{From: end.Add(-24 * time.Hour), To: end}
	last1h := store.Query{From: end.Add(-time.Hour), To: end}
	host := []store.Filter{{Field: "ip", Value: "10.1.3.7"}}
	timeIt("24h totals (rollup)", func() error { _, e := st.Totals(full); return e })
	timeIt("24h series by app (rollup)", func() error { _, e := st.SeriesByApp(full, 6); return e })
	timeIt("24h top 66 clients (rollup)", func() error { _, e := st.TopN(full, "client", 66); return e })
	timeIt("24h top 66 ports (rollup)", func() error { _, e := st.TopN(full, "port", 66); return e })
	timeIt("1h totals (detail)", func() error { _, e := st.Totals(last1h); return e })
	timeIt("1h top 66 conversations (detail)", func() error { _, e := st.TopN(last1h, "conv", 66); return e })
	timeIt("1h series by app (detail)", func() error { _, e := st.SeriesByApp(last1h, 6); return e })
	full.Filters, last1h.Filters = host, host
	timeIt("1h one host: totals (detail)", func() error { _, e := st.Totals(last1h); return e })
	timeIt("one host, all loaded data: top 66 servers", func() error { _, e := st.TopN(full, "server", 66); return e })
	timeIt("one host, all loaded data: series", func() error { _, e := st.SeriesByApp(full, 6); return e })
	timeIt("latest 200 flow records (detail)", func() error { _, e := st.Records(last1h, 200); return e })
}

func logPeakMemory(t *testing.T) {
	runtime.GC()
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	t.Logf("Go heap in use after GC: %d MB (Go total from the OS: %d MB)", ms.HeapInuse>>20, ms.Sys>>20)
	if b, err := os.ReadFile("/proc/self/status"); err == nil {
		for _, l := range strings.Split(string(b), "\n") {
			if strings.HasPrefix(l, "VmHWM") {
				t.Logf("peak memory (resident): %s", strings.TrimSpace(strings.TrimPrefix(l, "VmHWM:")))
			}
		}
	}
}

// TestLoadSFlow sends sFlow over UDP as Nexus switches do (expanded samples,
// interface numbers above 2^24) from many agents at once, and checks that
// every sample is processed and every interface's traffic is stored under
// it. Run with T66_LOAD=1 (T66_LOAD_RATE samples/s, _SECS, _AGENTS).
// T66_LOAD_TAIL seconds at a tenth of the rate follow, as after a peak:
// with a rate past what the machine processes, the samples dropped are
// carried by the ones that come after, and the totals are checked.
func TestLoadSFlow(t *testing.T) {
	frac := loadSetup(t)
	env := func(k string, d int) int {
		if v, err := strconv.Atoi(os.Getenv(k)); err == nil && v > 0 {
			return v
		}
		return d
	}
	rate, secs, agents := env("T66_LOAD_RATE", 5000), env("T66_LOAD_SECS", 60), env("T66_LOAD_AGENTS", 20)
	tail, _ := strconv.Atoi(os.Getenv("T66_LOAD_TAIL"))
	st, err := store.Open(store.Options{Dir: t.TempDir(), RawDays: 30, MemoryFraction: frac})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	p := pipeline.New(pipeline.Config{}, st, enrich.NewInventory(), enrich.NewASNDB(), enrich.NewThreats())
	c := collector.New(p)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ran := make(chan struct{})
	go func() { p.Run(ctx); close(ran) }()
	l, err := c.Listen("127.0.0.1:0", "sflow")
	if err != nil {
		t.Fatal(err)
	}
	go c.Serve(ctx, l)
	conn, err := net.Dial("udp", l.LocalAddr())
	if err != nil {
		t.Fatal(err)
	}
	// 48 Ethernet ports and 4 port-channels a switch, NX-OS numbering
	var ifs []uint32
	for i := uint32(0); i < 48; i++ {
		ifs = append(ifs, 0x1a000000+i<<9)
	}
	for i := uint32(0); i < 4; i++ {
		ifs = append(ifs, 0x16000000+i)
	}
	type key struct {
		agent int
		index uint32
	}
	truth := map[key]float64{}
	seqs := map[key]uint32{}
	dseq := make([]uint32, agents)
	rng := rand.New(rand.NewPCG(11, 12))
	const perDgram, sampling = 7, 4096
	agentAddr := func(a int) netip.Addr { return netip.AddrFrom4([4]byte{10, 9, byte(a >> 8), byte(a)}) }
	cpu0 := cpuTime()
	start := time.Now()
	sent, dgrams := 0, 0
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for n, want := 0, 0; n < (secs+tail)*100; n++ {
		<-tick.C
		if n < secs*100 {
			want += rate / 100
		} else {
			want += rate / 1000
		}
		for sent < want {
			a := rng.IntN(agents)
			samples := make([][]byte, 0, perDgram)
			for j := 0; j < perDgram; j++ {
				k := key{a, ifs[rng.IntN(len(ifs))]}
				ip := 46 + rng.IntN(1500-46+1)
				truth[k] += float64(ip+18) * sampling
				seqs[k]++
				hdr, _ := encode.Frame(clients[rng.IntN(len(clients))], servers[rng.IntN(len(servers))], uint16(1024+rng.IntN(60000)), 443, 6, 0, ip, 0x18)
				samples = append(samples, nexusSample(seqs[k], k.index, sampling, uint32(ip+18), hdr))
			}
			dseq[a]++
			conn.Write(nexusDatagram(agentAddr(a), dseq[a], samples))
			sent += perDgram
			dgrams++
		}
	}
	time.Sleep(3 * time.Second)
	el := time.Since(start)
	cpu := cpuTime() - cpu0
	cancel()
	<-ran
	got := p.Records.Load()
	var lost uint64
	for _, s := range c.Sources() {
		lost += s.LostRecords
	}
	t.Logf("sent %d samples in %d datagrams from %d agents (%d data sources) in %s (%.0f samples/s); pipeline saw %d, dropped %d (carried %d), undecoded datagrams %d, lost per sequence %d",
		sent, dgrams, agents, len(truth), el.Round(time.Second), float64(sent)/el.Seconds(), got, p.Dropped.Load(), p.Carried.Load(), l.Undecoded.Load(), lost)
	t.Logf("CPU %.0f%% of one core (including the sender)", cpu.Seconds()/el.Seconds()*100)
	logPeakMemory(t)
	if tail == 0 && (p.Dropped.Load() > 0 || got < uint64(sent)) {
		t.Errorf("samples were lost: sent %d, processed %d, dropped %d", sent, got, p.Dropped.Load())
	}
	rows, err := st.DB.Query(`SELECT val, sum(wire)::DOUBLE FROM r_dim WHERE dim IN ('obsif', 'obsunk') GROUP BY val`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	stored := map[string]float64{}
	for rows.Next() {
		var v string
		var w float64
		if err := rows.Scan(&v, &w); err != nil {
			t.Fatal(err)
		}
		stored[v] = w
	}
	var all, sum, worst float64
	for k, w := range truth {
		name := fmt.Sprintf("%s/%d", agentAddr(k.agent), k.index)
		e := math.Abs(stored[name]-w) / w
		worst = math.Max(worst, e)
		if e > 0.05 && tail == 0 {
			t.Errorf("%s: stored %.0f bytes, generated %.0f", name, stored[name], w)
		}
		all += w
		sum += stored[name]
		delete(stored, name)
	}
	t.Logf("per interface: largest error %.3f%%", worst*100)
	if len(stored) != 0 {
		t.Errorf("traffic stored under %d interfaces the switches do not have", len(stored))
	}
	check(t, "all interfaces", sum, all, 0.01)
}
