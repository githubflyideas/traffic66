package api

import (
	"net/http"
	"runtime"
	"strconv"
	"time"
)

// Admission: the pages that read the database run a few at a time. A
// query uses every thread the database has, so more of them at once do
// not finish sooner, they only hold their memory together; and a
// browser with several tabs open, or a script, can ask for dozens. The
// ones over the limit wait for a place, up to admitWait, and are then
// told to come back (503 with Retry-After) instead of piling up behind
// each other until every one of them times out.
var (
	admitMax  = max(4, runtime.NumCPU())
	admitWait = 15 * time.Second
)

// gate is the server's admission places, made on first use.
func (s *Server) gate() chan struct{} {
	s.admitOnce.Do(func() { s.admitCh = make(chan struct{}, admitMax) })
	return s.admitCh
}

// admit runs h when there is a place for it.
func (s *Server) admit(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		g := s.gate()
		t := time.NewTimer(admitWait)
		defer t.Stop()
		select {
		case g <- struct{}{}:
			defer func() { <-g }()
			h(w, r)
		case <-r.Context().Done():
			// the client went away while it waited: nothing to answer
		case <-t.C:
			w.Header().Set("Retry-After", strconv.Itoa(int(admitWait.Seconds()/3)))
			writeErr(w, http.StatusServiceUnavailable, "overloaded", nil)
		}
	}
}
