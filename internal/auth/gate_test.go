package auth

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func withSlots(t *testing.T, n int) {
	t.Helper()
	old := gate
	SetHashSlots(n)
	t.Cleanup(func() { gate = old })
}

// However many checks arrive together, no more than the allowed number of
// hashes run at the same time, and the ones that find no place free within
// the wait are told so rather than queued without end.
func TestHashGateBoundsConcurrency(t *testing.T) {
	withSlots(t, 2)
	var running, peak, ran atomic.Int32
	orig := verifyDummy
	verifyDummy = func(string) bool {
		n := running.Add(1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(40 * time.Millisecond)
		running.Add(-1)
		ran.Add(1)
		return false
	}
	defer func() { verifyDummy = orig }()
	oldWait := HashWait
	HashWait = 10 * time.Millisecond
	defer func() { HashWait = oldWait }()

	c := NewChecker(nil, nil)
	var busy atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ok, b := c.CheckGated("nobody", "x"); ok {
				t.Error("a user that does not exist signed in")
			} else if b {
				busy.Add(1)
			}
		}()
	}
	wg.Wait()
	if peak.Load() > 2 {
		t.Errorf("%d hashes ran at once, the limit is 2", peak.Load())
	}
	if busy.Load() == 0 || ran.Load() == 0 || busy.Load()+ran.Load() != 40 {
		t.Errorf("%d answered busy, %d hashed, of 40", busy.Load(), ran.Load())
	}
}

// A password that was checked before is answered without a place to hash
// in, so people who are signed in are not held up by a crowd of new tries.
func TestHashGateDoesNotDelayKnownPasswords(t *testing.T) {
	withSlots(t, 1)
	c := NewChecker(nil, []Entry{{User: "alice", Hash: Hash("right")}})
	if ok, busy := c.CheckGated("alice", "right"); !ok || busy {
		t.Fatalf("first check: ok %v busy %v", ok, busy)
	}
	// the only place is taken
	hold := make(chan struct{})
	release, got := slot(0)
	if !got {
		t.Fatal("no place")
	}
	go func() { <-hold; release() }()
	var once sync.Once
	stop := func() { once.Do(func() { close(hold) }) }
	defer stop()
	start := time.Now()
	ok, busy := c.CheckGated("alice", "right")
	if !ok || busy || time.Since(start) > 100*time.Millisecond {
		t.Errorf("a known password: ok %v busy %v after %v", ok, busy, time.Since(start))
	}
	// a new password has to wait for a place, and is told when none comes
	oldWait := HashWait
	HashWait = 20 * time.Millisecond
	defer func() { HashWait = oldWait }()
	if ok, busy := c.CheckGated("alice", "other"); ok || !busy {
		t.Errorf("a new password while the gate is full: ok %v busy %v", ok, busy)
	}
	// the blocking form still waits and answers
	done := make(chan bool, 1)
	go func() { done <- c.Check("alice", "wrong") }()
	select {
	case <-done:
		t.Error("Check answered while the only place was taken")
	case <-time.After(100 * time.Millisecond):
	}
	// let the waiting check finish before the test restores the gate
	stop()
	<-done
}
