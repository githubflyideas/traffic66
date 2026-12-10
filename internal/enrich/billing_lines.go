package enrich

import (
	"fmt"
	"net/netip"
	"strconv"
	"strings"

	"github.com/githubflyideas/traffic66/internal/billprice"
)

// billingLines is the priced part of the inventory while it is read:
// product lines with their billing fields, pools, and the currency.
type billingLines struct {
	prods        []Product
	pools        []Pool
	prodVIP      map[netip.Addr]string
	currency     Currency
	currencySeen bool
}

func (b *billingLines) productLine(f []string, n int) error {
	// product <name> vip=<addr>[,<addr>...] [billing=...]: the
	// name is every word before the first key=value field, so a
	// name with spaces is written as it is read; the fields
	// after it may stand in any order.
	name, fields, err := splitFields(f[1:])
	if err != nil {
		return fmt.Errorf("line %d: %s", n+1, err.Error())
	}
	if name == "" || fields["vip"] == "" {
		return fmt.Errorf("line %d: %s", n+1, "product needs a name and vip=<addr>[,<addr>...]")
	}
	for _, p := range b.prods {
		if p.Name == name {
			return fmt.Errorf("line %d: %s", n+1, "product "+name+" is written twice")
		}
	}
	billing, err := billprice.Parse(fields)
	if err != nil {
		return fmt.Errorf("line %d: %s", n+1, err.Error())
	}
	var vips []netip.Addr
	for _, vs := range strings.Split(fields["vip"], ",") {
		a, err := netip.ParseAddr(strings.TrimSpace(vs))
		if err != nil {
			return fmt.Errorf("line %d: %s", n+1, "bad VIP address "+vs)
		}
		a = a.Unmap()
		if other, dup := b.prodVIP[a]; dup {
			if other == name {
				return fmt.Errorf("line %d: %s", n+1, "VIP "+a.String()+" is listed twice in product "+name)
			}
			return fmt.Errorf("line %d: %s", n+1, "VIP "+a.String()+" already belongs to product "+other)
		}
		b.prodVIP[a] = name
		vips = append(vips, a)
	}
	if len(vips) == 0 {
		return fmt.Errorf("line %d: %s", n+1, "product "+name+" lists no VIP")
	}
	b.prods = append(b.prods, Product{Name: name, VIPs: vips, Billing: billing})
	return nil
}

func (b *billingLines) poolLine(f []string, n int) error {
	// pool <name> members=<product or address>[,...] billing=...:
	// several product lines and single addresses billed as one.
	// A member product's name writes a space as "_".
	name, fields, err := splitFields(f[1:])
	if err != nil {
		return fmt.Errorf("line %d: %s", n+1, err.Error())
	}
	if name == "" || fields["members"] == "" {
		return fmt.Errorf("line %d: %s", n+1, "pool needs a name and members=<product or address>[,...]")
	}
	for _, p := range b.pools {
		if p.Name == name {
			return fmt.Errorf("line %d: %s", n+1, "pool "+name+" is written twice")
		}
	}
	billing, err := billprice.Parse(fields)
	if err != nil {
		return fmt.Errorf("line %d: %s", n+1, err.Error())
	}
	if billing == nil {
		return fmt.Errorf("line %d: %s", n+1, "pool "+name+" needs its billing: write billing=95 commit=... price=... or billing=volume included=... price=...")
	}
	b.pools = append(b.pools, Pool{Name: name, Billing: billing, line: n + 1,
		Members: strings.Split(fields["members"], ",")})
	return nil
}

func (b *billingLines) currencyLine(f []string, n int) error {
	// currency <symbol> [decimals]: how amounts are written.
	if b.currencySeen {
		return fmt.Errorf("line %d: %s", n+1, "currency is written twice")
	}
	if len(f) < 2 || len(f) > 3 {
		return fmt.Errorf("line %d: %s", n+1, "currency needs a symbol and optionally its decimal places, like: currency ¥ or currency $ 2")
	}
	b.currencySeen = true
	b.currency = Currency{Symbol: f[1], Decimals: defaultDecimals(f[1])}
	if len(f) == 3 {
		d, err := strconv.Atoi(f[2])
		if err != nil || d < 0 || d > 4 {
			return fmt.Errorf("line %d: %s", n+1, "currency decimal places are 0 to 4: "+f[2])
		}
		b.currency.Decimals = d
	}
	return nil
}

func (b *billingLines) resolvePools() error {
	// b.pools are resolved once every product line is read, so the
	// order of the lines does not matter. A product stands in at
	// most one pool: two b.pools over one line would bill it twice.
	poolOf := map[string]string{}
	for i := range b.pools {
		pl := &b.pools[i]
		for _, p := range b.prods {
			if p.Name == pl.Name {
				return fmt.Errorf("line %d: pool %s has the name of a product line", pl.line, pl.Name)
			}
		}
		seen := map[netip.Addr]bool{}
		var members []string
		for _, m := range pl.Members {
			m = strings.TrimSpace(m)
			if a, err := netip.ParseAddr(m); err == nil {
				a = a.Unmap()
				if seen[a] {
					return fmt.Errorf("line %d: %s is listed twice in pool %s", pl.line, a, pl.Name)
				}
				seen[a] = true
				pl.Addrs = append(pl.Addrs, a)
				continue
			}
			name := attr(m)
			prod, ok := findProduct(b.prods, name)
			if !ok {
				return fmt.Errorf("line %d: pool %s member %s is neither a product line nor an address", pl.line, pl.Name, m)
			}
			if other, dup := poolOf[name]; dup {
				return fmt.Errorf("line %d: product %s already stands in pool %s", pl.line, name, other)
			}
			poolOf[name] = pl.Name
			members = append(members, name)
			for _, a := range prod.VIPs {
				if seen[a] {
					return fmt.Errorf("line %d: %s of product %s is listed twice in pool %s", pl.line, a, name, pl.Name)
				}
				seen[a] = true
				pl.Addrs = append(pl.Addrs, a)
			}
		}
		pl.Members = members
		if len(pl.Addrs) == 0 {
			return fmt.Errorf("line %d: pool %s lists no member", pl.line, pl.Name)
		}
		if len(pl.Addrs) > WatchMaxAddrs {
			return fmt.Errorf("line %d: pool %s has more than %d addresses", pl.line, pl.Name, WatchMaxAddrs)
		}
	}
	return nil
}
