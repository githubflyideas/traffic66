package nf

import (
	"net/netip"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
)

// Data records whose template carries no IP addresses (MAC and VLAN only)
// cannot be counted; they are counted as such, so the sources page can
// say why a device sends packets and nothing shows.
func TestRecordsWithoutAddressesAreCounted(t *testing.T) {
	d := NewDecoder()
	tmpl := encode.Template{ID: 400, Fields: []encode.Field{{ID: 1, Len: 8}, {ID: 2, Len: 8}, {ID: 56, Len: 6}, {ID: 58, Len: 2}}}
	m := encode.NewIPFIX()
	m.AddTemplate(tmpl)
	m.AddData(tmpl.ID, []encode.Values{
		{encode.U(1500, 8), encode.U(1, 8), encode.U(0x001122334455, 6), encode.U(10, 2)},
		{encode.U(900, 8), encode.U(1, 8), encode.U(0x001122334466, 6), encode.U(10, 2)},
	})
	now := time.Now()
	exp := netip.MustParseAddr("100.100.100.5")
	res, _ := d.Decode(m.IPFIX(uint32(now.Unix()), 1, 7), exp, now)
	if len(res.Records) != 0 {
		t.Fatalf("%d records counted", len(res.Records))
	}
	var st Stats
	for _, s := range d.Stats() {
		if s.Exporter == exp {
			st = s
		}
	}
	if st.NoAddress != 2 || st.Records != 0 {
		t.Fatalf("no address %d, records %d; want 2 and 0", st.NoAddress, st.Records)
	}
}
