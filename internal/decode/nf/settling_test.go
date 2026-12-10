package nf

import (
	"net/netip"
	"testing"

	"github.com/githubflyideas/traffic66/internal/encode"
)

// An exporter that has sent its template and has not yet sent data holds
// one session. A burst of new sessions from a few addresses fills the
// table and gives up its own places before it gives up that one.
func TestSettlingExporterSurvivesABurstOfNewSessions(t *testing.T) {
	d := NewDecoder()
	small := []encode.Field{{ID: ieOctetDelta, Len: 8}}
	flood := func(from, to int) {
		for a := from; a < to; a++ {
			addr := netip.AddrFrom4([4]byte{10, 9, 0, byte(a)})
			for dom := uint32(1); dom <= maxDomainsPerAddr; dom++ {
				floodSession(d, addr, dom, small)
			}
		}
	}
	// the table is already full of sessions that delivered nothing
	flood(0, 40)
	if len(d.sessions) != d.MaxSessions {
		t.Fatalf("%d sessions, want the table full at %d", len(d.sessions), d.MaxSessions)
	}
	real := netip.MustParseAddr("198.51.100.7")
	d.Unsampled[real] = true
	m := encode.NewIPFIX()
	m.AddTemplate(ipfixData)
	if _, err := d.Decode(m.IPFIX(uint32(base.Unix()), 0, 1), real, base); err != nil {
		t.Fatalf("template of a real exporter: %v", err)
	}
	// a burst of more new sessions than the table holds
	flood(40, 90)
	m = encode.NewIPFIX()
	m.AddData(ipfixData.ID, []encode.Values{ipfixRec(1000)})
	res, err := d.Decode(m.IPFIX(uint32(base.Unix()), 1, 1), real, base)
	if err != nil || len(res.Records) != 1 {
		t.Fatalf("data of the real exporter after the burst: %v, %d records", err, len(res.Records))
	}
}
