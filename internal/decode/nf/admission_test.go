package nf

import (
	"net/netip"
	"runtime"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
)

func heapInUse() uint64 {
	runtime.GC()
	runtime.GC()
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.HeapAlloc
}

// floodSession sends, as one forged session, a template of
// maxTemplateFields fields and a data set for a template never sent.
func floodSession(d *Decoder, addr netip.Addr, dom uint32, fs []encode.Field) int {
	m := encode.NewIPFIX()
	m.AddTemplate(encode.Template{ID: 256, Fields: fs})
	p := m.IPFIX(uint32(base.Unix()), 0, dom)
	d.Decode(p, addr, base)
	m = encode.NewIPFIX()
	vals := make([]encode.Values, 120)
	for i := range vals {
		vals[i] = encode.Values{encode.U(1, 8)}
	}
	m.AddData(3000, vals)
	q := m.IPFIX(uint32(base.Unix()), 1, dom)
	d.Decode(q, addr, base)
	return len(p) + len(q)
}

// Datagrams from many forged addresses, each opening as many sessions as
// an address may, with the largest templates and held data a session may
// keep: what the decoder holds stays within its totals, and a real
// exporter that arrives afterwards is let in. On 2.25.0 the same flood
// filled all 10000 sessions, held 1.8 times the bytes sent and kept the
// real exporter out.
func TestForgedSourcesStayWithinTheTotals(t *testing.T) {
	d := NewDecoder()
	fs := make([]encode.Field, maxTemplateFields)
	for i := range fs {
		fs[i] = encode.Field{ID: ieOctetDelta, Len: 8}
	}
	h0 := heapInUse()
	wire := 0
	for a := 0; a < 48; a++ {
		addr := netip.AddrFrom4([4]byte{10, 9, 0, byte(a)})
		for dom := uint32(1); dom <= maxDomainsPerAddr; dom++ {
			wire += floodSession(d, addr, dom, fs)
		}
	}
	grown := int64(heapInUse()) - int64(h0)
	if d.templatesTotal > d.MaxTemplatesTotal || d.fieldsTotal > d.MaxFieldsTotal || d.heldBytesTotal > d.MaxHeldBytesTotal {
		t.Fatalf("totals over budget: %d templates, %d fields, %d held bytes", d.templatesTotal, d.fieldsTotal, d.heldBytesTotal)
	}
	if grown > 96<<20 {
		t.Errorf("the decoder holds %d MB after %d MB of forged datagrams", grown>>20, wire>>20)
	}
	t.Logf("%d MB sent, %d MB held, %d sessions, %d given up", wire>>20, grown>>20, len(d.sessions), d.Evicted)
	m := encode.NewIPFIX()
	m.AddTemplate(ipfixData)
	m.AddData(ipfixData.ID, []encode.Values{ipfixRec(1000)})
	real := netip.MustParseAddr("198.51.100.7")
	d.Unsampled[real] = true
	res, err := d.Decode(m.IPFIX(uint32(base.Unix()), 0, 1), real, base)
	if err != nil || len(res.Records) != 1 {
		t.Fatalf("a real exporter after the flood: %v, %d records", err, len(res.Records))
	}
	runtime.KeepAlive(d)
}

// Empty data sets cost their bookkeeping, so they are counted with it: on
// 2.25.0, data sets with no records held 6.8 times the bytes sent.
func TestEmptyHeldSetsAreCounted(t *testing.T) {
	d := NewDecoder()
	h0 := heapInUse()
	wire := 0
	for a := 0; a < 12; a++ {
		addr := netip.AddrFrom4([4]byte{10, 8, 0, byte(a)})
		for dom := uint32(1); dom <= maxDomainsPerAddr; dom++ {
			for k := 0; k < maxHeldSets; k++ {
				m := encode.NewIPFIX()
				m.AddData(uint16(3000+k), nil)
				p := m.IPFIX(uint32(base.Unix()), uint32(k), dom)
				wire += len(p)
				d.Decode(p, addr, base)
			}
		}
	}
	grown := int64(heapInUse()) - int64(h0)
	if d.heldBytesTotal > d.MaxHeldBytesTotal {
		t.Fatalf("held %d bytes, budget %d", d.heldBytesTotal, d.MaxHeldBytesTotal)
	}
	if grown > int64(d.MaxHeldBytesTotal)*3/2 {
		t.Errorf("%d MB held for %d MB of empty data sets", grown>>20, wire>>20)
	}
	runtime.KeepAlive(d)
}

