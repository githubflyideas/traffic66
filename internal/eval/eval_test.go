package eval

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/detect"
	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/flow"
	"github.com/githubflyideas/traffic66/internal/pipeline"
	"github.com/githubflyideas/traffic66/internal/sim"
	"github.com/githubflyideas/traffic66/internal/store"
)

// rates are the sampling rates every event is seen through: an unsampled
// firewall, a router at 1:1000 and a switch at 1:4096.
var rates = []int{1, 1000, 4096}

const (
	hours      = 6                            // of today's normal traffic, with the events in it
	firstEvent = 5*time.Hour + 50*time.Minute // before the end
	slot       = 8 * time.Minute              // between the starts of two events
)

// backgroundActor is the demo's own internet scanner, which knocks on the
// public website all day; findings about it are right, and not the eval's.
var backgroundActor = "192.0.2.66"

// result is how one event fared at one rate.
type result struct {
	Event string   `json:"event"`
	Kind  string   `json:"kind"`
	Level string   `json:"level"`
	Neg   bool     `json:"negative,omitempty"`
	Hit   bool     `json:"hit"`             // positive: reported as its kind
	Other []string `json:"other,omitempty"` // further findings about its hosts
}

type rateCard struct {
	Rate       int      `json:"rate"`
	Results    []result `json:"results"`
	Background []string `json:"background_false_findings"` // about none of the events
	Hours      float64  `json:"hours"`
	Seconds    float64  `json:"seconds"`
}

type scorecard struct {
	Dataset string     `json:"dataset"`
	Rates   []rateCard `json:"rates"`
}

// TestEval runs the labelled set at every rate and holds the result to
// the recorded baseline: an event found before must still be found, and
// a negative event or normal traffic must raise nothing.
func TestEval(t *testing.T) {
	if testing.Short() {
		t.Skip("simulates a day of traffic three times")
	}
	cards := make([]rateCard, len(rates))
	t.Run("rate", func(t *testing.T) {
		for i, r := range rates {
			t.Run(fmt.Sprint(r), func(t *testing.T) {
				t.Parallel()
				cards[i] = runRate(t, r)
			})
		}
	})
	if t.Failed() {
		return
	}
	sc := scorecard{Dataset: datasetVersion, Rates: cards}
	md := sc.markdown()
	t.Log("\n" + md)
	if dir := os.Getenv("T66_EVAL_OUT"); dir != "" {
		js, _ := json.MarshalIndent(sc, "", "  ")
		if err := os.WriteFile(filepath.Join(dir, "scorecard.json"), js, 0o644); err != nil {
			t.Error(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "scorecard.md"), []byte(md), 0o644); err != nil {
			t.Error(err)
		}
	}
	sc.check(t)
}

// clock is the end of the simulated day: today at 10:00 UTC, so every run
// draws the same traffic (see detect's testClock).
func clock() time.Time { return time.Now().UTC().Truncate(24 * time.Hour).Add(10 * time.Hour) }

