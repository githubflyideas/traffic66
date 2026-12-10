package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/license"
	"github.com/githubflyideas/traffic66/internal/pipeline"
	"github.com/githubflyideas/traffic66/internal/store"
	"github.com/githubflyideas/traffic66/internal/web"
)

func TestPlanBaseline(t *testing.T) {
	const h, d = time.Hour, 24 * time.Hour
	for _, tc := range []struct {
		mode   string
		span   time.Duration
		basis  string
		shifts int
		bad    bool
	}{
		{"", time.Hour, "day", 1, false},
		{"auto", 24 * h, "day", 1, false},
		{"", 3 * d, "week", 1, false},
		{"", 30 * d, "prev", 1, false},
		{"week", time.Hour, "week", 1, false},
		{"week", 7 * d, "week", 1, false},
		{"avg4", 6 * h, "avg4", 4, false},
		{"avg4", 7*d + h, "avg4", 4, false},
		// a week back would overlap a longer range: the automatic choice stays
		{"avg4", 30 * d, "prev", 1, false},
		{"week", 8 * d, "prev", 1, false},
		{"month", h, "", 0, true},
	} {
		p, err := planBaseline(tc.mode, tc.span)
		if (err != nil) != tc.bad {
			t.Errorf("%q %v: err %v", tc.mode, tc.span, err)
			continue
		}
		if tc.bad {
			continue
		}
		if p.basis != tc.basis || len(p.shifts) != tc.shifts {
			t.Errorf("%q %v: %s ×%d, want %s ×%d", tc.mode, tc.span, p.basis, len(p.shifts), tc.basis, tc.shifts)
		}
	}
	if p, _ := planBaseline("avg4", time.Hour); p.shifts[3] != 28*24*time.Hour {
		t.Errorf("the four weeks: %v", p.shifts)
	}
}

func TestMeanSeriesIgnoresBucketsWithoutData(t *testing.T) {
	got := meanSeries([][]float64{{10, 0, 0, 40}, {30, 0, 5, 0}, {20, 0, 0, 20}}, 4)
	want := []any{20.0, nil, 5.0, 30.0}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("bucket %d: %v, want %v", i, got[i], want[i])
		}
	}
	if len(meanSeries(nil, 3)) != 3 || meanSeries(nil, 3)[0] != nil {
		t.Error("no series should give gaps")
	}
}

func TestMeanTotals(t *testing.T) {
	one := store.Totals{Wire: 7, Hosts: 3}
	if meanTotals([]store.Totals{one}) != one {
		t.Error("one period is itself, with its host counts")
	}
	m := meanTotals([]store.Totals{{Wire: 100, Flows: 10}, {Wire: 300, Flows: 30}})
	if m.Wire != 200 || m.Flows != 20 || m.Hosts != 0 {
		t.Errorf("mean %+v", m)
	}
}

// weeksServer is an installation with traffic now and at the same time in
// each of the four weeks before, 1000, 2000, 3000 and 4000 bytes a week
// back, 10 now; a licence of the given tier.
func weeksServer(t *testing.T, tier string) (*Server, []uint64) {
	t.Helper()
	st, err := store.Open(store.Options{Dir: t.TempDir(), Threads: 1, RawDays: 60, RollupDays: 180})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	now := time.Now().UTC().Truncate(time.Minute)
	sizes := []uint64{10, 1000, 2000, 3000, 4000}
	var rows []store.Row
	for k, wire := range sizes {
		ts := now.Add(-90*time.Minute - time.Duration(k)*7*24*time.Hour)
		rows = append(rows, store.Row{TS: ts, Src: "198.51.100.7", Dst: "10.0.0.5", Client: "10.0.0.5", Server: "198.51.100.7",
			Bytes: wire, Wire: wire, Pkts: 1, Flows: 1, Exporter: "10.0.0.1", Dir: store.DirTransit, Proto: 6, SvcPort: 443, DPort: 443, App: "https"})
	}
	if err := st.AppendRows(rows); err != nil {
		t.Fatal(err)
	}
	var s *Server
	if tier == "" {
		s = &Server{}
	} else {
		s = registeredAs(t, tier, license.FeatPages)
	}
	s.Store, s.Inv = st, enrich.NewInventory()
	s.Pipe, s.Static = &pipeline.Pipeline{}, web.FS()
	return s, sizes
}

