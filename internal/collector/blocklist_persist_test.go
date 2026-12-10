package collector

import (
	"net/netip"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"
)

// What a blocked source has sent since it was blocked is exactly what
// somebody wants to see after a restart — a count that starts again from
// zero says the block is new, which it is not.
func TestDropCountsSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	b, err := NewBlocklist(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := netip.MustParseAddr("192.0.2.7")
	if err := b.Add(a, "test rig left running", time.Now()); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2600; i++ {
		b.Has(a)
	}
	if err := b.Flush(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, BlockFile))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "dropped=2600") {
		t.Errorf("the file does not carry the count:\n%s", raw)
	}

	again, err := NewBlocklist(dir)
	if err != nil {
		t.Fatal(err)
	}
	list := again.List()
	if len(list) != 1 {
		t.Fatalf("%d entries after reload, want 1", len(list))
	}
	if list[0].Dropped != 2600 {
		t.Errorf("Dropped = %d after reload, want 2600", list[0].Dropped)
	}
	if list[0].Note != "test rig left running" {
		t.Errorf("note = %q, want it kept beside the count", list[0].Note)
	}
	// Flushing with nothing new must not rewrite the file.
	st, _ := os.Stat(filepath.Join(dir, BlockFile))
	if err := again.Flush(); err != nil {
		t.Fatal(err)
	}
	st2, _ := os.Stat(filepath.Join(dir, BlockFile))
	if !st.ModTime().Equal(st2.ModTime()) {
		t.Error("Flush rewrote the file although no datagram was dropped")
	}
}

// An address that can never be the source of a datagram is not worth a
// line in the file.
func TestBlocklistRejectsAddressesThatCannotSend(t *testing.T) {
	b, err := NewBlocklist(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"0.0.0.0", "::", "224.0.0.1", "ff02::1"} {
		if err := b.Add(netip.MustParseAddr(s), "", time.Now()); err == nil {
			t.Errorf("%s was accepted", s)
		}
	}
	if n := len(b.List()); n != 0 {
		t.Errorf("%d entries, want none", n)
	}
}

// Unblocks at the same moment: after a restart the list is the one that
// was in use. Written after the lock was let go, an older list could reach
// the disk after a newer one, and a restart then blocked a source again
// that had been unblocked, or let a blocked one through.
func TestConcurrentChangesSurviveARestart(t *testing.T) {
	for round := range 20 {
		dir := t.TempDir()
		b, err := NewBlocklist(dir)
		if err != nil {
			t.Fatal(err)
		}
		var addrs []netip.Addr
		for i := range 40 {
			a := netip.AddrFrom4([4]byte{192, 0, 2, byte(i + 1)})
			addrs = append(addrs, a)
			if err := b.Add(a, "", time.Now()); err != nil {
				t.Fatal(err)
			}
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i, a := range addrs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				var err error
				if i%2 == 0 {
					_, err = b.Remove(a)
				} else {
					err = b.Add(a, "still blocked", time.Now())
				}
				if err != nil {
					t.Error(err)
				}
			}()
		}
		close(start)
		wg.Wait()
		again, err := NewBlocklist(dir)
		if err != nil {
			t.Fatal(err)
		}
		list := func(l []Block) string {
			var s []string
			for _, e := range l {
				s = append(s, e.Address+" "+e.Note)
			}
			sort.Strings(s)
			return strings.Join(s, ", ")
		}
		if got, want := list(again.List()), list(b.List()); got != want || len(b.List()) != 20 {
			t.Fatalf("round %d, after a restart: %s\nin use: %s", round, got, want)
		}
	}
}
