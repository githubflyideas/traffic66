package store

import (
	"log"
	"time"
)

// Warm asks the database for what the first page asks for — the totals,
// the series by application and the top clients and services of the
// last hour and the last day — and throws the answers away. The first
// visitor after a start would otherwise pay for reading the summaries'
// and the flow files' metadata into memory, which is most of what a
// cold first page costs. It runs once, in the background, and stops
// when the store is closed.
func (s *Store) Warm() {
	s.bg.Add(1)
	go func() {
		defer s.bg.Done()
		t0 := time.Now()
		now := time.Now().UTC().Truncate(time.Minute)
		for _, span := range []time.Duration{time.Hour, 24 * time.Hour} {
			q := Query{From: now.Add(-span), To: now}
			if _, err := s.Totals(q); err != nil {
				log.Printf("store: warm-up: %v", err)
				return
			}
			s.SeriesByApp(q, 8)
			s.TopN(q, "client", 10)
			s.TopN(q, "service", 10)
			if s.closing.Load() {
				return
			}
		}
		log.Printf("store: warmed up in %s", time.Since(t0).Round(time.Millisecond))
	}()
}
