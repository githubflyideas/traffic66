package enrich

import (
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestSetIface(t *testing.T) {
	inv := NewInventory()
	if err := inv.Save("# names\niface 10.0.0.1 3 ISP uplink speed=1000000000 default\ndevice 10.0.0.1 Core\n"); err != nil {
		t.Fatal(err)
	}
	a := netip.MustParseAddr("10.0.0.1")
	// name and tag a new interface and make it the default
	if err := inv.SetIface(a, 10, "Telecom 100G", "uplink", true); err != nil {
		t.Fatal(err)
	}
	if it := inv.Iface(a, 10); it.Name != "Telecom 100G" || it.Tag != "uplink" || !it.Default {
		t.Fatalf("iface 10 %+v", it)
	}
	if it := inv.Iface(a, 3); it.Default || it.Speed != 1000000000 || it.Name != "ISP uplink" {
		t.Fatalf("iface 3 %+v", it)
	}
	if inv.DefaultIface() != "10.0.0.1/10" {
		t.Fatalf("default %q", inv.DefaultIface())
	}
	// rename keeps the speed and the place of the line
	if err := inv.SetIface(a, 3, "ISP #2", "", false); err != nil {
		t.Fatal(err)
	}
	txt := inv.Text()
	if !strings.Contains(txt, "iface 10.0.0.1 3 ISP #2 speed=1000000000\n") || !strings.HasPrefix(txt, "# names\niface 10.0.0.1 3") {
		t.Fatalf("text %q", txt)
	}
	if it := inv.Iface(a, 3); it.Name != "ISP #2" {
		t.Fatalf("iface 3 %+v", it)
	}
}

// Where a device stands and which carrier an interface goes out to are
// written on their own lines, and editing one thing on a line keeps the
// rest of it.
func TestPlacesAndCircuits(t *testing.T) {
	inv := NewInventory()
	if err := inv.Save("device 10.0.0.1 Core sampling=1000\niface 10.0.0.1 3 Uplink speed=1000000000 tag=wan default\n"); err != nil {
		t.Fatal(err)
	}
	a := netip.MustParseAddr("10.0.0.1")
	if err := inv.SetDevice(a, "Core router", "Room 1", "A03"); err != nil {
		t.Fatal(err)
	}
	if p := inv.PlaceOf(a); p.Room != "Room 1" || p.Rack != "A03" || inv.Device(a) != "Core router" {
		t.Fatalf("place %+v name %q", p, inv.Device(a))
	}
	// sampling= from an older inventory: loaded, and dropped from the line
	// rather than read into the name
	if strings.Contains(inv.Device(a), "sampling") {
		t.Fatalf("name %q", inv.Device(a))
	}
	if err := inv.SetCircuit(a, 3, "Telecom uplink", "China Telecom", "SH-12345"); err != nil {
		t.Fatal(err)
	}
	it := inv.Iface(a, 3)
	if it.ISP != "China Telecom" || it.Circuit != "SH-12345" || it.Name != "Telecom uplink" {
		t.Fatalf("circuit %+v", it)
	}
	if it.Speed != 1000000000 || it.Tag != "wan" || !it.Default {
		t.Fatalf("the rest of the line was lost: %+v", it)
	}
	// renaming from the interface page keeps the carrier
	if err := inv.SetIface(a, 3, "WAN", "wan", true); err != nil {
		t.Fatal(err)
	}
	if it := inv.Iface(a, 3); it.ISP != "China Telecom" || it.Circuit != "SH-12345" {
		t.Fatalf("renaming dropped the carrier: %+v", it)
	}
	if c := inv.Circuits(); len(c) != 1 {
		t.Fatalf("circuits %v", c)
	}
	want := "device 10.0.0.1 Core router room=Room_1 rack=A03\n" +
		"iface 10.0.0.1 3 WAN speed=1000000000 tag=wan isp=China_Telecom circuit=SH-12345 default\n"
	if got := inv.Text(); got != want {
		t.Fatalf("text\n%s\nwant\n%s", got, want)
	}
}

// Interfaces named at the same time (two administrators, or one page
// saving several) all keep their names, and the file says what the
// running program uses. Each edit reads the text, changes its line and
// saves; two at once each started from the same text, and the second
// undid the first.
func TestConcurrentEditsAllKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "inventory.txt")
	inv, err := LoadInventory(path)
	if err != nil {
		t.Fatal(err)
	}
	sw := netip.MustParseAddr("10.0.0.9")
	const n = 40
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(2)
		go func() {
			defer wg.Done()
			if err := inv.SetIface(sw, uint32(i+1), fmt.Sprintf("port %d", i+1), "", false); err != nil {
				t.Error(err)
			}
		}()
		go func() {
			defer wg.Done()
			if err := inv.SetDevice(netip.AddrFrom4([4]byte{10, 0, 1, byte(i)}), fmt.Sprintf("switch %d", i), "", ""); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	for i := range n {
		if got := inv.Iface(sw, uint32(i+1)).Name; got != fmt.Sprintf("port %d", i+1) {
			t.Errorf("interface %d: %q", i+1, got)
		}
	}
	file, _ := os.ReadFile(path)
	if string(file) != inv.Text() {
		t.Errorf("the file differs from what is in use:\n%s\n---\n%s", file, inv.Text())
	}
	if lines := strings.Count(string(file), "\n"); lines != 2*n {
		t.Errorf("%d lines in the file, want %d", lines, 2*n)
	}
}
