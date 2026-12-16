// Package loadgen makes the flow records of a data-centre egress router:
// three 100G uplinks to transit and peers, a few hundred customers behind
// it with their service addresses (VIPs), and the internet on the other
// side. It is for sizing and timing the store at the rate such a router
// exports, and for checking the answers against what was put in.
//
// The traffic is shaped the way it is on such a router, not uniformly:
//
//   - customers carry very different amounts (Zipf over customers, and
//     over the addresses of each customer);
//   - a few networks (CDNs, large eyeball ISPs) carry most of the traffic
//     and a long tail carries the rest (Zipf over ASes, and over the
//     addresses within each);
//   - most of it is served from the customers to the internet; the other
//     way is mostly small packets (requests, acknowledgements);
//   - it follows the day, with the evening peak;
//   - each AS is reached through one uplink, as BGP decides.
//
// Events can be added to it, each with exact ground truth: a DDoS against
// one VIP, a BGP change that moves ASes from one uplink to another, and an
// external address a few customers' hosts talk to (a threat-list hit).
//
// Records are sampled 1:N as a router's IPFIX/sFlow export is: one record
// per sampled packet, carrying N as its multiplier.
package loadgen

import (
	"fmt"
	"math"
	"math/rand/v2"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/flow"
)

// Config sets the size of the router and its traffic.
type Config struct {
	Seed uint64
	// PeakGbps is the traffic at the evening peak, both directions
	// together. Default 300.
	PeakGbps float64
	// Sampling is the 1:N rate of the export. Default 1000.
	Sampling uint32
	// Thin keeps one record in Thin and multiplies the rest into it, for
	// runs that need the shape but not the volume: the same bits per
	// second, Thin times fewer records. Default 1 (all of them).
	Thin int
	// Customers and the addresses each has. Default 300 customers.
	Customers int
	// ASes on the internet side. Default 5000.
	ASes int
	// TZ is the offset of the clock the day follows. Default +8h.
	TZ time.Duration
}

func (c *Config) defaults() {
	if c.PeakGbps == 0 {
		c.PeakGbps = 300
	}
	if c.Sampling == 0 {
		c.Sampling = 1000
	}
	if c.Thin <= 0 {
		c.Thin = 1
	}
	if c.Customers == 0 {
		c.Customers = 300
	}
	if c.ASes == 0 {
		c.ASes = 5000
	}
	if c.TZ == 0 {
		c.TZ = 8 * time.Hour
	}
}

// Exporter is the router; its uplinks are ifindex 1-3, the side towards
// the customers is ifindex 10.
var Exporter = netip.MustParseAddr("10.0.0.1")

const (
	CustomerIf = 10
	Uplinks    = 3
)

type customer struct {
	name   string
	prefix netip.Prefix
	addrs  int
	zipf   *rand.Zipf // over the customer's addresses
}

type as struct {
	asn  uint32
	cc   string
	org  string
	base netip.Addr // first of 4096 addresses
	up   uint32     // uplink it is reached through
}

// DDoS is a flood against one VIP.
type DDoS struct {
	From, To   time.Time
	Victim     netip.Addr
	Gbps       float64
	SrcPort    uint16 // reflection: NTP 123, DNS 53, memcached 11211
	PktSize    int
	Reflectors int
}

// Shift moves every AS reached through uplink From whose number is even
// to uplink To, at At.
type Shift struct {
	At       time.Time
	From, To uint32
}

// Contact is an external address some VIPs talk to every minute between
// From and To: a command-and-control server, say.
type Contact struct {
	From, To time.Time
	Bad      netip.Addr
	VIPs     []netip.Addr
	Port     uint16
}

// Gen makes the records.
type Gen struct {
	cfg       Config
	rng       *rand.Rand
	customers []customer
	custZipf  *rand.Zipf
	ases      []as
	asZipf    *rand.Zipf
	hostZipf  *rand.Zipf // over the 4096 addresses of an AS
	DDoS      []DDoS
	Shifts    []Shift
	Contacts  []Contact
}

var countries = []string{"CN", "US", "JP", "HK", "SG", "KR", "DE", "GB", "TW", "IN", "FR", "NL", "BR", "RU", "AU", "VN", "ID", "TH", "MY", "CA"}

