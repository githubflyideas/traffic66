// Package enrich adds names and context to flow endpoints: locality,
// client/server role, service, ASN and country, threat lists and the
// operator's own inventory.
package enrich

import (
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"math"
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/billprice"
	"github.com/githubflyideas/traffic66/internal/geo"
)

// ---------------------------------------------------------------- locality

var specialNets = mustPrefixes(
	"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10",
	"127.0.0.0/8", "169.254.0.0/16", "fc00::/7", "fe80::/10", "::1/128",
)

func mustPrefixes(ss ...string) []netip.Prefix {
	out := make([]netip.Prefix, len(ss))
	for i, s := range ss {
		out[i] = netip.MustParsePrefix(s)
	}
	return out
}

// ---------------------------------------------------------------- inventory

// Network is a named address range from the inventory, optionally with
// the country it is in ("net 10.1.0.0/16 Tokyo office country=JP").
type Network struct {
	Prefix  netip.Prefix
	Name    string
	Country string
}

// Iface is a named interface of an exporter.
type Iface struct {
	Name    string
	Speed   uint64 // bits per second, 0 if unknown
	Tag     string // a short label such as "uplink" (tag=)
	Default bool   // the interface the pages show by default (default)
	ISP     string // the carrier this interface goes out to (isp=)
	Circuit string // the carrier's circuit ID for that line (circuit=)
}

// Place is where a device stands: the room and the rack, as written on
// its device line (room=, rack=). It is there to be drawn, so that
// somebody can see which room, rack, device, port and circuit a flow
// came through; nothing is looked up or checked against it.
type Place struct {
	Room string
	Rack string
}

// attr reads an attribute value. Values cannot hold spaces on a line that
// is split on spaces, so a space is written as "_" and read back as one.
func attr(v string) string { return strings.ReplaceAll(v, "_", " ") }

// attrOut writes an attribute value, the other way round.
func attrOut(v string) string { return strings.Join(strings.Fields(v), "_") }

// Inventory holds operator-provided names. All fields are optional.
type Inventory struct {
	mu sync.RWMutex
	// smu makes a change one step: read what is there, edit it, apply it
	// and write the file. Without it two edits at once each started from
	// the same text and the second undid the first, and the file could be
	// written in the other order than the changes were applied.
	smu       sync.Mutex
	networks  []Network // longest prefix first
	devices   map[netip.Addr]string
	places    map[netip.Addr]Place
	ifaces    map[string]Iface // "exporter/ifindex"
	hosts     map[netip.Addr]string
	unsampled map[netip.Addr]bool
	snmp      []SNMPTarget
	products  []Product // in the order their lines are written
	pools     []Pool    // billing pools, in the order their lines are written
	currency  Currency
	watches   []Watch // in the order their lines are written
	// autoIfs are interface names learned from the devices (SNMP ifName);
	// names written in the inventory always win.
	autoIfs map[string]Iface
	path    string
	text    string
}

// SNMPTarget is an "snmp" inventory line.
type SNMPTarget struct {
	Exporter  netip.Addr
	Host      netip.AddrPort
	Community string
}

// Product is a "product" inventory line: a product line of the operator's
// business, naming the service addresses (VIPs) that belong to it. The
// traffic of its VIPs is billed together, so an address belongs to at
// most one product: Parse refuses a second claim, because counting one
// address into two bills is the kind of mistake that is found by the
// customer, not by the operator.
type Product struct {
	Name string
	VIPs []netip.Addr
	// Billing is the pricing written on the line (billing=95 ... or
	// billing=volume ...), nil when the line prices nothing: the
	// line's volume and 95th percentile are shown, no amount guessed.
	Billing *billprice.Config
}

// Pool is a "pool" inventory line: several product lines and single
// addresses billed as one — one 95th percentile over the merged
// samples, or one volume, sharing one commit or allowance. Members
// are product names (a space written as "_") or single addresses.
// A member product's own billing fields, if it has any, do not price
// it while it stands in a pool: the pool's amount is the bill, and
// the member rows say so instead of counting twice.
type Pool struct {
	Name    string
	Members []string // member product names, in the order written
	Addrs   []netip.Addr
	Billing *billprice.Config
	line    int
}

// Currency is how amounts are written: the symbol and its decimal
// places, from a "currency" inventory line. The default is yen,
// no decimals.
type Currency struct {
	Symbol   string
	Decimals int
}

// Watch is a "watch" inventory line: limits on the traffic of one product
// line or one address, checked by the detector (see detect/volume.go).
//
//	watch <product or address> [dir=in|out|total] [max=<rate>] [min=<rate>]
//	      [surge=<pct>%] [drop=<pct>%] [for=<minutes>m]
//
// Rates are bits per second with a k, M or G suffix (decimal). surge and
// drop are measured against the same time one week earlier: at least that
// many percent above, or below. A limit counts when it has held for the
// whole of "for" (default 10 minutes, 5 to 60).
type Watch struct {
	Target  string       // the product's name, or the address as written
	Product string       // the product's name; empty for a single address
	Addrs   []netip.Addr // the product's VIPs, or the one address
	Dir     string       // "total" (default), "in" or "out"
	Max     float64      // bits per second; 0: not set
	Min     float64      // bits per second; 0: not set
	Surge   float64      // fraction above the baseline (1.5 = 150%); 0: not set
	Drop    float64      // fraction below the baseline (0.5 = 50%); 0: not set
	For     time.Duration
	// MinBase is the least usual rate, bits per second, a surge or a drop
	// is judged against; 0 is the detector's own floor. Auto marks a
	// watch the alert rule made rather than an inventory line.
	MinBase float64
	Auto    bool
	VIPOf   string // the alert rule's address: the product line it is a VIP of
	line    int    // its line in the inventory text, for messages
}

