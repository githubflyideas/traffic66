package detect

import (
	"strings"
	"testing"
)

// Every kind a rule produces has its own line, not the fallback.
func TestDescribeEveryKind(t *testing.T) {
	for _, k := range []string{KindScan, KindPortScan, KindBrute, KindLateral, KindExfil, KindFlood, KindThreat, KindGeo,
		KindFastScan, KindBeacon, KindChain, KindLLM} {
		got := Describe(Summary{Kind: k, Src: "10.0.0.5", Dst: "203.0.113.9", Port: "22", Bytes: 5 << 20, Country: "KP"})
		if strings.HasPrefix(got, k+":") {
			t.Errorf("%s has no description: %q", k, got)
		}
	}
	if got := Describe(Summary{Kind: KindExfil, Src: "10.0.0.5", Dst: "203.0.113.9", Bytes: 150 << 20}); got != "10.0.0.5 uploaded 150.0 MB to 203.0.113.9, a destination it had not used before" {
		t.Error(got)
	}
	if got := Describe(Summary{Kind: KindGeo, Src: "10.0.0.5", Dst: "203.0.113.9", Country: "KP"}); !strings.Contains(got, "in KP") {
		t.Error(got)
	}
	// a lateral finding names the port, not one host: it covers every host
	// reached on it
	if got := Describe(Summary{Kind: KindLateral, Src: "10.0.0.5", Port: "445"}); got != "10.0.0.5 reached other hosts on port 445, a service never offered there before" {
		t.Error(got)
	}
}