// New makes the router, its customers and the internet behind it.
func New(cfg Config) *Gen {
	cfg.defaults()
	g := &Gen{cfg: cfg, rng: rand.New(rand.NewPCG(cfg.Seed, cfg.Seed^0x9e3779b97f4a7c15))}
	// customers: /24 to /28 each, from 45.64.0.0, the large ones with more
	base := netip.MustParseAddr("45.64.0.0").As4()
	next := uint32(base[0])<<24 | uint32(base[1])<<16
	for i := 0; i < cfg.Customers; i++ {
		// the first customers are the large ones, with the larger blocks
		bits := 28
		switch {
		case i < 3:
			bits = 22
		case i < 30:
			bits = 24
		case i < 100:
			bits = 26
		}
		n := 1 << (32 - bits)
		next = (next + uint32(n) - 1) &^ (uint32(n) - 1)
		a := netip.AddrFrom4([4]byte{byte(next >> 24), byte(next >> 16), byte(next >> 8), byte(next)})
		next += uint32(n)
		c := customer{name: fmt.Sprintf("cust%03d", i), prefix: netip.PrefixFrom(a, bits), addrs: n - 2}
		c.zipf = rand.NewZipf(g.rng, 1.2, 1, uint64(c.addrs-1))
		g.customers = append(g.customers, c)
	}
	g.custZipf = rand.NewZipf(g.rng, 1.1, 2, uint64(cfg.Customers-1))
	// ASes: 4096 addresses each from 11.0.0.0, a country each (the first
	// countries most), an uplink each
	for i := 0; i < cfg.ASes; i++ {
		off := uint32(11)<<24 + uint32(i)*4096
		cc := countries[int(float64(len(countries))*math.Pow(g.rng.Float64(), 2.5))]
		g.ases = append(g.ases, as{
			asn: uint32(64512 + i), cc: cc, org: fmt.Sprintf("AS-%d-%s", 64512+i, strings.ToLower(cc)),
			base: netip.AddrFrom4([4]byte{byte(off >> 24), byte(off >> 16), byte(off >> 8), byte(off)}),
			up:   uint32(1 + g.rng.IntN(Uplinks)),
		})
	}
	g.asZipf = rand.NewZipf(g.rng, 1.15, 3, uint64(cfg.ASes-1))
	g.hostZipf = rand.NewZipf(g.rng, 1.05, 4, 4095)
	return g
}

// Inventory is the inventory text naming every customer's network, as an
// operator would write it, so their addresses count as internal.
func (g *Gen) Inventory() string {
	var b strings.Builder
	b.WriteString("device 10.0.0.1 Egress router\n")
	for _, c := range g.customers {
		fmt.Fprintf(&b, "net %s %s\n", c.prefix, c.name)
	}
	return b.String()
}

// ASNTable is the AS table of the internet side, in the format the AS
// database loads (first, last, AS, country, name).
func (g *Gen) ASNTable() string {
	var b strings.Builder
	for _, a := range g.ases {
		last := a.base.As4()
		last[2] += 15
		last[3] = 255
		fmt.Fprintf(&b, "%s\t%s\t%d\t%s\t%s\n", a.base, netip.AddrFrom4(last), a.asn, a.cc, a.org)
	}
	return b.String()
}

// Customer returns the prefix of customer i (0 is the largest).
func (g *Gen) Customer(i int) netip.Prefix { return g.customers[i].prefix }

// VIP returns address j of customer i.
func (g *Gen) VIP(i, j int) netip.Addr { return addrAdd(g.customers[i].prefix.Addr(), uint32(1+j)) }

// External returns address j of the k-th AS (0 is the largest).
func (g *Gen) External(k, j int) netip.Addr { return addrAdd(g.ases[k].base, uint32(j)) }

// ASN is the number of the k-th AS.
func (g *Gen) ASN(k int) uint32 { return g.ases[k].asn }

func addrAdd(a netip.Addr, n uint32) netip.Addr {
	b := a.As4()
	v := uint32(b[0])<<24 | uint32(b[1])<<16 | uint32(b[2])<<8 | uint32(b[3])
	v += n
	return netip.AddrFrom4([4]byte{byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v)})
}

// Diurnal is the share of the peak at t: 0.35 at four in the morning,
// 1 at nine in the evening, on the configured clock.
func (g *Gen) Diurnal(t time.Time) float64 {
	h := float64(t.Add(g.cfg.TZ).Hour()) + float64(t.Minute())/60
	return 0.675 + 0.325*math.Cos(2*math.Pi*(h-21)/24)
}

// uplink is the uplink an AS is reached through at t.
func (g *Gen) uplink(a *as, t time.Time) uint32 {
	up := a.up
	for _, s := range g.Shifts {
		if !t.Before(s.At) && up == s.From && a.asn%2 == 0 {
			up = s.To
		}
	}
	return up
}

// service: a port, its protocol, the share of the traffic, the mean size
// of the packets served and of those received.
type service struct {
	port    uint16
	proto   uint8
	share   float64
	out, in int
}

var services = []service{
	{443, 6, 0.58, 1380, 90},   // HTTPS
	{443, 17, 0.17, 1250, 120}, // QUIC
	{80, 6, 0.12, 1350, 110},
	{53, 17, 0.01, 180, 75},
	{8080, 6, 0.04, 1200, 100},
	{1935, 6, 0.03, 1400, 80}, // RTMP
	{22, 6, 0.01, 400, 120},
	{25, 6, 0.01, 600, 200},
	{3306, 6, 0.01, 800, 300},
	{8443, 6, 0.02, 1300, 100},
}

// Outbound share of the bits: what the customers serve.
const outShare = 0.82

