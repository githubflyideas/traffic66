package enrich

import (
	"net/netip"
	"strings"
	"testing"
	"time"
)

// A watch line names a product (before or after its own line) or one
// address, and the limits it keeps.
func TestWatchLines(t *testing.T) {
	inv := NewInventory()
	text := "watch Mail Service min=5M drop=60% for=15m\n" + // written before its product
		"product Mail Service vip=203.0.113.20,203.0.113.21\n" +
		"watch 203.0.113.30 dir=in max=2G surge=150%\n" +
		"watch 203.0.113.30 dir=out max=800k\n"
	if err := inv.Parse(text); err != nil {
		t.Fatal(err)
	}
	ws := inv.Watches()
	if len(ws) != 3 {
		t.Fatalf("watches = %+v", ws)
	}
	m := ws[0]
	if m.Product != "Mail Service" || len(m.Addrs) != 2 || m.Min != 5e6 || m.Drop != 0.6 || m.For != 15*time.Minute || m.Dir != "total" {
		t.Errorf("product watch = %+v", m)
	}
	a := ws[1]
	if a.Product != "" || len(a.Addrs) != 1 || a.Addrs[0] != netip.MustParseAddr("203.0.113.30") || a.Dir != "in" || a.Max != 2e9 || a.Surge != 1.5 || a.For != 10*time.Minute {
		t.Errorf("address watch = %+v", a)
	}
	if ws[2].Max != 800e3 || ws[2].Dir != "out" {
		t.Errorf("out watch = %+v", ws[2])
	}
}

// What is wrong with a line is said with its number, and nothing is
// applied.
func TestWatchLineErrors(t *testing.T) {
	for text, want := range map[string]string{
		"watch\n":                                              "product name or an address",
		"watch 203.0.113.9\n":                                  "at least one of",
		"watch Nobody max=1M\n":                                "neither a product line nor an address",
		"watch 203.0.113.9 max=lots\n":                         "bad rate",
		"watch 203.0.113.9 max=-5M\n":                          "bad rate",
		"watch 203.0.113.9 min=10M max=5M\n":                   "min is not below max",
		"watch 203.0.113.9 drop=100%\n":                        "below 100%",
		"watch 203.0.113.9 surge=0%\n":                         "bad percentage",
		"watch 203.0.113.9 max=1M for=2m\n":                    "5 to 60",
		"watch 203.0.113.9 max=1M dir=up\n":                    "dir is in, out or total",
		"watch 203.0.113.9 max=1M max=2M\n":                    "written twice",
		"watch 203.0.113.9 max=1M colour=red\n":                "unknown field",
		"watch 203.0.113.9 max=1M\nwatch 203.0.113.9 min=1M\n": "already watched on line 2",
	} {
		inv := NewInventory()
		err := inv.Parse("host 10.0.0.5 Keep\n" + text)
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want it to contain %q", text, err, want)
		}
		if len(inv.Watches()) != 0 {
			t.Errorf("%q: a refused inventory was applied", text)
		}
	}
	// the same address can be watched once in each direction
	inv := NewInventory()
	if err := inv.Parse("watch 203.0.113.9 max=1M\nwatch 203.0.113.9 dir=in max=1M\n"); err != nil {
		t.Error(err)
	}
}
