package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// With every place taken a page that reads the database waits, then is
// told to come back; with a place free it is served, and the place is
// given back afterwards.
func TestAdmissionGate(t *testing.T) {
	old := admitWait
	admitWait = 60 * time.Millisecond
	defer func() { admitWait = old }()
	served := 0
	s := &Server{}
	h := s.admit(func(w http.ResponseWriter, r *http.Request) { served++ })

	for i := 0; i < cap(s.gate()); i++ {
		s.gate() <- struct{}{}
	}
	rec := httptest.NewRecorder()
	t0 := time.Now()
	h(rec, httptest.NewRequest("GET", "/api/overview", nil))
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), `"overloaded"`) || rec.Header().Get("Retry-After") == "" || served != 0 {
		t.Fatalf("with no place: %d, Retry-After %q, served %d", rec.Code, rec.Header().Get("Retry-After"), served)
	}
	if d := time.Since(t0); d < 50*time.Millisecond || d > 2*time.Second {
		t.Fatalf("waited %v", d)
	}
	for i := 0; i < cap(s.gate()); i++ {
		<-s.gate()
	}
	rec = httptest.NewRecorder()
	h(rec, httptest.NewRequest("GET", "/api/overview", nil))
	if rec.Code != http.StatusOK || served != 1 || len(s.gate()) != 0 {
		t.Fatalf("with a place: %d, served %d, held %d", rec.Code, served, len(s.gate()))
	}
}