func runRate(t *testing.T, rate int) rateCard {
	began := time.Now()
	st, err := store.Open(store.Options{Dir: t.TempDir(), RawDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	inv := enrich.NewInventory()
	if err := inv.Parse(sim.Inventory()); err != nil {
		t.Fatal(err)
	}
	asn, err := enrich.LoadTable(strings.NewReader(sim.ASNTable() + llmOrg.String() + "\t" + llmOrg.String() + "\t64999\tUS\tDemo OpenAI\n"))
	if err != nil {
		t.Fatal(err)
	}
	thr := enrich.NewThreats()
	c2, scan := sim.ThreatList()
	thr.Add("c2", strings.NewReader(c2))
	thr.Add("scanner", strings.NewReader(scan))
	p := pipeline.New(pipeline.Config{}, st, inv, asn, thr)
	now := clock()

	// what the events would look like to an exporter at this rate, in
	// time order, so they reach the pipeline as live traffic would
	es := events()
	rng := rand.New(rand.NewPCG(uint64(rate), 66))
	var inj []flow.Record
	for i, e := range es {
		inj = append(inj, emit(rng, rate, e.gen(now.Add(-firstEvent+time.Duration(i)*slot)))...)
	}
	sort.SliceStable(inj, func(i, j int) bool { return inj[i].Start.Before(inj[j].Start) })

	// a normal day a week ago, to learn from, then today with the events
	week := 7 * 24 * time.Hour
	old := sim.New(now, 6)
	old.SessionScale = 40
	n := 0
	old.Backfill(now.Add(-24*time.Hour-week), now.Add(-week), false, func(r []flow.Record, _ []flow.IfCounters) {
		p.Ingest(r)
		if n++; n%60 == 0 {
			p.FlushRows()
		}
	})
	t0 := now.Add(-hours * time.Hour)
	minute := 0
	sim.New(now, 7).Backfill(t0, now.Add(-time.Minute), false, func(r []flow.Record, _ []flow.IfCounters) {
		minute++
		upto := t0.Add(time.Duration(minute) * time.Minute)
		k := sort.Search(len(inj), func(i int) bool { return !inj[i].Start.Before(upto) })
		p.Ingest(append(r, inj[:k]...))
		inj = inj[k:]
		if n++; n%30 == 0 {
			p.FlushRows()
		}
	})
	p.Ingest(inj)
	p.FlushRows()
	p.FlushRollups()
	if err := st.Seal(now); err != nil {
		t.Fatal(err)
	}
	d := detect.New(st, inv, detect.Config{})
	d.CatchUp(now)
	if e := d.Status().Error; e != "" {
		t.Fatal(e)
	}
	fs, err := st.Findings(store.FindingQuery{From: now.Add(-48 * time.Hour), To: now.Add(time.Hour)})
	if err != nil {
		t.Fatal(err)
	}
	card := score(es, now, fs)
	card.Rate, card.Hours, card.Seconds = rate, hours, time.Since(began).Round(time.Second).Seconds()
	return card
}

// emit is what an exporter at 1:rate reports of cs. Unsampled, every
// connection is one record; sampled, every packet kept is one record
// of its own, as sFlow reports them.
func emit(r *rand.Rand, rate int, cs []conn) []flow.Record {
	exp, src := sim.Firewall, flow.SrcIPFIX
	if rate > 1 {
		exp, src = sim.Switch, flow.SrcSFlow
	}
	var out []flow.Record
	for _, c := range cs {
		rec := flow.Record{Src: c.src, Dst: c.dst, SrcPort: c.sport, DstPort: c.dport, Proto: c.proto, TCPFlags: c.flags,
			L2: true, Sampling: uint32(rate), Mult: float64(rate), SamplingKnown: true, Exporter: exp, Source: src, Direction: 255}
		if rate == 1 {
			rec.Start, rec.End = c.at, c.at.Add(c.dur)
			rec.Packets, rec.Bytes = uint64(c.pkts), uint64(c.pkts*c.frame)
			out = append(out, rec)
			continue
		}
		if c.pkts > 1 {
			rec.TCPFlags = psh // a packet from the middle of the connection
		}
		for range draws(r, c.pkts, rate) {
			at := c.at
			if c.dur > 0 {
				at = at.Add(time.Duration(r.Int64N(int64(c.dur))))
			}
			x := rec
			x.Start, x.End, x.Packets, x.Bytes = at, at, 1, uint64(c.frame)
			out = append(out, x)
		}
	}
	return out
}

// owns says whether a finding is about one of e's own hosts.
func (e event) owns(f store.Finding) bool {
	mine := slices.Clone(e.also)
	if e.src.IsValid() {
		mine = append(mine, e.src)
	} else {
		mine = append(mine, e.dst)
	}
	for _, a := range mine {
		if s := a.String(); f.Src == s || f.Dst == s {
			return true
		}
	}
	return false
}

// hits says whether f reports e as what it is.
func (e event) hits(f store.Finding) bool {
	return f.Kind == e.kind && (!e.src.IsValid() || f.Src == e.src.String()) && (!e.dst.IsValid() || f.Dst == e.dst.String())
}

func score(es []event, now time.Time, fs []store.Finding) rateCard {
	var c rateCard
	used := make([]bool, len(fs))
	for i, e := range es {
		from := now.Add(-firstEvent + time.Duration(i)*slot)
		to := from.Add(e.dur)
		r := result{Event: e.name, Kind: e.kind, Level: e.level, Neg: e.neg}
		for j, f := range fs {
			if !e.owns(f) || !f.First.Before(to.Add(30*time.Minute)) || f.Last.Before(from.Add(-10*time.Minute)) {
				continue
			}
			used[j] = true
			if !e.neg && e.hits(f) {
				r.Hit = true
				continue
			}
			r.Other = append(r.Other, describe(f))
		}
		sort.Strings(r.Other)
		r.Other = slices.Compact(r.Other)
		c.Results = append(c.Results, r)
	}
	for j, f := range fs {
		if !used[j] && f.Src != backgroundActor && f.Dst != backgroundActor {
			c.Background = append(c.Background, describe(f))
		}
	}
	return c
}

func describe(f store.Finding) string {
	s := f.Kind + " " + f.Src
	if f.Dst != "" {
		s += "→" + f.Dst
	}
	return strings.TrimSpace(s + " " + f.Port)
}

// kinds sums up findings by kind: "12 scan".
func kinds(fs []string) string {
	n := map[string]int{}
	var order []string
	for _, f := range fs {
		k, _, _ := strings.Cut(f, " ")
		if n[k]++; n[k] == 1 {
			order = append(order, k)
		}
	}
	for i, k := range order {
		order[i] = fmt.Sprintf("%d %s", n[k], k)
	}
	return strings.Join(order, ", ")
}

// falseFindings counts findings about negative events and about normal
// traffic.
func (c rateCard) falseFindings() int {
	n := len(c.Background)
	for _, r := range c.Results {
		if r.Neg {
			n += len(r.Other)
		}
	}
	return n
}

func label(rate int) string {
	if rate == 1 {
		return "unsampled"
	}
	return fmt.Sprintf("1:%d", rate)
}

func (sc scorecard) markdown() string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Detection eval, labelled set %s\n\n", sc.Dataset)
	fmt.Fprintf(&b, "%d hours of the demo network with %d labelled events, through each sampling rate.\n\n", hours, len(sc.Rates[0].Results))
	b.WriteString("| | ")
	for _, c := range sc.Rates {
		b.WriteString(label(c.Rate) + " | ")
	}
	b.WriteString("\n|---|")
	b.WriteString(strings.Repeat("---|", len(sc.Rates)))
	b.WriteString("\n")
	row := func(name string, f func(rateCard) string) {
		b.WriteString("| " + name + " | ")
		for _, c := range sc.Rates {
			b.WriteString(f(c) + " | ")
		}
		b.WriteString("\n")
	}
	row("attacks found", func(c rateCard) string {
		hit, all := 0, 0
		for _, r := range c.Results {
			if !r.Neg {
				all++
				if r.Hit {
					hit++
				}
			}
		}
		return fmt.Sprintf("%d / %d", hit, all)
	})
	row("false findings (negatives + normal traffic)", func(c rateCard) string { return fmt.Sprint(c.falseFindings()) })
	row("run time", func(c rateCard) string { return fmt.Sprintf("%.0f s", c.Seconds) })
	b.WriteString("\n| event | kind | ")
	for _, c := range sc.Rates {
		b.WriteString(label(c.Rate) + " | ")
	}
	b.WriteString("\n|---|---|" + strings.Repeat("---|", len(sc.Rates)) + "\n")
	for i, r := range sc.Rates[0].Results {
		kind := r.Kind
		if r.Neg {
			kind = "not " + kind
		}
		fmt.Fprintf(&b, "| %s | %s | ", r.Event, kind)
		for _, c := range sc.Rates {
			x := c.Results[i]
			cell := "—"
			switch {
			case x.Neg && len(x.Other) == 0:
				cell = "quiet ✓"
			case x.Neg:
				cell = "✗ " + strings.Join(x.Other, ", ")
			case x.Hit:
				cell = "found ✓"
			}
			if !x.Neg && len(x.Other) > 0 {
				cell += " (+ " + kinds(x.Other) + ")"
			}
			b.WriteString(cell + " | ")
		}
		b.WriteString("\n")
	}
	for _, c := range sc.Rates {
		for _, f := range c.Background {
			fmt.Fprintf(&b, "\nfalse finding in normal traffic at %s: %s", label(c.Rate), f)
		}
	}
	return b.String()
}

// baseline is what testdata/baseline.json records: the dataset and, per
// rate, the events that were found.
type baseline struct {
	Dataset string              `json:"dataset"`
	Found   map[string][]string `json:"found"`
}

func (sc scorecard) baseline() baseline {
	b := baseline{Dataset: sc.Dataset, Found: map[string][]string{}}
	for _, c := range sc.Rates {
		found := []string{}
		for _, r := range c.Results {
			if r.Hit {
				found = append(found, r.Event)
			}
		}
		b.Found[label(c.Rate)] = found
	}
	return b
}

// check fails on a false finding, and on an event the baseline found and
// this run did not. A run that finds more says so, and records itself as
// the new baseline when T66_EVAL_UPDATE is set.
func (sc scorecard) check(t *testing.T) {
	for _, c := range sc.Rates {
		if n := c.falseFindings(); n > 0 {
			t.Errorf("%s: %d false findings", label(c.Rate), n)
		}
	}
	const path = "testdata/baseline.json"
	now := sc.baseline()
	var was baseline
	raw, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(raw, &was)
	}
	if err != nil || was.Dataset != sc.Dataset {
		t.Logf("no baseline for labelled set %s yet", sc.Dataset)
	} else {
		for rate, found := range was.Found {
			for _, e := range found {
				if !slices.Contains(now.Found[rate], e) {
					t.Errorf("%s: %q is no longer found", rate, e)
				}
			}
			if more := len(now.Found[rate]) - len(found); more > 0 && !t.Failed() {
				t.Logf("%s: better than the baseline by %d events", rate, more)
			}
		}
	}
	if os.Getenv("T66_EVAL_UPDATE") != "" && !t.Failed() {
		js, _ := json.MarshalIndent(now, "", "  ")
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append(js, '\n'), 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("baseline recorded in %s", path)
	}
}