// WatchMaxAddrs bounds the addresses one watch covers: the billing
// query it is answered with takes no more.
const WatchMaxAddrs = 256

func parseRate(v string) (float64, error) {
	m := 1.0
	switch {
	case strings.HasSuffix(v, "k"), strings.HasSuffix(v, "K"):
		m, v = 1e3, v[:len(v)-1]
	case strings.HasSuffix(v, "M"):
		m, v = 1e6, v[:len(v)-1]
	case strings.HasSuffix(v, "G"):
		m, v = 1e9, v[:len(v)-1]
	}
	x, err := strconv.ParseFloat(v, 64)
	if err != nil || math.IsNaN(x) || math.IsInf(x, 0) || x <= 0 || x*m > 1e13 {
		return 0, fmt.Errorf("bad rate")
	}
	return x * m, nil
}

func parsePct(v string) (float64, error) {
	x, err := strconv.ParseFloat(strings.TrimSuffix(v, "%"), 64)
	if err != nil || math.IsNaN(x) || x <= 0 || x > 100000 {
		return 0, fmt.Errorf("bad percentage")
	}
	return x / 100, nil
}

// parseWatch reads the fields of a watch line after the keyword. The
// target is the words before the first key=value field, so a product
// name with spaces is written as it is read; it is resolved against the
// product lines by the caller.
func parseWatch(f []string) (Watch, error) {
	w := Watch{Dir: "total", For: 10 * time.Minute}
	i := 0
	for i < len(f) && !strings.Contains(f[i], "=") {
		i++
	}
	w.Target = strings.Join(f[:i], " ")
	if w.Target == "" {
		return w, fmt.Errorf("watch needs a product name or an address")
	}
	seen := map[string]bool{}
	for _, kv := range f[i:] {
		k, v, ok := strings.Cut(kv, "=")
		k = strings.ToLower(k)
		if !ok || v == "" {
			return w, fmt.Errorf("bad field %q (key=value)", kv)
		}
		if seen[k] {
			return w, fmt.Errorf("%s is written twice", k)
		}
		seen[k] = true
		var err error
		switch k {
		case "dir":
			if v != "in" && v != "out" && v != "total" {
				return w, fmt.Errorf("dir is in, out or total")
			}
			w.Dir = v
		case "max":
			w.Max, err = parseRate(v)
		case "min":
			w.Min, err = parseRate(v)
		case "surge":
			w.Surge, err = parsePct(v)
		case "drop":
			w.Drop, err = parsePct(v)
			if err == nil && w.Drop >= 1 {
				err = fmt.Errorf("drop is below 100%%")
			}
		case "for":
			var n int
			n, err = strconv.Atoi(strings.TrimSuffix(v, "m"))
			if err == nil && (n < 5 || n > 60) {
				err = fmt.Errorf("for is 5 to 60 minutes")
			}
			w.For = time.Duration(n) * time.Minute
		default:
			return w, fmt.Errorf("unknown field %s", k)
		}
		if err != nil {
			return w, fmt.Errorf("%s=%s: %v", k, v, err)
		}
	}
	if w.Max == 0 && w.Min == 0 && w.Surge == 0 && w.Drop == 0 {
		return w, fmt.Errorf("watch needs at least one of max, min, surge, drop")
	}
	if w.Max > 0 && w.Min > 0 && w.Min >= w.Max {
		return w, fmt.Errorf("min is not below max")
	}
	return w, nil
}

// splitFields reads a line's name and its key=value fields: the name
// is every word before the first field, the fields after it may stand
// in any order, and an unknown or repeated field is refused with the
// fields that exist — a mistyped key must not price nothing quietly.
func splitFields(f []string) (string, map[string]string, error) {
	i := 0
	for i < len(f) && !strings.Contains(f[i], "=") {
		i++
	}
	fields := map[string]string{}
	for _, kv := range f[i:] {
		k, v, ok := strings.Cut(kv, "=")
		k = strings.ToLower(k)
		if !ok || v == "" {
			return "", nil, fmt.Errorf("bad field %q (key=value)", kv)
		}
		if fields[k] != "" {
			return "", nil, fmt.Errorf("%s is written twice", k)
		}
		switch k {
		case "vip", "members":
		default:
			if !billprice.Fields[k] {
				return "", nil, fmt.Errorf("unknown field %s (vip, members, billing, commit, included, price, dir, tiers)", k)
			}
		}
		fields[k] = v
	}
	return strings.Join(f[:i], " "), fields, nil
}

func findProduct(prods []Product, name string) (Product, bool) {
	for _, p := range prods {
		if p.Name == name {
			return p, true
		}
	}
	return Product{}, false
}

// defaultDecimals is how many decimal places a currency symbol is
// usually written with; the line may say otherwise.
func defaultDecimals(symbol string) int {
	switch symbol {
	case "¥", "￥", "₩", "円", "JPY", "KRW":
		return 0
	}
	return 2
}

func NewInventory() *Inventory {
	return &Inventory{devices: map[netip.Addr]string{}, places: map[netip.Addr]Place{}, ifaces: map[string]Iface{}, hosts: map[netip.Addr]string{}, unsampled: map[netip.Addr]bool{}, autoIfs: map[string]Iface{}}
}

// LoadInventory reads the inventory file. A missing file is not an error.
func LoadInventory(path string) (*Inventory, error) {
	inv := NewInventory()
	inv.path = path
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return inv, nil
	}
	if err != nil {
		return nil, err
	}
	if err := inv.Parse(string(b)); err != nil {
		return nil, err
	}
	return inv, nil
}

