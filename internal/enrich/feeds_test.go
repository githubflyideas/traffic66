package enrich

import (
	"math/rand/v2"
	"net/netip"
	"strings"
	"testing"
)

// The shapes of the public lists, as they are published.
func TestParsePublicListShapes(t *testing.T) {
	for _, c := range []struct {
		name, text                 string
		exact, nets, asns, skipped int
	}{
		{"spamhaus drop.txt", "; Spamhaus DROP List\n1.10.16.0/20 ; SBL256894\n1.19.0.0/16 ; SBL434604\n", 0, 2, 0, 0},
		{"spamhaus drop_v4.json", `{"cidr":"1.10.16.0/20","sblid":"SBL256894","rir":"apnic"}` + "\n" +
			`{"type":"metadata","timestamp":1796812004,"size":43107,"records":1}` + "\n", 0, 1, 0, 0},
		// every AS number of ASN-DROP, none of the metadata line
		{"spamhaus asndrop.json", `{"asn":245,"rir":"arin","domain":"x.com","cc":"US","asname":"PRC-AS"}` + "\n" +
			`{"asn":2601,"rir":"ripencc","domain":"y.net","cc":"UA","asname":"RADIOLINK-AS"}` + "\n" +
			`{"type":"metadata","timestamp":1796812004,"size":43107,"records":2}` + "\n", 0, 0, 2, 0},
		// a range is the network it covers, not its first address
		{"dshield block.txt", "#\n# comments\nStart\tEnd\tNetblock\tAttacks\tName\tCountry\temail\n" +
			"156.225.1.0\t156.225.1.255\t24\t349\tOCTL-AS-AP OceanBlue\tHK\tsam@example.com\n", 0, 1, 0, 0},
		{"abuse.ch feodo", "################\n# Feodo Tracker #\n50.16.16.211\n", 1, 0, 0, 0},
		// FireHOL level 1 carries bogons: they are left out, counted
		{"firehol level1", "#\n0.0.0.0/8\n1.10.16.0/20\n10.0.0.0/8\n100.64.0.0/10\n127.0.0.0/8\n169.254.0.0/16\n172.16.0.0/12\n192.168.0.0/16\n224.0.0.0/3\n", 0, 1, 0, 8},
		{"tor exits", "171.25.193.25\n2001:db8::1\n", 2, 0, 0, 0},
	} {
		e, err := ParseList(strings.NewReader(c.text))
		if err != nil {
			t.Fatal(c.name, err)
		}
		if len(e.Exact) != c.exact || len(e.Nets) != c.nets || len(e.ASNs) != c.asns || e.Skipped != c.skipped {
			t.Errorf("%s: exact %d nets %d asns %d skipped %d, want %d %d %d %d", c.name, len(e.Exact), len(e.Nets), len(e.ASNs), e.Skipped, c.exact, c.nets, c.asns, c.skipped)
		}
	}
	e, _ := ParseList(strings.NewReader("156.225.1.0\t156.225.1.255\t24\n"))
	if e.Nets[0] != netip.MustParsePrefix("156.225.1.0/24") {
		t.Fatal(e.Nets)
	}
	e, _ = ParseList(strings.NewReader(`{"asn":2601}` + "\n"))
	if e.ASNs[0] != 2601 {
		t.Fatal(e.ASNs)
	}
}

// A range becomes networks that hold every address of it and no other,
// for ranges that start and end anywhere (checked address by address).
func TestRangePrefixesExact(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	addr := func(v uint32) netip.Addr {
		return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
	}
	for i := 0; i < 2000; i++ {
		lo := 0x0b000000 + rng.Uint32N(1<<20)
		hi := lo + 1 + rng.Uint32N(3000)
		ps := rangePrefixes(addr(lo), addr(hi))
		for v := lo - 3; v <= hi+3; v++ {
			in := 0
			for _, p := range ps {
				if p.Contains(addr(v)) {
					in++
				}
			}
			want := 0
			if v >= lo && v <= hi {
				want = 1
			}
			if in != want {
				t.Fatalf("%v-%v: %v is in %d networks of %v", addr(lo), addr(hi), addr(v), in, ps)
			}
		}
	}
	// the whole of a /24 is one network
	if ps := rangePrefixes(netip.MustParseAddr("192.0.2.0"), netip.MustParseAddr("192.0.2.255")); len(ps) != 1 || ps[0].Bits() != 24 {
		t.Fatal(ps)
	}
}

// A list naming private space does not make the operator's hosts threats.
func TestListBogonsDoNotMatchOwnHosts(t *testing.T) {
	th := NewThreats()
	if _, err := th.Add("firehol", strings.NewReader("10.0.0.0/8\n192.168.0.0/16\n1.10.16.0/20\n")); err != nil {
		t.Fatal(err)
	}
	if m := th.Match(netip.MustParseAddr("10.1.2.3")); m != "" {
		t.Fatalf("own host matched %q", m)
	}
	if m := th.Match(netip.MustParseAddr("1.10.16.9")); m != "firehol" {
		t.Fatalf("listed network not matched: %q", m)
	}
}
