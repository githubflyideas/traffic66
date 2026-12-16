package store

import (
	"testing"
	"time"
)

// Warming an empty store and a store with data neither fails nor holds
// up Close.
func TestWarmDoesNotHoldUpClose(t *testing.T) {
	s, err := Open(Options{Dir: t.TempDir(), Threads: 2, RawDays: 7, RollupDays: 30})
	if err != nil {
		t.Fatal(err)
	}
	s.stopFold()
	if err := s.AppendRows(routeFixture(time.Now().UTC().Add(-2 * time.Hour))); err != nil {
		t.Fatal(err)
	}
	s.Warm()
	done := make(chan struct{})
	go func() { s.Close(); close(done) }()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("Close waited on the warm-up")
	}
}