// Parse replaces the inventory with the given text. Lines:
//
//	net    10.10.0.0/16   Office LAN
//	device 10.0.0.1       Core router       [unsampled]
//	iface  10.0.0.1 3     Uplink ISP-A 1G   [speed=1000000000]
//	host   10.10.3.27     Finance PC
//	snmp   10.0.0.1 public [192.168.1.1[:161]]
//	product Shop vip=203.0.113.10,203.0.113.11 [billing=95 commit=300Mbps price=3000/Mbps]
//	pool All members=Shop,Mail_Service billing=volume included=1TB price=10/GB
//	currency ¥
//
// An snmp line polls the device's interface counters with SNMPv2c; the
// optional last field is where to send the queries when the management
// address differs from the address the flows come from.
func (inv *Inventory) Parse(text string) error {
	nets := []Network{}
	devs := map[netip.Addr]string{}
	places := map[netip.Addr]Place{}
	ifs := map[string]Iface{}
	hosts := map[netip.Addr]string{}
	uns := map[netip.Addr]bool{}
	var snmps []SNMPTarget
	bl := &billingLines{prodVIP: map[netip.Addr]string{},
		currency: Currency{Symbol: "¥", Decimals: 0}}
	var watches []Watch
	watchLine := map[string]int{} // target -> its line, for the message when it is written twice
	for n, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Fields(line)
		bad := func(msg string) error { return fmt.Errorf("line %d: %s", n+1, msg) }
		switch strings.ToLower(f[0]) {
		case "net":
			if len(f) < 3 {
				return bad("net needs a prefix and a name")
			}
			p, err := netip.ParsePrefix(f[1])
			if err != nil {
				return bad("bad prefix " + f[1])
			}
			nw := Network{Prefix: p.Masked()}
			var words []string
			for _, w := range f[2:] {
				if k, v, ok := strings.Cut(w, "="); ok && strings.EqualFold(k, "country") {
					if len(v) != 2 {
						return bad("country must be a two-letter code such as JP: " + v)
					}
					nw.Country = strings.ToUpper(v)
					continue
				}
				words = append(words, w)
			}
			if len(words) == 0 {
				return bad("net needs a prefix and a name")
			}
			nw.Name = strings.Join(words, " ")
			nets = append(nets, nw)
		case "device":
			if len(f) < 3 {
				return bad("device needs an address and a name")
			}
			a, err := netip.ParseAddr(f[1])
			if err != nil {
				return bad("bad address " + f[1])
			}
			words := []string{}
			var pl Place
			for _, w := range f[2:] {
				if v, ok := strings.CutPrefix(w, "room="); ok {
					pl.Room = attr(v)
					continue
				}
				if v, ok := strings.CutPrefix(w, "rack="); ok {
					pl.Rack = attr(v)
					continue
				}
				if strings.EqualFold(w, "unsampled") {
					uns[a] = true
					continue
				}
				// sampling= was a hand-set rate for devices that do not
				// declare one; the rate is now always the device's own. A
				// line from an older inventory still loads, the word dropped
				// rather than read into the device's name.
				if strings.HasPrefix(strings.ToLower(w), "sampling=") {
					continue
				}
				words = append(words, w)
			}
			devs[a] = strings.Join(words, " ")
			if pl != (Place{}) {
				places[a] = pl
			}
		case "iface":
			if len(f) < 4 {
				return bad("iface needs an address, an index and a name")
			}
			a, err := netip.ParseAddr(f[1])
			if err != nil {
				return bad("bad address " + f[1])
			}
			idx, err := strconv.ParseUint(f[2], 10, 32)
			if err != nil {
				return bad("bad ifindex " + f[2])
			}
			it := Iface{}
			words := []string{}
			for _, w := range f[3:] {
				if strings.HasPrefix(w, "speed=") {
					// a speed that cannot be read ("fast") is refused: read
					// as 0 it would quietly drop the interface's utilisation
					sp, err := parseSpeed(strings.TrimPrefix(w, "speed="))
					if err != nil {
						return bad("speed= is bits per second, e.g. speed=1000000000 or speed=1G: " + w)
					}
					it.Speed = sp
					continue
				}
				if strings.HasPrefix(w, "tag=") {
					it.Tag = strings.TrimPrefix(w, "tag=")
					continue
				}
				if w == "default" {
					it.Default = true
					continue
				}
				if v, ok := strings.CutPrefix(w, "isp="); ok {
					it.ISP = attr(v)
					continue
				}
				if v, ok := strings.CutPrefix(w, "circuit="); ok {
					it.Circuit = v
					continue
				}
				if w == "billed" {
					// marked a circuit for the 95th-percentile bill, which
					// is gone; a line written then still loads
					continue
				}
				words = append(words, w)
			}
			it.Name = strings.Join(words, " ")
			ifs[fmt.Sprintf("%s/%d", a, idx)] = it
		case "snmp":
			if len(f) < 3 || len(f) > 4 {
				return bad("snmp needs an exporter address, a community and optionally a management address")
			}
			a, err := netip.ParseAddr(f[1])
			if err != nil {
				return bad("bad address " + f[1])
			}
			host := netip.AddrPortFrom(a, 161)
			if len(f) == 4 {
				if ap, err := netip.ParseAddrPort(f[3]); err == nil {
					host = ap
				} else if ha, err := netip.ParseAddr(f[3]); err == nil {
					host = netip.AddrPortFrom(ha, 161)
				} else {
					return bad("bad management address " + f[3])
				}
			}
			snmps = append(snmps, SNMPTarget{Exporter: a, Host: host, Community: f[2]})
		case "host":
			if len(f) < 3 {
				return bad("host needs an address and a name")
			}
			a, err := netip.ParseAddr(f[1])
			if err != nil {
				return bad("bad address " + f[1])
			}
			hosts[a] = strings.Join(f[2:], " ")
		case "product", "pool", "currency":
			var err error
			switch strings.ToLower(f[0]) {
			case "product":
				err = bl.productLine(f, n)
			case "pool":
				err = bl.poolLine(f, n)
			case "currency":
				err = bl.currencyLine(f, n)
			}
			if err != nil {
				return err
			}
		case "watch":
			w, err := parseWatch(f[1:])
			if err != nil {
				return bad(err.Error())
			}
			if first, dup := watchLine[w.Target+"/"+w.Dir]; dup {
				return bad(fmt.Sprintf("%s (%s) is already watched on line %d", w.Target, w.Dir, first))
			}
			watchLine[w.Target+"/"+w.Dir] = n + 1
			// the product lines are all read before a watch is resolved
			// (below), so the order of the lines does not matter
			w.line = n + 1
			watches = append(watches, w)
		default:
			return bad("unknown keyword " + f[0])
		}
	}
	for i := range watches {
		w := &watches[i]
		for _, p := range bl.prods {
			if p.Name == w.Target {
				w.Product, w.Addrs = p.Name, p.VIPs
			}
		}
		if w.Product == "" {
			a, err := netip.ParseAddr(w.Target)
			if err != nil {
				return fmt.Errorf("line %d: %s is neither a product line nor an address", w.line, w.Target)
			}
			w.Addrs = []netip.Addr{a.Unmap()}
		}
		if len(w.Addrs) > WatchMaxAddrs {
			return fmt.Errorf("line %d: %s has more than %d addresses", w.line, w.Target, WatchMaxAddrs)
		}
	}
	if err := bl.resolvePools(); err != nil {
		return err
	}
	sort.SliceStable(nets, func(i, j int) bool { return nets[i].Prefix.Bits() > nets[j].Prefix.Bits() })
	inv.mu.Lock()
	inv.places = places
	inv.networks, inv.devices, inv.ifaces, inv.hosts, inv.unsampled, inv.snmp, inv.text = nets, devs, ifs, hosts, uns, snmps, text
	inv.products = bl.prods
	inv.pools = bl.pools
	inv.currency = bl.currency
	inv.watches = watches
	inv.mu.Unlock()
	return nil
}

