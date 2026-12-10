package pipeline

import (
	"errors"
	"testing"
	"time"
)

// A failed write makes the pipeline report a recent error for a while,
// not for good; the count of failures stays.
func TestRecentWriteError(t *testing.T) {
	p := &Pipeline{}
	if p.RecentWriteError(10 * time.Minute) {
		t.Fatal("an error before any failure")
	}
	p.fail(errors.New("disk full"))
	if !p.RecentWriteError(10 * time.Minute) {
		t.Fatal("a failure just now is not reported")
	}
	p.writeErrAt.Store(time.Now().Add(-11 * time.Minute).UnixNano())
	if p.RecentWriteError(10 * time.Minute) {
		t.Fatal("a failure eleven minutes ago is still reported")
	}
	if p.WriteErrs.Load() != 1 {
		t.Fatal("the failure count was lost")
	}
}
