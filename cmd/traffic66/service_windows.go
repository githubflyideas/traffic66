//go:build windows

package main

import (
	"context"
	"log"
	"time"

	"golang.org/x/sys/windows/svc"
)

// asService is set when this process runs as a Windows service: the
// log then goes to traffic66.log in the data directory, as with the
// tray, there being no console.
var asService bool

const (
	// serviceStopWait is how long a stop may take before the service
	// reports stopped all the same: closing the database writes what
	// it holds, which on a large one takes a while.
	serviceStopWait = 2 * time.Minute
	// serviceTick is how often a stop in progress tells the service
	// manager it is still at it.
	serviceTick = 2 * time.Second
)

// runService runs serve under the Windows service control manager and
// reports whether it did, which it does when the service manager
// started this process. Stop and shutdown end serve the way Ctrl+C
// does, and the service reports stopped once serve has returned.
func runService(serve func()) bool {
	is, err := svc.IsWindowsService()
	if err != nil || !is {
		return false
	}
	asService = true
	ctx, cancel := context.WithCancel(context.Background())
	baseCtx = ctx
	if err := svc.Run("traffic66", &service{serve: serve, cancel: cancel}); err != nil {
		log.Printf("service: %v", err)
	}
	return true
}

type service struct {
	serve  func()
	cancel context.CancelFunc
}

func (s *service) Execute(_ []string, req <-chan svc.ChangeRequest, status chan<- svc.Status) (bool, uint32) {
	status <- svc.Status{State: svc.StartPending}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.serve()
	}()
	serviceLoop(req, status, done, s.cancel, serviceStopWait, serviceTick)
	return false, 0
}

// serviceLoop answers the service manager until serve has ended: on
// its own, or after a stop or shutdown asked it to. While a stop is in
// progress it says so every tick, for at most wait.
func serviceLoop(req <-chan svc.ChangeRequest, status chan<- svc.Status, done <-chan struct{}, cancel func(), wait, tick time.Duration) {
	running := svc.Status{State: svc.Running, Accepts: svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPreShutdown}
	status <- running
	for {
		select {
		case <-done:
			status <- svc.Status{State: svc.StopPending}
			return
		case c := <-req:
			switch c.Cmd {
			case svc.Interrogate:
				status <- c.CurrentStatus
			case svc.Stop, svc.Shutdown, svc.PreShutdown:
				hint := uint32((2 * tick) / time.Millisecond)
				status <- svc.Status{State: svc.StopPending, WaitHint: hint}
				cancel()
				t := time.NewTicker(tick)
				defer t.Stop()
				deadline := time.After(wait)
				for cp := uint32(1); ; cp++ {
					select {
					case <-done:
						return
					case <-deadline:
						log.Printf("service: traffic66 did not stop within %s", wait)
						return
					case <-t.C:
						status <- svc.Status{State: svc.StopPending, CheckPoint: cp, WaitHint: hint}
					}
				}
			}
		}
	}
}