// Watches returns the watch lines, in the order they are written, each
// with a copy of its address list.
func (inv *Inventory) Watches() []Watch {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	out := make([]Watch, len(inv.watches))
	for i, w := range inv.watches {
		w.Addrs = append([]netip.Addr(nil), w.Addrs...)
		out[i] = w
	}
	return out
}

// Save validates, applies and writes the inventory text.
func (inv *Inventory) Save(text string) error {
	inv.smu.Lock()
	defer inv.smu.Unlock()
	return inv.save(text)
}

// save is Save with inv.smu held.
func (inv *Inventory) save(text string) error {
	if err := inv.Parse(text); err != nil {
		return err
	}
	if inv.path == "" {
		return nil
	}
	return atomicfile.WriteFile(inv.path, []byte(text), 0o644)
}

// DefaultIface is the interface marked default, as "exporter/ifindex".
func (inv *Inventory) DefaultIface() string {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	for k, it := range inv.ifaces {
		if it.Default {
			return k
		}
	}
	return ""
}

// SetIface names, tags or marks as default one interface, editing its
// iface line in the names (or adding one). Only one interface is default.
// The carrier and circuit written on the line are kept.
func (inv *Inventory) SetIface(exporter netip.Addr, idx uint32, name, tag string, def bool) error {
	return inv.editIface(exporter, idx, func(it *Iface) {
		it.Name, it.Tag, it.Default = name, tag, def
	})
}

// SetCircuit names an interface and says which carrier and circuit it goes
// out to, keeping its tag, speed and default mark.
func (inv *Inventory) SetCircuit(exporter netip.Addr, idx uint32, name, isp, circuit string) error {
	return inv.editIface(exporter, idx, func(it *Iface) {
		it.Name, it.ISP, it.Circuit = name, isp, circuit
	})
}

// editIface rewrites one iface line, in place, from what the line already
// says changed by edit. A line not there yet is added at the end.
func (inv *Inventory) editIface(exporter netip.Addr, idx uint32, edit func(*Iface)) error {
	inv.smu.Lock()
	defer inv.smu.Unlock()
	inv.mu.RLock()
	it := inv.ifaces[fmt.Sprintf("%s/%d", exporter, idx)]
	inv.mu.RUnlock()
	edit(&it)
	it.Name = strings.Join(strings.Fields(it.Name), " ")
	if it.Name == "" {
		it.Name = fmt.Sprintf("#%d", idx)
	}
	line := fmt.Sprintf("iface %s %d %s", exporter, idx, it.Name)
	if it.Speed != 0 {
		line += fmt.Sprintf(" speed=%d", it.Speed)
	}
	if t := attrOut(it.Tag); t != "" {
		line += " tag=" + t
	}
	if v := attrOut(it.ISP); v != "" {
		line += " isp=" + v
	}
	if v := attrOut(it.Circuit); v != "" {
		line += " circuit=" + v
	}
	if it.Default {
		line += " default"
	}
	idxs := strconv.FormatUint(uint64(idx), 10)
	return inv.editLine(func(f []string) bool {
		return len(f) >= 3 && f[0] == "iface" && f[1] == exporter.String() && f[2] == idxs
	}, line, func(f []string, ln string) string {
		// only one default: take it off the other interfaces
		if it.Default && len(f) > 0 && f[0] == "iface" && strings.Contains(" "+ln+" ", " default ") {
			return strings.TrimSpace(strings.Replace(" "+ln+" ", " default ", " ", 1))
		}
		return ln
	})
}

