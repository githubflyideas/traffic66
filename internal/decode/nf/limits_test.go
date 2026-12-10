package nf

import (
	"errors"
	"net/netip"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
)

// dataOnly is an IPFIX message with a data set whose template was never sent.
func dataOnly() []byte {
	m := encode.NewIPFIX()
	m.AddData(ipfixData.ID, []encode.Values{ipfixRec(1000)})
	return m.IPFIX(uint32(base.Unix()), 0, 1)
}

// withData is an IPFIX message with a template and a record under it.
func withData() []byte {
	m := encode.NewIPFIX()
	m.AddTemplate(ipfixData)
	m.AddData(ipfixData.ID, []encode.Values{ipfixRec(1000)})
	return m.IPFIX(uint32(base.Unix()), 0, 1)
}

// When the table is full, a session that has delivered nothing makes room
// for a new exporter; sessions that deliver records are kept, and then a
// new exporter is refused. Records only waiting for a sampling rate do not
// make a session one that delivers.
func TestFullTableGivesUpSessionsThatDeliverNothing(t *testing.T) {
	d := NewDecoder()
	d.MaxSessions = 2
	a := func(i int) netip.Addr { return netip.AddrFrom4([4]byte{192, 0, 2, byte(i)}) }
	for i := 1; i <= 3; i++ {
		if _, err := d.Decode(dataOnly(), a(i), base); err != nil {
			t.Fatalf("exporter %d: %v", i, err)
		}
	}
	if d.Evicted != 1 || session1(d, a(1), 1) != nil || session1(d, a(3), 1) == nil {
		t.Fatalf("evicted %d; the oldest fresh session should have made room", d.Evicted)
	}
	for i := 4; i <= 5; i++ {
		d.Unsampled[a(i)] = true // its records are passed on at once
		if _, err := d.Decode(withData(), a(i), base); err != nil {
			t.Fatalf("delivering exporter %d: %v", i, err)
		}
	}
	d.Decode(withData(), a(4), base) // marks 4 busy
	d.Decode(withData(), a(5), base)
	if _, err := d.Decode(dataOnly(), a(6), base); !errors.Is(err, ErrTooManyExporters) {
		t.Fatalf("a full table of delivering exporters took a new one: %v", err)
	}
	// records that only wait for a rate do not protect a session
	d2 := NewDecoder()
	d2.MaxSessions = 1
	d2.Decode(withData(), a(7), base)
	d2.Decode(withData(), a(7), base)
	if _, err := d2.Decode(dataOnly(), a(8), base); err != nil || d2.pendingTotal != 0 {
		t.Fatalf("a session holding only waiting records kept a new exporter out: %v (pending %d)", err, d2.pendingTotal)
	}
	// a delivering exporter silent for longer than emptyIdle gives way
	later := base.Add(emptyIdle + time.Minute)
	if _, err := d.Decode(dataOnly(), a(6), later); err != nil {
		t.Fatalf("after %v of silence: %v", emptyIdle, err)
	}
}

func TestSessionCapAndExpiry(t *testing.T) {
	d := NewDecoder()
	d.MaxSessions = 2
	for i := 0; i < 2; i++ {
		a := netip.AddrFrom4([4]byte{192, 0, 2, byte(i + 1)})
		if _, err := d.Decode(dataOnly(), a, base); err != nil {
			t.Fatalf("exporter %d: %v", i, err)
		}
	}
	// held sets expire even when nothing waits for a sampling rate
	d.Flush(base.Add(d.HoldFor + time.Second))
	var dropped uint64
	for _, s := range d.Stats() {
		dropped += s.DroppedSets
	}
	if dropped != 2 {
		t.Fatalf("dropped held sets %d, want 2", dropped)
	}
	// silent exporters are forgotten after a day, making room for new ones
	d.Flush(base.Add(sessionIdle + time.Hour))
	if n := len(d.Stats()); n != 0 {
		t.Fatalf("%d sessions left after a day of silence", n)
	}
	if _, err := d.Decode(dataOnly(), netip.MustParseAddr("192.0.2.9"), base.Add(sessionIdle+time.Hour)); err != nil {
		t.Fatal(err)
	}
}
