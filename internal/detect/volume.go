package detect

import (
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Volume rules: the traffic of a product line or of one address held
// above a ceiling, below a floor, or far from what it usually is at that
// time of the week. They are written as "watch" lines in the inventory
// (see enrich.Watch) and give one finding per rule that is broken, which
// is extended while it stays broken, says who the traffic was with, and is
// followed by a "volume_ok" one — with how long it lasted and how bad it
// got — when it is back.
//
// What makes the verdicts steady rather than noisy:
//
//   - A limit is broken when it holds in every minute of the window, and
//     back only when it is clear in every minute with a margin
//     (clearBand); in between nothing changes. A rate that hovers at the
//     line neither opens nor closes anything, and a limit that has just
//     recovered is not reopened for Config.Gap (the cooldown).
//   - "Usual" is the middle value of the same window in each of the last
//     four weeks, so one odd week does not spoil it, and it needs no
//     setting.
//   - A rate worked out from a handful of sampled flows is not judged
//     against a ceiling or a surge (minSamples); a window nothing at all
//     was received in is a collector that is down, not a fall in traffic.
const (
	KindVolume   = "volume"    // a limit on a product's or an address's traffic is broken
	KindVolumeOK = "volume_ok" // and it is back within it
)

const (
	volumeBaseFloor = 100e3 // lowest baseline, bits per second, a surge or a drop is judged against
	volumeMaxAddrs  = 20    // addresses listed in a finding's evidence
	volumeWeeks     = 4     // weeks the usual rate is taken from
	minSamples      = 10    // sampled flow rows a ceiling or a surge must rest on
	clearBand       = 0.1   // margin a rate must clear a limit by to be called back
	causePeers      = 5
	causePorts      = 3
)

type vstate int

const (
	vUnknown vstate = iota // not judged: see Verdict.Reason
	vClear                 // clear of the limit in every minute, with a margin
	vHold                  // neither: close to the limit, or only part of the window past it
	vBroken                // past the limit in every minute
)

// Why a rule was not judged.
const (
	ReasonNoFlows    = "no_flows"      // nothing was received from any device in the window
	ReasonNoData     = "no_data"       // the window is not all there yet, or the data began inside it
	ReasonNoBaseline = "no_baseline"   // no earlier week to compare with
	ReasonLowBase    = "low_base"      // the usual rate is under volumeBaseFloor
	ReasonFewSamples = "few_samples"   // too few sampled flows to trust a rate
	ReasonSilent     = "device_silent" // a device heard from a week ago sent nothing in the window
)

// Verdict is the outcome of one rule of one watch at one moment.
type Verdict struct {
	Rule    string         `json:"rule"` // max, min, surge or drop
	State   vstate         `json:"-"`
	Status  string         `json:"status"` // ok, hold, broken or unknown
	Reason  string         `json:"reason,omitempty"`
	Cur     float64        `json:"cur_bps"`            // the window's mean, bits per second
	Base    float64        `json:"base_bps,omitempty"` // the usual rate, when the rule uses one
	Weeks   int            `json:"base_weeks,omitempty"`
	Finding *store.Finding `json:"-"`
}

func (v Verdict) key(w enrich.Watch) string { return w.Target + "|" + w.Dir + "|" + v.Rule }

func rulesOf(w enrich.Watch) []string {
	var r []string
	if w.Max > 0 {
		r = append(r, "max")
	}
	if w.Min > 0 {
		r = append(r, "min")
	}
	if w.Surge > 0 {
		r = append(r, "surge")
	}
	if w.Drop > 0 {
		r = append(r, "drop")
	}
	return r
}

// classify says where a window of per-minute rates stands against a
// limit: past it in every minute, clear of it in every minute (by the
// margin), or neither. above: the limit is a ceiling.
func classify(vals []float64, limit float64, above bool) vstate {
	if len(vals) == 0 {
		return vUnknown
	}
	broken, clear := true, true
	for _, v := range vals {
		if above {
			broken = broken && v > limit
			clear = clear && v <= limit*(1-clearBand)
		} else {
			broken = broken && v < limit
			clear = clear && v >= limit*(1+clearBand)
		}
	}
	switch {
	case broken:
		return vBroken
	case clear:
		return vClear
	}
	return vHold
}

func statusOf(s vstate) string {
	switch s {
	case vClear:
		return "ok"
	case vHold:
		return "hold"
	case vBroken:
		return "broken"
	}
	return "unknown"
}

// decide judges one rule of w on a window of per-minute rates: base is
// the usual rate (weeks of them behind it) and samples the sampled flow
// rows the window rests on, when known. The finding it makes for a broken
// limit is returned in the verdict, without its causes.
func decide(w enrich.Watch, rule string, vals []float64, base float64, weeks int, samples uint64, samplesKnown bool, from, end time.Time) Verdict {
	v := Verdict{Rule: rule, Cur: mean(vals)}
	if w.Surge > 0 || w.Drop > 0 {
		v.Base, v.Weeks = base, weeks
	}
	unknown := func(reason string) Verdict { v.State, v.Reason, v.Status = vUnknown, reason, "unknown"; return v }
	var st vstate
	var sev int
	var ev map[string]any
	switch rule {
	case "max":
		st = classify(vals, w.Max, true)
		sev, ev = 2, map[string]any{"peak": peak(vals), "limit": w.Max}
	case "min":
		st = classify(vals, w.Min, false)
		sev, ev = 3, map[string]any{"limit": w.Min, "short": w.Min - v.Cur}
	case "surge", "drop":
		if weeks == 0 {
			return unknown(ReasonNoBaseline)
		}
		if base < max(volumeBaseFloor, w.MinBase) {
			return unknown(ReasonLowBase)
		}
		if rule == "surge" {
			st = classify(vals, base*(1+w.Surge), true)
			sev, ev = 2, map[string]any{"rise": (v.Cur/base - 1) * 100, "base": base, "limit": w.Surge * 100, "peak": peak(vals), "weeks": float64(weeks)}
		} else {
			st = classify(vals, base*(1-w.Drop), false)
			sev, ev = 3, map[string]any{"fall": (1 - v.Cur/base) * 100, "base": base, "limit": w.Drop * 100, "weeks": float64(weeks)}
		}
	}
	// a ceiling or a surge on a handful of sampled flows is noise
	if (rule == "max" || rule == "surge") && st == vBroken && samplesKnown && samples < minSamples {
		return unknown(ReasonFewSamples)
	}
	v.State, v.Status = st, statusOf(st)
	if st == vBroken {
		ev["dir"], ev["for"], ev["samples"] = w.Dir, w.For.Minutes(), float64(samples)
		if w.Product != "" {
			ev["product"] = w.Product
		}
		var vips []string
		for i, a := range w.Addrs {
			if i == volumeMaxAddrs {
				break
			}
			vips = append(vips, a.String())
		}
		ev["vips"], ev["vips_n"] = vips, float64(len(w.Addrs))
		if w.Auto {
			ev["auto"] = true
			if w.VIPOf != "" {
				ev["vip_of"] = w.VIPOf
			}
		}
		v.Finding = &store.Finding{Kind: KindVolume, Sev: sev, Src: w.Target, Port: rule, First: from, Last: end, Ev: ev}
	}
	return v
}