// SetDevice names a device and says which room and rack it stands in,
// keeping what else its device line says (unsampled).
func (inv *Inventory) SetDevice(a netip.Addr, name, room, rack string) error {
	inv.smu.Lock()
	defer inv.smu.Unlock()
	inv.mu.RLock()
	uns := inv.unsampled[a]
	inv.mu.RUnlock()
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		name = a.String()
	}
	line := fmt.Sprintf("device %s %s", a, name)
	if v := attrOut(room); v != "" {
		line += " room=" + v
	}
	if v := attrOut(rack); v != "" {
		line += " rack=" + v
	}
	if uns {
		line += " unsampled"
	}
	return inv.editLine(func(f []string) bool {
		return len(f) >= 2 && f[0] == "device" && f[1] == a.String()
	}, line, nil)
}

// editLine replaces the first line match accepts with line (dropping any
// further ones) or appends it, passes every other line through other when
// it is given, and saves. inv.smu must be held.
func (inv *Inventory) editLine(match func([]string) bool, line string, other func([]string, string) string) error {
	lines := strings.Split(strings.TrimRight(inv.Text(), "\n"), "\n")
	if len(lines) == 1 && lines[0] == "" {
		lines = nil
	}
	out := make([]string, 0, len(lines)+1)
	at := -1
	for _, ln := range lines {
		var f []string
		if t := strings.TrimSpace(ln); !strings.HasPrefix(t, "#") {
			f = strings.Fields(t)
		}
		if match(f) {
			if at < 0 {
				at = len(out)
				out = append(out, line)
			}
			continue
		}
		if other != nil {
			ln = other(f, ln)
		}
		out = append(out, ln)
	}
	if at < 0 {
		out = append(out, line)
	}
	return inv.save(strings.Join(out, "\n") + "\n")
}

func (inv *Inventory) Text() string {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	return inv.text
}

// Networks returns the named networks (the "net" lines: IP groups
// with a name and a prefix), longest prefix first.
func (inv *Inventory) Networks() []Network {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	return append([]Network(nil), inv.networks...)
}

// Network returns the named network containing a, if any.
func (inv *Inventory) Network(a netip.Addr) (Network, bool) {
	a = a.Unmap()
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	for _, n := range inv.networks {
		if n.Prefix.Contains(a) {
			return n, true
		}
	}
	return Network{}, false
}

// Internal reports whether a belongs to the operator's own address space:
// private/special ranges plus every inventory network.
func (inv *Inventory) Internal(a netip.Addr) bool {
	a = a.Unmap()
	for _, p := range specialNets {
		if p.Contains(a) {
			return true
		}
	}
	_, ok := inv.Network(a)
	return ok
}

func (inv *Inventory) Device(a netip.Addr) string {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	return inv.devices[a]
}

// PlaceOf is the room and rack written on a device's line.
func (inv *Inventory) PlaceOf(a netip.Addr) Place {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	return inv.places[a]
}

// Devices lists the devices the inventory names.
func (inv *Inventory) Devices() []netip.Addr {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	out := make([]netip.Addr, 0, len(inv.devices))
	for a := range inv.devices {
		out = append(out, a)
	}
	return out
}

// Circuits lists the interfaces that have a carrier or a circuit written
// on their line, keyed "exporter/ifindex".
func (inv *Inventory) Circuits() map[string]Iface {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	out := map[string]Iface{}
	for k, it := range inv.ifaces {
		if it.ISP != "" || it.Circuit != "" {
			out[k] = it
		}
	}
	return out
}

func (inv *Inventory) Iface(exporter netip.Addr, idx uint32) Iface {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	k := fmt.Sprintf("%s/%d", exporter, idx)
	it, ok := inv.ifaces[k]
	auto := inv.autoIfs[k]
	if !ok {
		return auto
	}
	if it.Speed == 0 {
		it.Speed = auto.Speed
	}
	return it
}

// SetAutoIface records a name and speed learned from the device.
func (inv *Inventory) SetAutoIface(exporter netip.Addr, idx uint32, name string, speed uint64) {
	inv.mu.Lock()
	defer inv.mu.Unlock()
	if inv.autoIfs == nil {
		inv.autoIfs = map[string]Iface{}
	}
	inv.autoIfs[fmt.Sprintf("%s/%d", exporter, idx)] = Iface{Name: name, Speed: speed}
}

// SNMPTargets returns the devices to poll.
func (inv *Inventory) SNMPTargets() []SNMPTarget {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	return append([]SNMPTarget(nil), inv.snmp...)
}

// Products returns the product lines, in the order their lines are
// written, each with a copy of its VIP list.
func (inv *Inventory) Products() []Product {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	out := make([]Product, len(inv.products))
	for i, p := range inv.products {
		out[i] = Product{Name: p.Name, VIPs: append([]netip.Addr(nil), p.VIPs...), Billing: p.Billing}
	}
	return out
}

// Product returns the product line of the given name.
func (inv *Inventory) Product(name string) (Product, bool) {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	for _, p := range inv.products {
		if p.Name == name {
			return Product{Name: p.Name, VIPs: append([]netip.Addr(nil), p.VIPs...), Billing: p.Billing}, true
		}
	}
	return Product{}, false
}

