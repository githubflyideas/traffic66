//go:build linux || darwin

package accuracy

import (
	"net/netip"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/loadgen"
	"github.com/githubflyideas/traffic66/internal/pipeline"
	"github.com/githubflyideas/traffic66/internal/store"
)

// egressGen is the router of the load runs, with its events: a BGP change
// half an hour in, a 40G NTP reflection against one VIP for 15 minutes
// after an hour, and three VIPs talking to a bad address all along.
func egressGen(begin time.Time, thin int) *loadgen.Gen {
	g := loadgen.New(loadgen.Config{Seed: 66, Thin: thin})
	g.Shifts = []loadgen.Shift{{At: begin.Add(30 * time.Minute), From: 1, To: 2}}
	g.DDoS = []loadgen.DDoS{{From: begin.Add(60 * time.Minute), To: begin.Add(75 * time.Minute), Victim: g.VIP(7, 3),
		Gbps: 40, SrcPort: 123, PktSize: 468, Reflectors: 20000}}
	g.Contacts = []loadgen.Contact{{From: begin, To: begin.Add(1000 * time.Hour), Bad: g.External(4000, 77),
		VIPs: []netip.Addr{g.VIP(1, 1), g.VIP(20, 2), g.VIP(150, 3)}, Port: 4444}}
	return g
}

// TestEgressLoad loads T66_EGRESS_MIN minutes (default 10) of the egress
// router into T66_EGRESS_DIR at the full 300G rate thinned by
// T66_EGRESS_THIN (default 1), through the real pipeline, and reports how
// fast the store took it and how big everything is.
func TestEgressLoad(t *testing.T) {
	dir := os.Getenv("T66_EGRESS_DIR")
	if dir == "" {
		t.Skip("set T66_EGRESS_DIR")
	}
	frac := loadSetup(t)
	mins, _ := strconv.Atoi(os.Getenv("T66_EGRESS_MIN"))
	if mins == 0 {
		mins = 10
	}
	thin, _ := strconv.Atoi(os.Getenv("T66_EGRESS_THIN"))
	if thin == 0 {
		thin = 1
	}
	st, err := store.Open(store.Options{Dir: dir, RawDays: 30, MemoryFraction: frac})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// the run ends at the last full hour, so the hours are settled
	end := time.Now().UTC().Truncate(time.Hour)
	begin := end.Add(-time.Duration(mins) * time.Minute)
	g := egressGen(begin, thin)
	inv := enrich.NewInventory()
	inv.Parse(g.Inventory())
	asn, err := enrich.LoadTable(strings.NewReader(g.ASNTable()))
	if err != nil {
		t.Fatal(err)
	}
	p := pipeline.New(pipeline.Config{MinuteDimsFrom: begin.Add(-time.Hour)}, st, inv, asn, enrich.NewThreats())
	t0 := time.Now()
	cpu0 := cpuTime()
	var n int
	var gen time.Duration
	for m := begin; m.Before(end); m = m.Add(time.Minute) {
		g0 := time.Now()
		var chunks [][]flow.Record
		k, _ := g.Minute(m, 20000, func(r []flow.Record) { chunks = append(chunks, r) })
		gen += time.Since(g0)
		for _, c := range chunks {
			p.Ingest(c)
			p.FlushRows()
		}
		n += k
		p.FlushRollups()
		if m.Minute() == 59 {
			if err := st.Seal(m.Add(2 * time.Minute)); err != nil {
				t.Fatal(err)
			}
		}
		if (m.Sub(begin)/time.Minute)%10 == 9 {
			el := time.Since(t0) - gen
			t.Logf("%s: %d records, store %.0f records/s (generator excluded)", m.Format("15:04"), n, float64(n)/el.Seconds())
		}
	}
	p.FlushRollups()
	if err := st.Seal(end.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	el := time.Since(t0)
	u := st.Usage()
	t.Logf("loaded %d records (thin %d) in %s, generator %s; store %.0f records/s; CPU %.0f%% of one core",
		n, thin, el.Round(time.Second), gen.Round(time.Second), float64(n)/(el-gen).Seconds(), (cpuTime()-cpu0).Seconds()/el.Seconds()*100)
	t.Logf("disk %.2f GB, %.1f bytes/record", float64(u.DiskBytes)/1e9, float64(u.DiskBytes)/float64(n))
	for _, q := range []string{"r_ts", "r_dim", "r_host", "r_ts_if", "r_dim_if", "r_conv"} {
		var c int64
		st.DB.QueryRow(`SELECT count(*) FROM ` + q).Scan(&c)
		t.Logf("%-9s %12d rows", q, c)
	}
	logPeakMemory(t)
}