// Minute calls emit with the records of the minute that starts at m, in
// chunks of at most chunk records, and returns how many it made and the
// bits on the wire they stand for (multiplied out, before thinning).
func (g *Gen) Minute(m time.Time, chunk int, emit func([]flow.Record)) (n int, bits float64) {
	m = m.UTC().Truncate(time.Minute)
	mult := float64(g.cfg.Sampling) * float64(g.cfg.Thin)
	recs := make([]flow.Record, 0, chunk)
	push := func(r flow.Record) {
		recs = append(recs, r)
		n++
		bits += float64(r.Bytes) * float64(r.Mult) * 8
		if len(recs) == chunk {
			emit(recs)
			recs = make([]flow.Record, 0, chunk)
		}
	}
	at := func() time.Time { return m.Add(time.Duration(g.rng.IntN(60000)) * time.Millisecond) }
	// the normal traffic: bytes of the minute, split by direction and
	// service; one record per sampled (and kept) packet
	total := g.cfg.PeakGbps * 1e9 / 8 * 60 * g.Diurnal(m)
	for _, sv := range services {
		for _, out := range []bool{true, false} {
			by := total * sv.share
			size := sv.in
			if out {
				by *= outShare
				size = sv.out
			} else {
				by *= 1 - outShare
			}
			// sampled packets until the bytes of the minute are spent, so
			// the rate is what was asked whatever the sizes drawn
			budget := by / mult
			for acc := 0.0; acc < budget; {
				// sizes spread around the mean, within an Ethernet frame
				sz := max(40, min(1500, size/2+g.rng.IntN(size+1)))
				if acc+float64(sz) > budget && g.rng.Float64() > (budget-acc)/float64(sz) {
					break
				}
				acc += float64(sz)
				c := &g.customers[g.custZipf.Uint64()]
				vip := addrAdd(c.prefix.Addr(), uint32(1+c.zipf.Uint64()))
				a := &g.ases[g.asZipf.Uint64()]
				ext := addrAdd(a.base, uint32(g.hostZipf.Uint64()))
				up := g.uplink(a, m)
				ts := at()
				r := flow.Record{Start: ts, End: ts, Proto: sv.proto, Bytes: uint64(sz), Packets: 1,
					Mult: mult, Sampling: g.cfg.Sampling, SamplingKnown: true,
					Exporter: Exporter, Source: flow.SrcIPFIX}
				eph := uint16(32768 + g.rng.IntN(28000))
				if out { // VIP -> internet
					r.Src, r.Dst, r.SrcPort, r.DstPort, r.InIf, r.OutIf = vip, ext, sv.port, eph, CustomerIf, up
				} else {
					r.Src, r.Dst, r.SrcPort, r.DstPort, r.InIf, r.OutIf = ext, vip, eph, sv.port, up, CustomerIf
				}
				if sv.proto == 6 {
					r.TCPFlags = 0x10
				}
				push(r)
			}
		}
	}
	// a flood: reflectors all over the internet, to one VIP
	for _, d := range g.DDoS {
		if m.Before(d.From) || !m.Before(d.To) {
			continue
		}
		pkts := d.Gbps * 1e9 / 8 * 60 / float64(d.PktSize) / mult
		for i := 0; i < int(pkts); i++ {
			a := &g.ases[g.rng.IntN(len(g.ases))]
			src := addrAdd(a.base, uint32(g.rng.IntN(max(1, min(4096, d.Reflectors/len(g.ases)+1)))))
			ts := at()
			push(flow.Record{Start: ts, End: ts, Src: src, Dst: d.Victim, SrcPort: d.SrcPort, DstPort: uint16(1024 + g.rng.IntN(60000)),
				Proto: 17, Bytes: uint64(d.PktSize), Packets: 1, Mult: mult, Sampling: g.cfg.Sampling, SamplingKnown: true,
				InIf: g.uplink(a, m), OutIf: CustomerIf, Exporter: Exporter, Source: flow.SrcIPFIX})
		}
	}
	// a few hosts talking to one bad address: one sampled packet each a minute
	for _, c := range g.Contacts {
		if m.Before(c.From) || !m.Before(c.To) {
			continue
		}
		up := uint32(1)
		if k := g.asOf(c.Bad); k >= 0 {
			up = g.uplink(&g.ases[k], m)
		}
		for _, v := range c.VIPs {
			ts := at()
			push(flow.Record{Start: ts, End: ts, Src: v, Dst: c.Bad, SrcPort: uint16(40000 + g.rng.IntN(20000)), DstPort: c.Port,
				Proto: 6, Bytes: 120, Packets: 1, Mult: mult, Sampling: g.cfg.Sampling, SamplingKnown: true, TCPFlags: 0x18,
				InIf: CustomerIf, OutIf: up, Exporter: Exporter, Source: flow.SrcIPFIX})
		}
	}
	if len(recs) > 0 {
		emit(recs)
	}
	return n, bits
}

// asOf is the index of the AS an address belongs to, or -1.
func (g *Gen) asOf(a netip.Addr) int {
	i := sort.Search(len(g.ases), func(i int) bool { return a.Less(g.ases[i].base) }) - 1
	if i < 0 || addrAdd(g.ases[i].base, 4095).Less(a) {
		return -1
	}
	return i
}
