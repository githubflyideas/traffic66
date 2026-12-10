package detect

import (
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

// Traffic with a country/region on the policy is a finding: going out to
// it always, coming in from it only when the internal host answered.
func TestGeoPolicy(t *testing.T) {
	from := time.Now().UTC().Truncate(time.Minute).Add(-10 * time.Minute)
	out := extRow(from.Add(time.Minute), "10.1.1.5", "203.0.113.9", 4000, "Example Net")
	out.PeerCC = "KP"
	other := extRow(from.Add(time.Minute), "10.1.1.5", "198.51.100.1", 4000, "")
	other.PeerCC = "JP"
	probe := row(from.Add(2*time.Minute), "192.0.2.7", "10.1.1.80", 22, 1, 60)
	probe.CliInt, probe.Dir, probe.PeerCC = false, store.DirInbound, "KP"
	ask := row(from.Add(2*time.Minute), "192.0.2.8", "10.1.1.80", 443, 4, 900)
	ask.CliInt, ask.Dir, ask.PeerCC = false, store.DirInbound, "kp"
	answer := ask
	answer.Src, answer.Dst = ask.Server, ask.Client
	w := agentWindow(t, []store.Row{out, other, probe, ask, answer}, from, from.Add(10*time.Minute))
	if fs, err := w.geo(); err != nil || len(fs) != 0 {
		t.Fatalf("no policy, yet %v %v", fs, err)
	}
	w.d.Geo.Set([]string{"kp", "KP", "x", "ZZ1"})
	if got := w.d.Geo.Codes(); len(got) != 1 || got[0] != "KP" {
		t.Fatalf("codes %v", got)
	}
	ask.PeerCC, answer.PeerCC = "KP", "KP"
	if err := w.d.St.AppendRows([]store.Row{ask, answer}); err != nil {
		t.Fatal(err)
	}
	fs, err := w.geo()
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 {
		t.Fatalf("%d findings: %+v", len(fs), fs)
	}
	seen := map[string]bool{}
	for _, f := range fs {
		if f.Kind != KindGeo || f.Port != "KP" {
			t.Errorf("%+v", f)
		}
		seen[f.Src+">"+f.Dst] = true
	}
	if !seen["10.1.1.5>203.0.113.9"] || !seen["192.0.2.8>10.1.1.80"] {
		t.Errorf("findings %v", seen)
	}
}