// ProductOf returns the product line an address belongs to, if any.
func (inv *Inventory) ProductOf(a netip.Addr) (Product, bool) {
	a = a.Unmap()
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	for _, p := range inv.products {
		for _, v := range p.VIPs {
			if v == a {
				return Product{Name: p.Name, VIPs: append([]netip.Addr(nil), p.VIPs...), Billing: p.Billing}, true
			}
		}
	}
	return Product{}, false
}

// Pools returns the billing pools, in the order their lines are
// written, each with copies of its member and address lists.
func (inv *Inventory) Pools() []Pool {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	out := make([]Pool, len(inv.pools))
	for i, p := range inv.pools {
		out[i] = Pool{Name: p.Name, Members: append([]string(nil), p.Members...),
			Addrs: append([]netip.Addr(nil), p.Addrs...), Billing: p.Billing}
	}
	return out
}

// Pool returns the billing pool of the given name.
func (inv *Inventory) Pool(name string) (Pool, bool) {
	for _, p := range inv.Pools() {
		if p.Name == name {
			return p, true
		}
	}
	return Pool{}, false
}

// PoolOfProduct returns the pool a product line stands in, if any.
func (inv *Inventory) PoolOfProduct(name string) (Pool, bool) {
	for _, p := range inv.Pools() {
		for _, m := range p.Members {
			if m == name {
				return p, true
			}
		}
	}
	return Pool{}, false
}

// Currency is how amounts are written; yen with no decimals until a
// currency line says otherwise.
func (inv *Inventory) Currency() Currency {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	if inv.currency.Symbol == "" {
		return Currency{Symbol: "¥", Decimals: 0}
	}
	return inv.currency
}

// BillingObjects is every priced object and its addresses, keyed
// "product:<name>" or "pool:<name>": the objects whose 5-minute
// samples the store materialises. Unpriced objects are not in it.
func (inv *Inventory) BillingObjects() map[string][]netip.Addr {
	out := map[string][]netip.Addr{}
	for _, p := range inv.Products() {
		if p.Billing != nil {
			out["product:"+p.Name] = p.VIPs
		}
	}
	for _, p := range inv.Pools() {
		out["pool:"+p.Name] = p.Addrs
	}
	return out
}

func (inv *Inventory) Host(a netip.Addr) string {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	return inv.hosts[a.Unmap()]
}

// Hosts returns a copy of all named hosts keyed by address text.
func (inv *Inventory) Hosts() map[string]string {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	out := make(map[string]string, len(inv.hosts))
	for a, n := range inv.hosts {
		out[a.String()] = n
	}
	return out
}

func (inv *Inventory) Unsampled() map[netip.Addr]bool {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	out := map[netip.Addr]bool{}
	for a := range inv.unsampled {
		out[a] = true
	}
	return out
}

// SegmentCountries maps network names to the country set for them.
func (inv *Inventory) SegmentCountries() map[string]string {
	inv.mu.RLock()
	defer inv.mu.RUnlock()
	out := map[string]string{}
	for _, n := range inv.networks {
		if n.Country != "" {
			out[n.Name] = n.Country
		}
	}
	return out
}

// Segment names the network a client belongs to: the inventory name, or a
// /24 (IPv4) or /48 (IPv6) when unnamed.
func (inv *Inventory) Segment(a netip.Addr) string {
	a = a.Unmap()
	if n, ok := inv.Network(a); ok {
		return n.Name
	}
	bits := 24
	if a.Is6() {
		bits = 48
	}
	p, _ := a.Prefix(bits)
	return p.String()
}

// ---------------------------------------------------------------- ASN/geo

type asRange struct {
	lo, hi netip.Addr
	asn    uint32
	cc     string
	org    string
}

// ASNDB maps addresses to ASN, country and organisation. Sources: a
// tab-separated table (range_start range_end as_number country description,
// as published by iptoasn.com), MaxMind DB files (.mmdb, as GeoLite2, DB-IP
// Lite and IPinfo Lite) installed by the operator, and the DB-IP Lite
// databases built into the program (or a newer download of them). The
// operator's .mmdb files win over the table for what they hold; the DB-IP
// Lite databases answer only what nothing else does.
type ASNDB struct {
	mu      sync.RWMutex
	v4, v6  []asRange
	tsvFile string
	cty, as *geo.Reader
	ctyFile string
	asFile  string
	// fallback: DB-IP Lite, built in or downloaded
	fcty, fas         *geo.Reader
	fctyFile, fasFile string
}

// GeoSource describes one loaded database.
type GeoSource struct {
	Kind     string    `json:"kind"`     // "table", "country", "asn" or "both"
	File     string    `json:"file"`     // file name in the data directory, or "built-in"
	Type     string    `json:"type"`     // database type from the file
	Vendor   string    `json:"vendor"`   // dbip, maxmind, ipinfo, iptoasn or ""
	Built    time.Time `json:"built"`    // build date of an .mmdb
	Entries  int       `json:"entries"`  // ranges in a table
	Fallback bool      `json:"fallback"` // used only where the others have no answer
}

// Vendor guesses who published a database from its type name.
func Vendor(typ string) string {
	t := strings.ToLower(typ)
	switch {
	case strings.Contains(t, "dbip") || strings.Contains(t, "db-ip"):
		return "dbip"
	case strings.Contains(t, "geolite") || strings.Contains(t, "geoip2"):
		return "maxmind"
	case strings.Contains(t, "ipinfo"):
		return "ipinfo"
	}
	return ""
}

// SetMMDB installs an .mmdb reader as the country or ASN database, or both.
func (db *ASNDB) SetMMDB(r *geo.Reader, file string) {
	db.mu.Lock()
	defer db.mu.Unlock()
	k := r.Kind()
	if k == "asn" || k == "both" {
		db.as, db.asFile = r, file
	}
	if k == "country" || k == "both" {
		db.cty, db.ctyFile = r, file
	}
}

