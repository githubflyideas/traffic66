package api

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/detect"
)

// The traffic limits' endpoints: the status says why a limit is not
// judged, a trial of a limit answers, and a limit that is not valid is
// refused with a reason rather than tried.
func TestWatchEndpoints(t *testing.T) {
	s, _ := billingServer(t)
	if err := s.Inv.Parse(s.Inv.Text() + "watch Shop min=1M drop=50% for=10m\n"); err != nil {
		t.Fatal(err)
	}
	s.Det = detect.New(s.Store, s.Inv, detect.Config{})

	w := httptest.NewRecorder()
	s.watches(w, httptest.NewRequest("GET", "/api/watches", nil))
	var st struct {
		Watches []struct {
			Line  string
			Addrs int
			Rules []struct{ Rule, Status, Reason string }
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || w.Code != 200 || len(st.Watches) != 1 {
		t.Fatalf("status: %d %s", w.Code, w.Body)
	}
	g := st.Watches[0]
	if g.Line != "watch Shop min=1M drop=50%" || g.Addrs != 2 || len(g.Rules) != 2 {
		t.Errorf("watch %+v", g)
	}
	// the data is two hours old: nothing was received in the last minutes
	for _, r := range g.Rules {
		if r.Status != "unknown" || r.Reason != detect.ReasonNoFlows {
			t.Errorf("rule %+v, want unknown (no flows)", r)
		}
	}

	w = httptest.NewRecorder()
	s.watchTest(w, httptest.NewRequest("POST", "/api/watches/test", strings.NewReader(`{"line":"Shop max=1M for=5m","days":1}`)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"episodes"`) {
		t.Fatalf("test: %d %s", w.Code, w.Body)
	}
	for _, bad := range []string{`{"line":"Nobody max=1M"}`, `{"line":"Shop"}`, `{"line":"Shop max=lots"}`, `not json`} {
		w = httptest.NewRecorder()
		s.watchTest(w, httptest.NewRequest("POST", "/api/watches/test", strings.NewReader(bad)))
		if w.Code != 400 {
			t.Errorf("%s: %d, want 400", bad, w.Code)
		}
	}
	if !strings.Contains(w.Body.String(), "bad_request") {
		t.Errorf("invalid JSON: %s", w.Body)
	}

	w = httptest.NewRecorder()
	s.watchSuggest(w, httptest.NewRequest("GET", "/api/watches/suggest?target=Shop&days=7", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"hours"`) {
		t.Errorf("suggest: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	s.watchSuggest(w, httptest.NewRequest("GET", "/api/watches/suggest?target=Nobody", nil))
	if w.Code != 400 {
		t.Errorf("suggest for an unknown target: %d", w.Code)
	}
	var e struct{ Code, Error, Message string }
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	if e.Code != "bad_watch" || e.Error == "invalid traffic limit" || e.Error != e.Message || !strings.Contains(e.Error, "Nobody") {
		t.Errorf("suggest for an unknown target says %q / %q", e.Error, e.Message)
	}

	// one trial at a time
	s.watchBusy.Store(true)
	w = httptest.NewRecorder()
	s.watchTest(w, httptest.NewRequest("POST", "/api/watches/test", strings.NewReader(`{"line":"Shop max=1M"}`)))
	if w.Code != 429 {
		t.Errorf("a second trial at once: %d, want 429", w.Code)
	}
}
