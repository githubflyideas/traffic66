package enrich

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestParseListShapes(t *testing.T) {
	in := `# comment
198.51.100.0/24 ; SBL1
; whole-line comment
203.0.113.66
AS64500
as64501 # lower case
first_seen,ip,port
2026-01-02,192.0.2.7,443
"2026-01-03";"192.0.2.8";"80"
2001:db8::/32	note
::ffff:192.0.2.9
AS0
not an address
`
	e, err := ParseList(strings.NewReader(in))
	if err != nil {
		t.Fatal(err)
	}
	if len(e.Nets) != 2 || len(e.Exact) != 4 || len(e.ASNs) != 2 {
		t.Fatalf("nets %v exact %v asns %v", e.Nets, e.Exact, e.ASNs)
	}
	if e.Exact[3] != netip.MustParseAddr("192.0.2.9") {
		t.Fatalf("mapped address kept: %v", e.Exact[3])
	}
}

func TestThreatsTrustExpiryASN(t *testing.T) {
	th := NewThreats()
	now := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	th.now = func() time.Time { return now }
	if _, err := th.Add("bad", strings.NewReader("198.51.100.0/24\n203.0.113.5\nAS64500\n")); err != nil {
		t.Fatal(err)
	}
	th.asnOf = func(a netip.Addr) uint32 {
		if a == netip.MustParseAddr("192.0.2.1") {
			return 64500
		}
		return 0
	}
	for a, want := range map[string]string{"198.51.100.9": "bad", "203.0.113.5": "bad", "192.0.2.1": "bad", "192.0.2.2": ""} {
		if got := th.Match(netip.MustParseAddr(a)); got != want {
			t.Errorf("%s: %q, want %q", a, got, want)
		}
	}
	e, _ := ParseList(strings.NewReader("198.51.100.9\n203.0.113.0/28\n"))
	th.SetTrusted(e)
	if th.Match(netip.MustParseAddr("198.51.100.9")) != "" || th.Match(netip.MustParseAddr("203.0.113.5")) != "" {
		t.Error("a trusted address matched")
	}
	if th.Match(netip.MustParseAddr("198.51.100.10")) != "bad" || th.TrustedLen() != 2 {
		t.Error("trust reaches too far")
	}
	th.SetExpiry("bad", now.Add(time.Hour))
	if th.Match(netip.MustParseAddr("198.51.100.10")) != "bad" {
		t.Error("expired early")
	}
	now = now.Add(time.Hour)
	if th.Match(netip.MustParseAddr("198.51.100.10")) != "" || th.Match(netip.MustParseAddr("192.0.2.1")) != "" || !th.Expired("bad") {
		t.Error("an expired list matched")
	}
	if th.Lists()["bad"] != 3 {
		t.Error("an expired list is no longer listed")
	}
	th.SetExpiry("bad", time.Time{})
	if th.Match(netip.MustParseAddr("198.51.100.10")) != "bad" {
		t.Error("clearing the expiry did not bring the list back")
	}
	th.Remove("bad")
	if th.Match(netip.MustParseAddr("192.0.2.1")) != "" || len(th.Lists()) != 0 {
		t.Error("removed list still matches")
	}
}
