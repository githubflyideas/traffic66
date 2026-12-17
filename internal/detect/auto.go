package detect

import (
	"log"
	"net/netip"
	"sort"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
)

// The alert rule: a sudden rise or fall of the traffic of a single VIP
// (an address on a product line of the inventory) whose usual traffic is
// high. It is set once, on the Integrations page, instead of a watch line
// written for each address, and it stays quiet about everything else.
//
// Which addresses it watches is worked out once a day: those whose
// busiest hour of the last week came near the threshold. That keeps the
// five-minute runs to the few addresses that can matter. Whether one of
// them is busy enough at a given moment is then decided by the usual rate
// itself, the median of the same time in the last four weeks: below
// MinBase, a surge or a drop is not judged (ReasonLowBase), so an address
// busy by day and quiet at night is watched by day only.

// AutoRule is the alert rule's thresholds.
type AutoRule struct {
	MinBase float64       // the usual rate, bits per second, an address must reach to be judged
	Surge   float64       // fraction above the usual (1 = 100 % more); 0: rises are not judged
	Drop    float64       // fraction below the usual (0.5 = half); 0: falls are not judged
	For     time.Duration // how long a rise or a fall must hold
}

// AutoPick is one address the alert rule watches.
type AutoPick struct {
	Addr    string  `json:"addr"`
	Product string  `json:"product"`
	Peak    float64 `json:"peak_bps"` // its busiest hour of the week it was picked from
}

type autoState struct {
	rule   *AutoRule
	gen    int // counts the changes of rule, so a pick made for an older one is dropped
	picked []AutoPick
	at     time.Time // when picked was worked out; zero: not yet
}

const (
	autoRepick   = 24 * time.Hour // how often the addresses are picked again
	autoPickNear = 0.9            // a week's busiest hour this near MinBase makes an address a candidate
	autoMaxAddrs = 5000           // VIPs looked at when picking
	autoMaxWatch = 200            // addresses watched at once, the busiest first
)

// SetAuto sets the alert rule, or turns it off with nil. A changed rule
// picks its addresses again at the next run.
func (d *Detector) SetAuto(r *AutoRule) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if r != nil && d.auto.rule != nil && *r == *d.auto.rule {
		return // the same rule: the addresses picked still hold
	}
	if r != nil {
		c := *r
		r = &c
	}
	d.auto.rule, d.auto.picked, d.auto.at = r, nil, time.Time{}
	d.auto.gen++
}

// AutoPicked is the addresses the alert rule watches now, and when they
// were picked (zero before the first pick).
func (d *Detector) AutoPicked() ([]AutoPick, time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]AutoPick{}, d.auto.picked...), d.auto.at
}

// autoWatches is the alert rule as watches, one per address picked,
// leaving out the addresses an inventory line already watches on its
// own. It picks the addresses again when the pick is a day old.
func (d *Detector) autoWatches(now time.Time, hand []enrich.Watch) []enrich.Watch {
	d.mu.Lock()
	r, gen := d.auto.rule, d.auto.gen
	stale := d.auto.at.IsZero() || now.Sub(d.auto.at) >= autoRepick || now.Before(d.auto.at)
	d.mu.Unlock()
	if r == nil {
		return nil
	}
	if stale {
		picked := d.pickAuto(*r, now)
		d.mu.Lock()
		if d.auto.gen == gen {
			d.auto.picked, d.auto.at = picked, now
		}
		d.mu.Unlock()
	}
	taken := map[string]bool{}
	for _, w := range hand {
		if w.Product == "" {
			taken[w.Target] = true
		}
	}
	picked, _ := d.AutoPicked()
	var out []enrich.Watch
	for _, p := range picked {
		a, err := netip.ParseAddr(p.Addr)
		if err != nil || taken[p.Addr] {
			continue
		}
		out = append(out, enrich.Watch{Target: p.Addr, Addrs: []netip.Addr{a}, Dir: "total",
			Surge: r.Surge, Drop: r.Drop, For: r.For, MinBase: r.MinBase, Auto: true, VIPOf: p.Product})
	}
	return out
}

// pickAuto is the VIPs whose busiest hour of the week before now came
// near r.MinBase, the busiest first.
func (d *Detector) pickAuto(r AutoRule, now time.Time) []AutoPick {
	prodOf := map[netip.Addr]string{}
	var addrs []netip.Addr
	for _, p := range d.Inv.Products() {
		for _, a := range p.VIPs {
			if _, ok := prodOf[a]; ok || len(addrs) >= autoMaxAddrs {
				continue
			}
			prodOf[a] = p.Name
			addrs = append(addrs, a)
		}
	}
	if len(addrs) == 0 {
		return nil
	}
	end := now.UTC().Truncate(time.Hour)
	started := time.Now()
	peaks, err := d.St.HostPeaks(end.Add(-7*24*time.Hour), end, addrs)
	if err != nil {
		log.Printf("detect: alert rule: picking the addresses: %v", err)
		return nil
	}
	var out []AutoPick
	for _, a := range addrs {
		if pk := peaks[a.Unmap().String()]; pk >= r.MinBase*autoPickNear {
			out = append(out, AutoPick{Addr: a.Unmap().String(), Product: prodOf[a], Peak: pk})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Peak > out[j].Peak })
	if len(out) > autoMaxWatch {
		log.Printf("detect: alert rule: %d addresses are busy enough, watching the %d busiest", len(out), autoMaxWatch)
		out = out[:autoMaxWatch]
	}
	log.Printf("detect: alert rule: watching %d of %d VIPs (picked in %s)", len(out), len(addrs), time.Since(started).Round(time.Millisecond))
	return out
}