// Everything a session was counted for is given back when it goes.
func TestTotalsReturnToZero(t *testing.T) {
	d := NewDecoder()
	for dom := uint32(1); dom <= 20; dom++ {
		m := encode.NewIPFIX()
		m.AddTemplate(tinyTemplate(400))
		m.AddTemplate(ipfixData)
		m.AddData(3000, []encode.Values{{encode.U(1, 8)}})
		m.AddData(ipfixData.ID, []encode.Values{ipfixRec(10)})
		d.Decode(m.IPFIX(uint32(base.Unix()), 0, dom), exp, base)
	}
	if d.templatesTotal != 40 || d.fieldsTotal == 0 || d.heldBytesTotal == 0 || d.pendingTotal == 0 {
		t.Fatalf("totals not counted: %d %d %d %d", d.templatesTotal, d.fieldsTotal, d.heldBytesTotal, d.pendingTotal)
	}
	d.Flush(base.Add(d.HoldFor + time.Second))
	d.Flush(base.Add(sessionIdle + time.Hour))
	if len(d.sessions) != 0 || d.templatesTotal != 0 || d.fieldsTotal != 0 || d.heldBytesTotal != 0 || d.pendingTotal != 0 || d.fresh.Len()+d.busy.Len() != 0 {
		t.Fatalf("left behind: %d sessions, %d templates, %d fields, %d held, %d pending, %d listed",
			len(d.sessions), d.templatesTotal, d.fieldsTotal, d.heldBytesTotal, d.pendingTotal, d.fresh.Len()+d.busy.Len())
	}
}

// The rate all of a session's sampler entries agree on is kept as they
// change, not found by walking them for every record.
func TestOnlyRateFollowsTheTables(t *testing.T) {
	s := newSession(key{})
	if s.onlyRate() != 0 {
		t.Fatal("rate without entries")
	}
	s.setRate(s.bySampler, 1, 100)
	s.setRate(s.byIf, 7, 100)
	if s.onlyRate() != 100 {
		t.Fatalf("one rate: %d", s.onlyRate())
	}
	s.setRate(s.bySampler, 2, 1000)
	if s.onlyRate() != 0 {
		t.Fatal("two rates gave one")
	}
	s.setRate(s.bySampler, 2, 100) // changed back
	if s.onlyRate() != 100 {
		t.Fatalf("after a change back: %d", s.onlyRate())
	}
	for i := uint32(10); i < 10+2*maxSamplingRefs; i++ {
		s.setRate(s.bySampler, i, 100)
	}
	if len(s.bySampler) != maxSamplingRefs || s.rateN[100] != maxSamplingRefs+1 {
		t.Fatalf("table %d, count %d", len(s.bySampler), s.rateN[100])
	}
}

// BenchmarkRecordWithFullSamplerTable decodes records that name no
// sampler from a session whose sampler table is full of one rate: the
// case that walked the whole table for every record (8.2 µs a record on
// 2.25.0 with 1024 entries, 0.3 µs now).
func BenchmarkRecordWithFullSamplerTable(b *testing.B) {
	d := NewDecoder()
	addr := netip.MustParseAddr("192.0.2.50")
	for i := 0; i < maxSamplingRefs; i++ {
		tm, v := sampler(uint32(i+1), 100)
		m := encode.NewIPFIX()
		m.AddTemplate(tm)
		m.AddData(tm.ID, []encode.Values{v})
		d.Decode(m.IPFIX(uint32(base.Unix()), uint32(i), 1), addr, base)
	}
	m := encode.NewIPFIX()
	m.AddTemplate(tinyTemplate(400))
	vals := make([]encode.Values, 100)
	for r := range vals {
		vals[r] = encode.Values{encode.U(1, 4), encode.U(2, 4), encode.U(100, 8)}
	}
	m.AddData(400, vals)
	p := m.IPFIX(uint32(base.Unix()), 1<<20, 1)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.Decode(p, addr, base)
	}
	b.ReportMetric(float64(b.Elapsed().Nanoseconds())/float64(b.N*len(vals)), "ns/record")
}

// BenchmarkNewSessionWhenFull opens sessions from new forged domains
// against a full table: each one costs a constant amount, not a walk.
func BenchmarkNewSessionWhenFull(b *testing.B) {
	d := NewDecoder()
	for i := 0; i < d.MaxSessions; i++ {
		d.Decode(dataOnly(), netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}), base)
	}
	p := dataOnly()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d.Decode(p, netip.AddrFrom4([4]byte{11, byte(i >> 16), byte(i >> 8), byte(i)}), base)
	}
}
