package api

import (
	"net/http"
	"strconv"
	"time"

	"github.com/githubflyideas/traffic66/internal/detect"
	"github.com/githubflyideas/traffic66/internal/enrich"
)

// The traffic limits: what each "watch" line of the inventory stands at
// now, a trial of a limit on the last days, and a suggestion for one.
// All three belong to the registered pages with the findings they make.

type watchCached struct {
	at  time.Time
	out []watchOut
}

type watchOut struct {
	Line    string           `json:"line"`
	Target  string           `json:"target"`
	Product string           `json:"product,omitempty"`
	Addrs   int              `json:"addrs"`
	Dir     string           `json:"dir"`
	For     int              `json:"for"` // minutes
	Max     float64          `json:"max_bps,omitempty"`
	Min     float64          `json:"min_bps,omitempty"`
	Surge   float64          `json:"surge_pct,omitempty"`
	Drop    float64          `json:"drop_pct,omitempty"`
	Rules   []detect.Verdict `json:"rules"`
	At      int64            `json:"at"` // the end of the window judged, ms
}

func watchLineOf(w enrich.Watch) watchOut {
	return watchOut{Line: w.Line(), Target: w.Target, Product: w.Product, Addrs: len(w.Addrs), Dir: w.Dir, For: int(w.For / time.Minute),
		Max: w.Max, Min: w.Min, Surge: w.Surge * 100, Drop: w.Drop * 100}
}

// GET /api/watches: every watch line with where each of its limits stands
// at the last settled minute, and why one is not judged when it is not.
func (s *Server) watches(w http.ResponseWriter, r *http.Request) {
	if s.Det == nil {
		writeJSON(w, http.StatusOK, map[string]any{"watches": []watchOut{}})
		return
	}
	s.watchMu.Lock()
	defer s.watchMu.Unlock()
	key := s.Inv.Text()
	if c, ok := s.watchCache[key]; ok && time.Since(c.at) < 30*time.Second {
		writeJSON(w, http.StatusOK, map[string]any{"watches": c.out})
		return
	}
	end := time.Now().UTC().Add(-s.Det.Cfg.Lag).Truncate(time.Minute)
	out := []watchOut{}
	for _, wt := range s.Inv.Watches() {
		o := watchLineOf(wt)
		o.At = end.UnixMilli()
		vs, err := s.Det.Judge(wt, end)
		if err != nil {
			fail(w, err)
			return
		}
		o.Rules = vs
		out = append(out, o)
	}
	s.watchCache = map[string]watchCached{key: {time.Now(), out}}
	writeJSON(w, http.StatusOK, map[string]any{"watches": out, "paid": s.Det.Paid == nil || s.Det.Paid()})
}

// POST /api/watches/test {"line": "Shop min=20M drop=50% for=10m", "days": 7}
// plays the limits through the last days and says when they would have
// spoken. Nothing is saved.
func (s *Server) watchTest(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Line string `json:"line"`
		Days int    `json:"days"`
	}
	if s.Det == nil {
		fail(w, unavailable("traffic limits are not available on this installation"))
		return
	}
	if err := decodeJSON(w, r, 1<<12, &in, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	wt, err := s.Inv.ParseWatchLine(in.Line)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_watch", map[string]any{"message": err.Error()})
		return
	}
	if !s.watchBusy.CompareAndSwap(false, true) {
		writeErr(w, http.StatusTooManyRequests, "trial_busy", nil)
		return
	}
	defer s.watchBusy.Store(false)
	res, err := s.Det.Backtest(wt, in.Days, time.Now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"watch": watchLineOf(wt), "result": res})
}

// GET /api/watches/suggest?target=Shop&dir=total&days=30 proposes a
// ceiling and a floor from how the traffic has actually run.
func (s *Server) watchSuggest(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	dir := q.Get("dir")
	if dir == "" {
		dir = "total"
	}
	if s.Det == nil {
		fail(w, unavailable("traffic limits are not available on this installation"))
		return
	}
	if dir != "in" && dir != "out" && dir != "total" {
		writeErrMsg(w, http.StatusBadRequest, "bad_request", "dir must be in, out or total")
		return
	}
	wt, err := s.Inv.ParseWatchLine(q.Get("target") + " dir=" + dir + " max=1")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_watch", map[string]any{"message": err.Error()})
		return
	}
	days, _ := strconv.Atoi(q.Get("days"))
	if !s.watchBusy.CompareAndSwap(false, true) {
		writeErr(w, http.StatusTooManyRequests, "trial_busy", nil)
		return
	}
	defer s.watchBusy.Store(false)
	res, err := s.Det.Suggest(wt, days, time.Now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}
