//go:build windows

package main

import (
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"
)

// A stop from the service manager ends serve the way Ctrl+C does, and
// the service is reported stopping, with progress, until serve returns.
func TestServiceStopEndsServe(t *testing.T) {
	req := make(chan svc.ChangeRequest)
	status := make(chan svc.Status, 64)
	done := make(chan struct{})
	cancelled := make(chan struct{})
	ended := make(chan struct{})
	go func() {
		serviceLoop(req, status, done, func() { close(cancelled) }, time.Minute, 10*time.Millisecond)
		close(ended)
	}()
	if s := <-status; s.State != svc.Running || s.Accepts&svc.AcceptStop == 0 || s.Accepts&svc.AcceptShutdown == 0 {
		t.Fatalf("first status %+v, want running and accepting stop and shutdown", s)
	}
	cur := svc.Status{State: svc.Running}
	req <- svc.ChangeRequest{Cmd: svc.Interrogate, CurrentStatus: cur}
	if s := <-status; s != cur {
		t.Errorf("interrogate answered %+v", s)
	}
	req <- svc.ChangeRequest{Cmd: svc.Stop}
	if s := <-status; s.State != svc.StopPending {
		t.Errorf("after stop: %+v, want stop pending", s)
	}
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("stop did not end serve")
	}
	// still stopping: progress is reported
	if s := <-status; s.State != svc.StopPending || s.CheckPoint == 0 {
		t.Errorf("progress %+v", s)
	}
	select {
	case <-ended:
		t.Fatal("reported stopped before serve returned")
	default:
	}
	close(done)
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("not stopped after serve returned")
	}
}

// A stop that takes too long is given up on, so the service manager is
// not kept waiting for ever.
func TestServiceStopGivesUp(t *testing.T) {
	req := make(chan svc.ChangeRequest, 1)
	status := make(chan svc.Status, 1024)
	ended := make(chan struct{})
	go func() {
		serviceLoop(req, status, make(chan struct{}), func() {}, 50*time.Millisecond, 10*time.Millisecond)
		close(ended)
	}()
	req <- svc.ChangeRequest{Cmd: svc.Shutdown}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("a stuck stop kept the service waiting")
	}
}
