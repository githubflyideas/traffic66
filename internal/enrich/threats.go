package enrich

import (
	"bufio"
	"io"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Threats holds named lists of addresses, networks and autonomous systems,
// all brought by the operator, and a list of trusted addresses that no list
// matches. A list may carry an expiry: once it has passed, the list stays
// loaded (and shown) but matches nothing.
type Threats struct {
	mu      sync.RWMutex
	exact   map[netip.Addr]string
	nets    []Network
	asns    map[uint32]string
	lists   map[string]int
	expires map[string]time.Time
	asnOf   func(netip.Addr) uint32
	trust   *addrSet
	now     func() time.Time
}

func NewThreats() *Threats {
	return &Threats{exact: map[netip.Addr]string{}, asns: map[uint32]string{}, lists: map[string]int{},
		expires: map[string]time.Time{}, trust: &addrSet{exact: map[netip.Addr]bool{}}, now: time.Now}
}

// SetASN gives the lists' "AS12345" entries a way to find an address's
// autonomous system.
func (t *Threats) SetASN(db *ASNDB) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if db == nil {
		t.asnOf = nil
		return
	}
	t.asnOf = func(a netip.Addr) uint32 { n, _, _ := db.Lookup(a); return n }
}

// Entries is what one list holds, as read by ParseList.
type Entries struct {
	Exact []netip.Addr
	Nets  []netip.Prefix
	ASNs  []uint32
	// Skipped counts the entries left out because they are in private or
	// reserved space (see ParseList).
	Skipped int
}

// Len is the number of entries.
func (e Entries) Len() int { return len(e.Exact) + len(e.Nets) + len(e.ASNs) }

var asEntry = regexp.MustCompile(`^(?i:AS)([0-9]{1,10})$`)

// ParseList reads a list in any of the shapes they come in: one address,
// network or "AS12345" per line; '#' comments anywhere and ';' comments at
// the start of a line or after a blank (as in "192.0.2.0/24 ; SBL1"); and
// CSV or tab-separated exports, of which the first field that is an
// address, a network or an AS number is taken, so a header line and the
// other columns are passed over. Two more shapes the public lists use:
// a range written as its first and last address (DShield's block list),
// which is turned into the networks that cover exactly that range rather
// than read as its first address alone; and JSON lines with an "asn"
// number (Spamhaus ASN-DROP), whose numbers were otherwise not read at all.
//
// Entries in private, loopback, link-local, multicast or reserved space
// are left out and counted in Skipped: some lists (FireHOL level 1) carry
// them as bogons, and loaded as threats they would mark every host of the
// operator's own network.
func ParseList(r io.Reader) (Entries, error) {
	var e Entries
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := sc.Text()
		if m := jsonASN.FindStringSubmatch(line); m != nil {
			if n, err := strconv.ParseUint(m[1], 10, 32); err == nil && n != 0 {
				e.ASNs = append(e.ASNs, uint32(n))
			}
			continue
		}
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		if i := semicolonComment(line); i >= 0 {
			line = line[:i]
		}
		fs := strings.FieldsFunc(line, func(c rune) bool {
			return c == ',' || c == ';' || c == ' ' || c == '\t' || c == '"' || c == '\''
		})
		for i, f := range fs {
			if p, err := netip.ParsePrefix(f); err == nil {
				e.addNet(p.Masked())
				break
			}
			if a, err := netip.ParseAddr(f); err == nil {
				a = a.Unmap()
				// a range: the next field is a later address of the same family
				if i+1 < len(fs) {
					if b, err := netip.ParseAddr(fs[i+1]); err == nil {
						if b = b.Unmap(); b.Is4() == a.Is4() && a.Less(b) {
							for _, p := range rangePrefixes(a, b) {
								e.addNet(p)
							}
							break
						}
					}
				}
				e.addNet(netip.PrefixFrom(a, a.BitLen()))
				break
			}
			if m := asEntry.FindStringSubmatch(f); m != nil {
				if n, err := strconv.ParseUint(m[1], 10, 32); err == nil && n != 0 {
					e.ASNs = append(e.ASNs, uint32(n))
					break
				}
			}
		}
	}
	if err := sc.Err(); err != nil {
		return Entries{}, err
	}
	return e, nil
}

var jsonASN = regexp.MustCompile(`"asn"\s*:\s*"?(?i:AS)?([0-9]{1,10})`)

// reservedNets are never threats: they are the operator's own or no one's.
var reservedNets = append(mustPrefixes("0.0.0.0/8", "224.0.0.0/4", "240.0.0.0/4", "::/128", "ff00::/8"), specialNets...)

// addNet adds one network (an address is a network of one), unless it
// touches reserved space.
func (e *Entries) addNet(p netip.Prefix) {
	for _, r := range reservedNets {
		if p.Overlaps(r) {
			e.Skipped++
			return
		}
	}
	if p.IsSingleIP() {
		e.Exact = append(e.Exact, p.Addr())
	} else {
		e.Nets = append(e.Nets, p)
	}
}

