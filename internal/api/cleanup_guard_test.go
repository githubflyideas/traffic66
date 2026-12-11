package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// Every call that deletes stored data asks for an explicit confirmation,
// deleting everything asks for more and refuses an API token, and the
// billing figures are not touched by clearing flow data.
func TestCleanupGuards(t *testing.T) {
	s, _ := billingServer(t)
	wire(s)
	h := s.Handler()
	do := func(path, body, token string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("POST", path, strings.NewReader(body))
		if token != "" {
			r.Header.Set("Authorization", "Bearer "+token)
		} else {
			r.SetBasicAuth("admin", "pw")
		}
		r.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	count := func(table string) (n int) {
		if err := s.Store.DB.QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return
	}
	old := time.Now().UTC().AddDate(0, 0, -400).Truncate(time.Hour)
	recent := time.Now().UTC().Add(-3 * time.Hour).Truncate(time.Hour)
	for _, ts := range []time.Time{old, recent} {
		if _, err := s.Store.DB.Exec(`INSERT INTO r_bill5 VALUES (?, 'link', 1, 2, 3)`, ts); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Store.DB.Exec(`INSERT INTO r_if5 VALUES (?, '10.0.0.1', 1, 2, 3, 300)`, ts); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Store.DB.Exec(`INSERT INTO r_bill VALUES (?, false, '10.0.0.1', '10.0.0.2', 5)`, ts); err != nil {
			t.Fatal(err)
		}
	}
	billing := func() int { return count("r_bill") + count("r_bill5") + count("r_if5") }
	rows := func() int { return count("hot") + count("segments") }
	before := rows()

	for _, c := range []struct{ path, body string }{
		{"/api/cleanup", `{"days":7}`},                // no confirm
		{"/api/cleanup", `{"days":0,"confirm":true}`}, // everything, without all
		{"/api/cleanup", `{"days":0,"all":true}`},     // everything, no confirm
		{"/api/cleanup/billing", `{"days":30}`},       // no confirm
		{"/api/cleanup/billing", `{"days":0,"confirm":true}`},
	} {
		if w := do(c.path, c.body, ""); w.Code != http.StatusBadRequest {
			t.Errorf("%s %s: %d, want 400", c.path, c.body, w.Code)
		}
	}
	if rows() != before || billing() != 6 {
		t.Fatal("a refused request deleted data")
	}

	// clearing flow data of any age leaves the billing figures alone
	if w := do("/api/cleanup", `{"days":7,"confirm":true}`, ""); w.Code != 200 {
		t.Fatalf("cleanup: %d %s", w.Code, w.Body)
	}
	if billing() != 6 {
		t.Errorf("cleanup of flow data deleted billing rows: %d of 6 left", billing())
	}
	if w := do("/api/cleanup", `{"days":0,"all":true,"confirm":true}`, ""); w.Code != 200 {
		t.Fatalf("cleanup all: %d %s", w.Code, w.Body)
	}
	if billing() != 6 || count("hot") != 0 {
		t.Errorf("cleanup of everything: hot %d, billing %d of 6", count("hot"), billing())
	}

	// an API token may clear old flow data, never everything, never billing
	w := do("/api/tokens", `{"name":"job","scope":"write"}`, "")
	var made map[string]any
	json.Unmarshal(w.Body.Bytes(), &made)
	tok, _ := made["token"].(string)
	if tok == "" {
		t.Fatalf("token: %d %s", w.Code, w.Body)
	}
	for _, c := range []struct{ path, body string }{
		{"/api/cleanup", `{"days":0,"all":true,"confirm":true}`},
		{"/api/cleanup/billing", `{"days":30,"confirm":true}`},
	} {
		if w := do(c.path, c.body, tok); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "session_required") {
			t.Errorf("token on %s: %d %s", c.path, w.Code, w.Body)
		}
	}
	if w := do("/api/cleanup", `{"days":7,"confirm":true}`, tok); w.Code != 200 {
		t.Errorf("token clearing old flow data: %d", w.Code)
	}

	// billing data goes only by its own call
	if w := do("/api/cleanup/billing", `{"days":30,"confirm":true}`, ""); w.Code != 200 {
		t.Fatalf("billing cleanup: %d %s", w.Code, w.Body)
	}
	if billing() != 3 {
		t.Errorf("billing older than 30 days: %d rows left, want 3", billing())
	}
	if w := do("/api/cleanup/billing", `{"days":0,"all":true,"confirm":true}`, ""); w.Code != 200 {
		t.Fatalf("billing cleanup all: %d %s", w.Code, w.Body)
	}
	if billing() != 0 {
		t.Error("billing rows left after deleting all")
	}
}
