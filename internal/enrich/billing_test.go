package enrich

import (
	"strings"
	"testing"
)

// Pricing stands on the inventory line: a product line or a pool
// carries its billing fields, a currency line says how amounts are
// written, and a line with no billing fields prices nothing.
func TestBillingLines(t *testing.T) {
	inv := NewInventory()
	text := "currency $ 2\n" +
		"product Public web vip=203.0.113.5 billing=95 commit=300Mbps price=3000/Mbps\n" +
		"product Server zone vip=10.20.0.8,10.20.0.15 billing=volume included=1TB tiers=10TB:10,*:6 dir=out\n" +
		"product Quiet vip=10.20.0.53\n" +
		"pool All services members=Public_web,Server_zone,203.0.113.99 billing=95 commit=500Mbps price=2500/Mbps\n"
	if err := inv.Parse(text); err != nil {
		t.Fatal(err)
	}
	if cur := inv.Currency(); cur.Symbol != "$" || cur.Decimals != 2 {
		t.Errorf("currency = %+v", cur)
	}
	p, _ := inv.Product("Public web")
	if p.Billing == nil || p.Billing.Method != "95" || p.Billing.Dir != "max" || p.Billing.Commit != 300e6 {
		t.Errorf("public web billing = %+v", p.Billing)
	}
	p, _ = inv.Product("Quiet")
	if p.Billing != nil {
		t.Errorf("quiet billing = %+v, want nil", p.Billing)
	}
	pool, ok := inv.Pool("All services")
	if !ok || len(pool.Members) != 2 || len(pool.Addrs) != 4 {
		t.Fatalf("pool = %+v, %v", pool, ok)
	}
	if got, ok := inv.PoolOfProduct("Server zone"); !ok || got.Name != "All services" {
		t.Errorf("PoolOfProduct = %v, %v", got.Name, ok)
	}
	objs := inv.BillingObjects()
	if len(objs) != 3 || len(objs["pool:All services"]) != 4 {
		t.Errorf("billing objects = %v", objs)
	}
	// fields may stand in any order, vip= among them
	if err := inv.Parse("product Shop billing=volume price=10/GB vip=203.0.113.10\n"); err != nil {
		t.Errorf("fields out of order: %v", err)
	}
	if cur := inv.Currency(); cur.Symbol != "¥" || cur.Decimals != 0 {
		t.Errorf("default currency = %+v", cur)
	}
}

func TestBillingLineRefusals(t *testing.T) {
	for name, text := range map[string]string{
		"unknown field":     "product A vip=203.0.113.10 bill=95\n",
		"field twice":       "product A vip=203.0.113.10 dir=in dir=out billing=volume price=1/GB\n",
		"pool no billing":   "product A vip=203.0.113.10\npool P members=A\n",
		"pool twice":        "product A vip=203.0.113.10\npool P members=A billing=volume price=1/GB\npool P members=A billing=volume price=1/GB\n",
		"product two pools": "product A vip=203.0.113.10\npool P members=A billing=volume price=1/GB\npool Q members=A billing=volume price=1/GB\n",
		"pool unknown":      "pool P members=Nope billing=volume price=1/GB\n",
		"pool same name":    "product A vip=203.0.113.10\npool A members=A billing=volume price=1/GB\n",
		"currency twice":    "currency ¥\ncurrency $\n",
		"currency bad dec":  "currency $ 9\n",
		"bad price unit":    "product A vip=203.0.113.10 billing=95 price=10/GB\n",
	} {
		inv := NewInventory()
		err := inv.Parse(text)
		if err == nil {
			t.Errorf("%s: parsed without an error", name)
		} else if !strings.Contains(err.Error(), "line ") {
			t.Errorf("%s: error %q does not name the line", name, err)
		}
	}
}