// SetFallback installs the DB-IP Lite country and ASN databases; nil keeps
// the one in place.
func (db *ASNDB) SetFallback(cty, as *geo.Reader, ctyFile, asFile string) {
	db.mu.Lock()
	defer db.mu.Unlock()
	if cty != nil {
		db.fcty, db.fctyFile = cty, ctyFile
	}
	if as != nil {
		db.fas, db.fasFile = as, asFile
	}
}

// Fallback returns the DB-IP Lite databases in use.
func (db *ASNDB) Fallback() (cty, as *geo.Reader) {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return db.fcty, db.fas
}

// Sources lists the loaded databases.
func (db *ASNDB) Sources() []GeoSource {
	db.mu.RLock()
	defer db.mu.RUnlock()
	var out []GeoSource
	if n := len(db.v4) + len(db.v6); n > 0 {
		out = append(out, GeoSource{Kind: "table", File: db.tsvFile, Type: "IP to ASN table", Vendor: "iptoasn", Entries: n})
	}
	src := func(kind string, r *geo.Reader, file string, fb bool) GeoSource {
		v := Vendor(r.Type)
		if fb {
			v = "dbip"
		}
		return GeoSource{Kind: kind, File: file, Type: r.Type, Vendor: v, Built: r.Built, Fallback: fb}
	}
	if db.cty != nil && db.cty == db.as {
		out = append(out, src("both", db.cty, db.ctyFile, false))
	} else {
		if db.cty != nil {
			out = append(out, src("country", db.cty, db.ctyFile, false))
		}
		if db.as != nil {
			out = append(out, src("asn", db.as, db.asFile, false))
		}
	}
	if db.fcty != nil {
		out = append(out, src("country", db.fcty, db.fctyFile, true))
	}
	if db.fas != nil {
		out = append(out, src("asn", db.fas, db.fasFile, true))
	}
	return out
}

// Loaded reports whether any database is loaded.
func (db *ASNDB) Loaded() bool { return len(db.Sources()) > 0 }

func NewASNDB() *ASNDB { return &ASNDB{} }

func (db *ASNDB) Size() int {
	db.mu.RLock()
	defer db.mu.RUnlock()
	return len(db.v4) + len(db.v6)
}

// LoadTable parses a TSV table without installing it, for validation.
func LoadTable(r io.Reader) (*ASNDB, error) {
	t := NewASNDB()
	if err := t.Load(r); err != nil {
		return nil, err
	}
	if t.Size() == 0 {
		return nil, errors.New("no address ranges found; expected tab-separated lines: first address, last address, AS number, country, name")
	}
	return t, nil
}

// TakeTable installs the ranges of another ASNDB as this one's table.
func (db *ASNDB) TakeTable(o *ASNDB, file string) {
	o.mu.RLock()
	v4, v6 := o.v4, o.v6
	o.mu.RUnlock()
	db.mu.Lock()
	db.v4, db.v6, db.tsvFile = v4, v6, file
	db.mu.Unlock()
}

// LoadFile reads a .tsv or .tsv.gz file and replaces the table.
func (db *ASNDB) LoadFile(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	defer func() { db.mu.Lock(); db.tsvFile = filepath.Base(path); db.mu.Unlock() }()
	var r io.Reader = f
	if strings.HasSuffix(path, ".gz") {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		defer gz.Close()
		r = gz
	}
	return db.Load(r)
}

// Load reads TSV rows from r and replaces the table.
func (db *ASNDB) Load(r io.Reader) error {
	var v4, v6 []asRange
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	line := 0
	for sc.Scan() {
		line++
		f := strings.Split(sc.Text(), "\t")
		if len(f) < 5 {
			continue
		}
		lo, err1 := netip.ParseAddr(f[0])
		hi, err2 := netip.ParseAddr(f[1])
		asn, err3 := strconv.ParseUint(f[2], 10, 32)
		if err1 != nil || err2 != nil || err3 != nil || asn == 0 {
			continue
		}
		cc := f[3]
		if cc == "None" {
			cc = ""
		}
		e := asRange{lo.Unmap(), hi.Unmap(), uint32(asn), cc, f[4]}
		if e.lo.Is4() {
			v4 = append(v4, e)
		} else {
			v6 = append(v6, e)
		}
	}
	if err := sc.Err(); err != nil {
		if errors.Is(err, bufio.ErrTooLong) {
			return fmt.Errorf("line %d is longer than 1 MiB", line+1)
		}
		return err
	}
	byLo := func(s []asRange) { sort.Slice(s, func(i, j int) bool { return s[i].lo.Less(s[j].lo) }) }
	byLo(v4)
	byLo(v6)
	db.mu.Lock()
	db.v4, db.v6 = v4, v6
	db.mu.Unlock()
	return nil
}

// Lookup returns the ASN, country code and organisation for a.
func (db *ASNDB) Lookup(a netip.Addr) (asn uint32, cc, org string) {
	a = a.Unmap()
	db.mu.RLock()
	defer db.mu.RUnlock()
	t := db.v4
	if a.Is6() {
		t = db.v6
	}
	if i := sort.Search(len(t), func(i int) bool { return a.Less(t[i].lo) }) - 1; i >= 0 && !t[i].hi.Less(a) {
		asn, cc, org = t[i].asn, t[i].cc, t[i].org
	}
	if db.cty != nil {
		if in, ok := db.cty.Lookup(a); ok && in.Country != "" {
			cc = in.Country
		}
	}
	if db.as != nil {
		if in, ok := db.as.Lookup(a); ok && in.ASN != 0 {
			asn, org = in.ASN, in.Org
		}
	}
	if cc == "" && db.fcty != nil {
		if in, ok := db.fcty.Lookup(a); ok {
			cc = in.Country
		}
	}
	if asn == 0 && db.fas != nil {
		if in, ok := db.fas.Lookup(a); ok && in.ASN != 0 {
			asn, org = in.ASN, in.Org
		}
	}
	return asn, cc, org
}