// rangePrefixes is the smallest set of networks that covers exactly the
// addresses from a to b.
func rangePrefixes(a, b netip.Addr) []netip.Prefix {
	var out []netip.Prefix
	bits := a.BitLen()
	for {
		// the largest network that starts at a and ends at or before b
		n := bits
		for n > 0 {
			p := netip.PrefixFrom(a, n-1)
			if p.Masked().Addr() != a || b.Less(lastAddr(p.Masked())) {
				break
			}
			n--
		}
		p := netip.PrefixFrom(a, n)
		out = append(out, p)
		last := lastAddr(p)
		if !last.Less(b) || len(out) > 256 {
			return out
		}
		a = last.Next()
	}
}

// lastAddr is the last address of a network.
func lastAddr(p netip.Prefix) netip.Addr {
	b := p.Addr().AsSlice()
	for i := range b {
		keep := p.Bits() - i*8
		switch {
		case keep >= 8:
		case keep <= 0:
			b[i] = 0xff
		default:
			b[i] |= byte(0xff >> keep)
		}
	}
	a, _ := netip.AddrFromSlice(b)
	return a
}

// semicolonComment is where a ';' comment starts: at the beginning of the
// line or after a blank. A ';' between values is a CSV separator.
func semicolonComment(line string) int {
	for i := 0; i < len(line); i++ {
		if line[i] == ';' && (strings.TrimSpace(line[:i]) == "" || line[i-1] == ' ' || line[i-1] == '\t') {
			return i
		}
	}
	return -1
}

// Add loads (or replaces) one list and returns how many entries it holds.
func (t *Threats) Add(name string, r io.Reader) (int, error) {
	e, err := ParseList(r)
	if err != nil {
		return 0, err
	}
	t.Set(name, e)
	return e.Len(), nil
}

// Set loads (or replaces) one list from entries already read.
func (t *Threats) Set(name string, e Entries) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.drop(name)
	for _, a := range e.Exact {
		t.exact[a] = name
	}
	for _, p := range e.Nets {
		t.nets = append(t.nets, Network{Prefix: p, Name: name})
	}
	for _, n := range e.ASNs {
		t.asns[n] = name
	}
	t.lists[name] = e.Len()
}

// SetExpiry makes a list stop matching after at; the zero time keeps it
// in use for good.
func (t *Threats) SetExpiry(name string, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if at.IsZero() {
		delete(t.expires, name)
	} else {
		t.expires[name] = at
	}
}

// Expired tells whether a list's expiry has passed.
func (t *Threats) Expired(name string) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.expired(name)
}

func (t *Threats) expired(name string) bool {
	at, ok := t.expires[name]
	return ok && !t.now().Before(at)
}

// Match names the list an address is on, or "" when it is on none, is
// trusted, or is only on lists that have expired.
func (t *Threats) Match(a netip.Addr) string {
	a = a.Unmap()
	t.mu.RLock()
	defer t.mu.RUnlock()
	if len(t.lists) == 0 || t.trust.has(a) {
		return ""
	}
	if n, ok := t.exact[a]; ok && !t.expired(n) {
		return n
	}
	for _, x := range t.nets {
		if x.Prefix.Contains(a) && !t.expired(x.Name) {
			return x.Name
		}
	}
	if len(t.asns) > 0 && t.asnOf != nil {
		if n, ok := t.asns[t.asnOf(a)]; ok && !t.expired(n) {
			return n
		}
	}
	return ""
}

// Remove drops one list.
func (t *Threats) Remove(name string) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.drop(name)
	delete(t.lists, name)
	delete(t.expires, name)
}

func (t *Threats) drop(name string) {
	for a, n := range t.exact {
		if n == name {
			delete(t.exact, a)
		}
	}
	keep := t.nets[:0]
	for _, x := range t.nets {
		if x.Name != name {
			keep = append(keep, x)
		}
	}
	t.nets = keep
	for a, n := range t.asns {
		if n == name {
			delete(t.asns, a)
		}
	}
}

// Lists is each list's name and number of entries.
func (t *Threats) Lists() map[string]int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	out := map[string]int{}
	for k, v := range t.lists {
		out[k] = v
	}
	return out
}

// SetTrusted replaces the trusted addresses: those no list matches, such as
// the organisation's own resolvers or a scanner it runs on purpose.
// "AS12345" entries are not taken here.
func (t *Threats) SetTrusted(e Entries) {
	s := &addrSet{exact: map[netip.Addr]bool{}}
	for _, a := range e.Exact {
		s.exact[a] = true
	}
	s.nets = append(s.nets, e.Nets...)
	t.mu.Lock()
	t.trust = s
	t.mu.Unlock()
}

// Trusted tells whether an address is trusted.
func (t *Threats) Trusted(a netip.Addr) bool {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.trust.has(a.Unmap())
}

// TrustedLen is the number of trusted entries.
func (t *Threats) TrustedLen() int {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return len(t.trust.exact) + len(t.trust.nets)
}

type addrSet struct {
	exact map[netip.Addr]bool
	nets  []netip.Prefix
}

func (s *addrSet) has(a netip.Addr) bool {
	if s.exact[a] {
		return true
	}
	for _, p := range s.nets {
		if p.Contains(a) {
			return true
		}
	}
	return false
}