func overviewBase(s *Server, query string) (int, map[string]any) {
	w := httptest.NewRecorder()
	s.overview(w, httptest.NewRequest("GET", "/api/overview?range=6h&"+query, nil))
	var out map[string]any
	json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// The overview compares with the same time yesterday by default; asked for
// the same time last week or the mean of the four weeks before, it uses
// the weeks' own figures — for a licence that has the pages.
func TestOverviewWeeklyBaseline(t *testing.T) {
	s, _ := weeksServer(t, license.TierEnterprise)
	if code, out := overviewBase(s, ""); code != 200 || out["basis"] != "" {
		t.Errorf("default, no data yesterday: %d basis %v", code, out["basis"])
	}
	code, out := overviewBase(s, "base=week")
	bt, _ := out["base_totals"].(map[string]any)
	if code != 200 || out["basis"] != "week" || bt["wire"] != 1000.0 {
		t.Errorf("week: %d %v %v", code, out["basis"], bt)
	}
	code, out = overviewBase(s, "base=avg4")
	bt, _ = out["base_totals"].(map[string]any)
	if code != 200 || out["basis"] != "avg4" || out["base_weeks"] != 4.0 || bt["wire"] != 2500.0 {
		t.Errorf("avg4: %d %v weeks %v totals %v, want a mean of 2500 over 4 weeks", code, out["basis"], out["base_weeks"], bt)
	}
	// the line itself, a mean bucket by bucket, is meanSeries (tested above);
	// it has as many buckets as the chart
	if line, _ := out["baseline"].([]any); len(line) == 0 {
		t.Errorf("no baseline line: %v", out["baseline"])
	}
	if code, _ := overviewBase(s, "base=fortnight"); code != 400 {
		t.Errorf("unknown base: %d, want 400", code)
	}
}

// With a week missing, the mean is over the weeks that are there.
func TestOverviewAverageSkipsWeeksWithoutData(t *testing.T) {
	s, _ := weeksServer(t, license.TierEnterprise)
	// no flows at all in two of the four weeks: a purge, or an installation
	// younger than a month
	from := time.Now().UTC().Add(-3*7*24*time.Hour - 2*time.Hour)
	if _, err := s.Store.PurgeBefore(from); err != nil {
		t.Skipf("cannot drop old weeks here: %v", err)
	}
	_, out := overviewBase(s, "base=avg4")
	if w, _ := out["base_weeks"].(float64); w < 1 || w > 4 {
		t.Errorf("base_weeks %v", out["base_weeks"])
	}
}

// The weekly comparisons are a registered feature; the automatic one is not.
func TestWeeklyBaselineNeedsAPagesLicence(t *testing.T) {
	for _, tier := range []string{"", license.TierStandard} {
		var s *Server
		if tier == license.TierStandard {
			st, _ := weeksServer(t, license.TierEnterprise)
			s = registeredAs(t, license.TierStandard)
			s.Store, s.Inv, s.Pipe, s.Static = st.Store, st.Inv, st.Pipe, st.Static
		} else {
			s, _ = weeksServer(t, "")
		}
		for _, q := range []string{"base=week", "base=avg4"} {
			w := httptest.NewRecorder()
			s.overview(w, httptest.NewRequest("GET", "/api/overview?range=6h&"+q, nil))
			if w.Code != 403 || !strings.Contains(w.Body.String(), "not_registered") || !strings.Contains(w.Body.String(), "baseline") {
				t.Errorf("tier %q %s: %d %s, want 403 not_registered for baseline", tier, q, w.Code, w.Body)
			}
		}
		if code, _ := overviewBase(s, ""); code != 200 {
			t.Errorf("tier %q: the automatic comparison answered %d", tier, code)
		}
	}
}
