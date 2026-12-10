package detect

import (
	"log"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

func dirOrTotal(d string) string {
	if d == "" {
		return "total"
	}
	return d
}

// findingKey names the limit a volume finding is about, the way
// Verdict.key does.
func findingKey(f store.Finding) string {
	return f.Src + "|" + evDir(f) + "|" + f.Port
}

// evDir is the direction a volume finding was made for.
func evDir(f store.Finding) string {
	d, _ := f.Ev["dir"].(string)
	return dirOrTotal(d)
}

// cooling is the limits that recovered within the cooldown (Config.Gap):
// a limit that has just recovered is not opened again at once.
func (d *Detector) cooling(end time.Time) map[string]bool {
	cool := map[string]bool{}
	recent, err := d.St.Findings(store.FindingQuery{From: end.Add(-d.Cfg.Gap), To: end.Add(time.Minute), Status: "all", Limit: 500})
	if err != nil {
		return cool
	}
	for _, f := range recent {
		if f.Kind == KindVolumeOK {
			cool[findingKey(f)] = true
		}
	}
	return cool
}

// recoverVolume closes the volume findings left open by earlier runs whose
// limit is clear at end, and reports each with a volume_ok finding of its
// own — which is what a collector hears — saying how long the limit was
// broken and how bad it got.
func (d *Detector) recoverVolume(end time.Time, state map[string]vstate) {
	if len(state) == 0 {
		return
	}
	open, err := d.St.Findings(store.FindingQuery{From: end.Add(-48 * time.Hour), To: end.Add(time.Minute), Status: store.FindingOpen, Limit: 500})
	if err != nil {
		log.Printf("detect: volume recovery: %v", err)
		return
	}
	for _, f := range open {
		if f.Kind != KindVolume || state[findingKey(f)] != vClear {
			continue
		}
		ev := map[string]any{"dir": evDir(f), "since": float64(f.First.UnixMilli()), "mins": end.Sub(f.First).Minutes()}
		for _, k := range []string{"product", "for", "peak", "rise", "fall", "short", "limit", "base"} {
			if x, ok := f.Ev[k]; ok {
				ev[k] = x
			}
		}
		ok := store.Finding{Kind: KindVolumeOK, Sev: f.Sev, Src: f.Src, Port: f.Port, First: end, Last: end, Ev: ev}
		id, created, err := d.St.SaveFinding(ok, d.Cfg.Gap)
		if err != nil {
			log.Printf("detect: volume recovery: %v", err)
			continue
		}
		// the breach is dealt with; a recurrence opens a new one. The
		// recovery notice is a report, not a task, so it is closed too.
		ids := []int64{f.ID}
		if created {
			ok.ID = id
			ids = append(ids, id)
		}
		if err := d.St.SetFindingStatus(ids, store.FindingDone); err != nil {
			log.Printf("detect: volume recovery: %v", err)
		}
		if created && d.OnFinding != nil {
			d.OnFinding(ok)
		}
	}
}
