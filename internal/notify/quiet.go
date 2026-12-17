package notify

import (
	"context"
	"fmt"
	"time"
)

// Exporters watches the devices that send flow records and queues an
// event when one has sent nothing for the configured minutes, and another
// when it sends again. Seen gives the last time each device (by address)
// sent anything; Name gives a device's name, or "".
type Exporters struct {
	N    *Notifier
	Seen func() map[string]time.Time
	Name func(addr string) string

	state map[string]*exporter
}

type exporter struct {
	last  time.Time
	quiet bool
}

// Run checks once a minute until ctx ends.
func (x *Exporters) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			x.Check(now)
		}
	}
}

// Check compares what each device last sent with now. A device is known
// from the first time it sends; one that has not sent since traffic66
// started is not reported. A device that drops out of Seen (the collector
// forgets idle ones) stays known here.
func (x *Exporters) Check(now time.Time) {
	if x.state == nil {
		x.state = map[string]*exporter{}
	}
	for addr, last := range x.Seen() {
		e := x.state[addr]
		if e == nil {
			e = &exporter{}
			x.state[addr] = e
		}
		if last.After(e.last) {
			e.last = last
		}
	}
	after := time.Duration(x.N.Config().QuietMin) * time.Minute
	for addr, e := range x.state {
		if after <= 0 {
			// off: forget what was reported, so turning it on later
			// starts clean
			e.quiet = false
			continue
		}
		silent := now.Sub(e.last)
		switch {
		case !e.quiet && silent >= after:
			e.quiet = true
			x.N.Push(Event{Kind: "quiet", At: now, Text: fmt.Sprintf("%s has sent no flow records for %s", x.who(addr), minutes(silent))})
		case e.quiet && silent < after:
			e.quiet = false
			x.N.Push(Event{Kind: "back", At: now, Text: fmt.Sprintf("%s is sending flow records again", x.who(addr))})
		}
	}
}

func (x *Exporters) who(addr string) string {
	if x.Name != nil {
		if n := x.Name(addr); n != "" && n != addr {
			return n + " (" + addr + ")"
		}
	}
	return addr
}

func minutes(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	switch {
	case m >= 120:
		return fmt.Sprintf("%d hours", m/60)
	case m == 1:
		return "1 minute"
	}
	return fmt.Sprintf("%d minutes", m)
}