// ---------------------------------------------------------------- geo files

// MMDBFiles are the operator's databases in the data directory, in loading
// order: a later file replaces what an earlier one holds.
var MMDBFiles = []string{"both.mmdb", "country.mmdb", "asn.mmdb"}

// LoadMMDBs (re)loads the operator's .mmdb files from dir; databases whose
// file is gone are dropped.
func (db *ASNDB) LoadMMDBs(dir string) []error {
	db.mu.Lock()
	db.cty, db.as, db.ctyFile, db.asFile = nil, nil, "", ""
	db.mu.Unlock()
	var errs []error
	for _, name := range MMDBFiles {
		p := filepath.Join(dir, name)
		if _, err := os.Stat(p); err != nil {
			continue
		}
		r, err := geo.Open(p)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p, err))
			continue
		}
		db.SetMMDB(r, name)
	}
	return errs
}

// DB-IP Lite files downloaded into the data directory.
const (
	DBIPCountryFile = "dbip-country.mmdb"
	DBIPASNFile     = "dbip-asn.mmdb"
)

// LoadDBIP installs the DB-IP Lite databases: a download in dir when it is
// newer than the built-in one, else the built-in one.
func (db *ASNDB) LoadDBIP(dir string) error {
	bc, ba, err := geo.Builtin()
	if err != nil {
		return fmt.Errorf("built-in country and ASN data: %w", err)
	}
	pick := func(b *geo.Reader, name string) (*geo.Reader, string) {
		if dir != "" {
			if r, err := geo.Open(filepath.Join(dir, name)); err == nil && r.Built.After(b.Built) {
				return r, name
			}
		}
		return b, "built-in"
	}
	c, cf := pick(bc, DBIPCountryFile)
	a, af := pick(ba, DBIPASNFile)
	db.SetFallback(c, a, cf, af)
	return nil
}

// TableFile is the file the table was loaded from.
func (db *ASNDB) TableFile() string {
	db.mu.RLock()
	defer db.mu.RUnlock()
	if len(db.v4)+len(db.v6) == 0 {
		return ""
	}
	return filepath.Base(db.tsvFile)
}

// parseSpeed reads an interface speed in bits per second: a plain number,
// or one with a decimal K, M, G or T after it (speed=10G). Zero is
// refused: it is no speed at all.
func parseSpeed(v string) (uint64, error) {
	mul := uint64(1)
	if n := len(v); n > 0 {
		switch v[n-1] {
		case 'k', 'K':
			mul = 1e3
		case 'm', 'M':
			mul = 1e6
		case 'g', 'G':
			mul = 1e9
		case 't', 'T':
			mul = 1e12
		}
		if mul > 1 {
			v = v[:n-1]
		}
	}
	n, err := strconv.ParseUint(v, 10, 64)
	if err != nil || n == 0 || n > math.MaxUint64/mul {
		return 0, errors.New("bad speed")
	}
	return n * mul, nil
}

// ParseWatchLine reads one "watch" line, without the keyword, against the
// product lines the inventory holds now, and applies nothing: it is how a
// limit is tried before it is written down.
func (inv *Inventory) ParseWatchLine(fields string) (Watch, error) {
	w, err := parseWatch(strings.Fields(fields))
	if err != nil {
		return w, err
	}
	if p, ok := inv.Product(w.Target); ok {
		w.Product, w.Addrs = p.Name, p.VIPs
	} else {
		a, err := netip.ParseAddr(w.Target)
		if err != nil {
			return w, fmt.Errorf("%s is neither a product line nor an address", w.Target)
		}
		w.Addrs = []netip.Addr{a.Unmap()}
	}
	if len(w.Addrs) > WatchMaxAddrs {
		return w, fmt.Errorf("%s has more than %d addresses", w.Target, WatchMaxAddrs)
	}
	return w, nil
}

// FormatRate writes bits per second the way a watch line does: 20M, 1.5G.
func FormatRate(v float64) string {
	switch {
	case v >= 1e9:
		return fmt.Sprintf("%gG", math.Round(v/1e7)/100)
	case v >= 1e6:
		return fmt.Sprintf("%gM", math.Round(v/1e4)/100)
	case v >= 1e3:
		return fmt.Sprintf("%gk", math.Round(v/10)/100)
	}
	return fmt.Sprintf("%g", math.Round(v))
}

// Line writes the watch as it is written in the inventory.
func (w Watch) Line() string {
	s := "watch " + w.Target
	if w.Dir != "" && w.Dir != "total" {
		s += " dir=" + w.Dir
	}
	if w.Max > 0 {
		s += " max=" + FormatRate(w.Max)
	}
	if w.Min > 0 {
		s += " min=" + FormatRate(w.Min)
	}
	if w.Surge > 0 {
		s += fmt.Sprintf(" surge=%g%%", math.Round(w.Surge*1000)/10)
	}
	if w.Drop > 0 {
		s += fmt.Sprintf(" drop=%g%%", math.Round(w.Drop*1000)/10)
	}
	if w.For != 0 && w.For != 10*time.Minute {
		s += fmt.Sprintf(" for=%dm", int(w.For/time.Minute))
	}
	return s
}
