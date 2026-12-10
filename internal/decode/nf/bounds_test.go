package nf

import (
	"net/netip"
	"runtime"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
)

func session1(d *Decoder, addr netip.Addr, domain uint32) *session {
	for k, s := range d.sessions {
		if k.addr == addr && k.domain == domain {
			return s
		}
	}
	return nil
}

func tinyTemplate(id uint16) encode.Template {
	return encode.Template{ID: id, Fields: []encode.Field{{ID: ieSrcIPv4, Len: 4}, {ID: ieDstIPv4, Len: 4}, {ID: ieOctetDelta, Len: 8}}}
}

// A session keeps at most maxTemplates templates; one it already has is
// still replaced, and the refusals are counted.
func TestTemplatesPerSessionAreBounded(t *testing.T) {
	d := NewDecoder()
	for i := 0; i < 3*maxTemplates; i++ {
		m := encode.NewIPFIX()
		m.AddTemplate(tinyTemplate(uint16(256 + i)))
		if _, err := d.Decode(m.IPFIX(uint32(base.Unix()), uint32(i), 1), exp, base); err != nil {
			t.Fatal(err)
		}
	}
	s := session1(d, exp, 1)
	if len(s.templates) != maxTemplates || len(s.tmplDesc) > maxTemplates || len(s.tmplDir) > maxTemplates {
		t.Fatalf("%d templates, %d descriptions, want %d", len(s.templates), len(s.tmplDesc), maxTemplates)
	}
	if s.stats.RefusedTemplates != 2*maxTemplates {
		t.Errorf("%d templates refused, want %d", s.stats.RefusedTemplates, 2*maxTemplates)
	}
	// a template the session has is replaced by a new definition
	m := encode.NewIPFIX()
	m.AddTemplate(encode.Template{ID: 256, Fields: []encode.Field{{ID: ieSrcIPv4, Len: 4}}})
	d.Decode(m.IPFIX(uint32(base.Unix()), 0, 1), exp, base)
	if n := len(s.templates[256].fields); n != 1 {
		t.Errorf("the template was not replaced: %d fields", n)
	}
}

// The tables of declared rates stop growing at maxSamplingRefs, and a rate
// already in one still changes.
func TestSamplingTablesAreBounded(t *testing.T) {
	d := NewDecoder()
	opt := encode.Template{ID: 402, Scope: []encode.Field{{ID: ieInIf, Len: 4}}, Fields: []encode.Field{{ID: ieSamplingInterval, Len: 4}}}
	send := func(ifx, rate uint64, seq uint32) {
		m := encode.NewIPFIX()
		m.AddTemplate(opt)
		m.AddData(opt.ID, []encode.Values{{encode.U(ifx, 4), encode.U(rate, 4)}})
		d.Decode(m.IPFIX(uint32(base.Unix()), seq, 1), exp, base)
	}
	for i := 0; i < 3*maxSamplingRefs; i++ {
		send(uint64(i+1), 1000, uint32(i))
	}
	s := session1(d, exp, 1)
	if len(s.byIf) != maxSamplingRefs {
		t.Fatalf("%d interface rates, want %d", len(s.byIf), maxSamplingRefs)
	}
	send(1, 2000, 1)
	if s.byIf[1] != 2000 {
		t.Errorf("a rate in the table did not change: %d", s.byIf[1])
	}
}

// Data sets waiting for a template are held up to maxHeldSets, however
// small they are.
func TestHeldSetsAreBounded(t *testing.T) {
	d := NewDecoder()
	for i := 0; i < 3*maxHeldSets; i++ {
		m := encode.NewIPFIX()
		m.AddData(999, []encode.Values{{encode.U(1, 4)}})
		d.Decode(m.IPFIX(uint32(base.Unix()), uint32(i), 1), exp, base)
	}
	s := session1(d, exp, 1)
	if s.heldSets != maxHeldSets || len(s.held[999]) != maxHeldSets {
		t.Fatalf("%d held sets (%d counted), want %d", len(s.held[999]), s.heldSets, maxHeldSets)
	}
	if s.stats.DroppedSets != 2*maxHeldSets {
		t.Errorf("%d dropped, want %d", s.stats.DroppedSets, 2*maxHeldSets)
	}
	// the account is given back when they expire
	d.Flush(base.Add(d.HoldFor + time.Second))
	if s.heldSets != 0 || s.heldBytes != 0 {
		t.Errorf("held sets %d, bytes %d after they expired", s.heldSets, s.heldBytes)
	}
}

// One source address has at most maxDomainsPerAddr sessions and leaves
// room for the others; when they expire the address's tables go with them.
func TestDomainsPerAddressAreBounded(t *testing.T) {
	d := NewDecoder()
	for dom := uint32(1); dom <= maxDomainsPerAddr+50; dom++ {
		m := encode.NewIPFIX()
		m.AddTemplate(tinyTemplate(400))
		d.Decode(m.IPFIX(uint32(base.Unix()), 0, dom), exp, base)
	}
	n := 0
	for k := range d.sessions {
		if k.addr == exp {
			n++
		}
	}
	if n != maxDomainsPerAddr {
		t.Fatalf("%d sessions for one address, want %d", n, maxDomainsPerAddr)
	}
	other := netip.MustParseAddr("192.0.2.77")
	m := encode.NewIPFIX()
	m.AddTemplate(tinyTemplate(400))
	if _, err := d.Decode(m.IPFIX(uint32(base.Unix()), 0, 1), other, base); err != nil || session1(d, other, 1) == nil {
		t.Fatalf("another address was refused: %v", err)
	}
	d.byAddr[exp] = 1000
	d.Flush(base.Add(sessionIdle + time.Hour))
	if len(d.sessions) != 0 || len(d.perAddr) != 0 || len(d.byAddr) != 0 {
		t.Errorf("after expiry: %d sessions, %d address counts, %d borrowed rates", len(d.sessions), len(d.perAddr), len(d.byAddr))
	}
}

// Records waiting for a sampling rate are bounded over all sessions
// together; the ones beyond leave unscaled, none is lost.
func TestPendingTotalIsBounded(t *testing.T) {
	d := NewDecoder()
	d.MaxPendingTotal = 50
	got := 0
	for dom := uint32(1); dom <= 4; dom++ {
		for i := 0; i < 50; i++ {
			m := encode.NewIPFIX()
			m.AddTemplate(ipfixFlowTmpl)
			m.AddData(400, []encode.Values{ipfixFlow(1, 2)})
			res, err := d.Decode(m.IPFIX(uint32(base.Unix()), uint32(i), dom), exp, base)
			if err != nil {
				t.Fatal(err)
			}
			got += len(res.Records)
		}
	}
	if d.pendingTotal > 50 {
		t.Errorf("%d records waiting, cap 50", d.pendingTotal)
	}
	held := 0
	for _, s := range d.sessions {
		held += len(s.pending)
	}
	if held != d.pendingTotal || got+held != 200 {
		t.Errorf("counted %d, held %d, released %d: %d of 200", d.pendingTotal, held, got, got+held)
	}
}

// A template has at most maxTemplateFields fields and a session at most
// maxSessionFields in all; a withdrawn template gives its fields back.
func TestTemplateFieldsAreBounded(t *testing.T) {
	d := NewDecoder()
	wide := func(id uint16, n int) encode.Template {
		fs := make([]encode.Field, n)
		for i := range fs {
			fs[i] = encode.Field{ID: ieOctetDelta, Len: 8}
		}
		return encode.Template{ID: id, Fields: fs}
	}
	send := func(tp encode.Template, seq uint32) {
		m := encode.NewIPFIX()
		m.AddTemplate(tp)
		d.Decode(m.IPFIX(uint32(base.Unix()), seq, 1), exp, base)
	}
	send(wide(300, maxTemplateFields+1), 0)
	s := session1(d, exp, 1)
	if s != nil && s.templates[300] != nil {
		t.Fatal("a template over the per-template cap was kept")
	}
	for i := 0; i < maxSessionFields/maxTemplateFields; i++ {
		send(wide(uint16(400+i), maxTemplateFields), uint32(i+1))
	}
	s = session1(d, exp, 1)
	if s.fields != maxSessionFields || len(s.templates) != maxSessionFields/maxTemplateFields {
		t.Fatalf("%d fields in %d templates, want %d fields", s.fields, len(s.templates), maxSessionFields)
	}
	send(wide(900, 1), 100)
	if s.templates[900] != nil {
		t.Error("a template beyond the per-session cap was kept")
	}
	// replacing one with a smaller template fits; withdrawing gives fields back
	send(wide(400, 10), 101)
	if s.fields != maxSessionFields-maxTemplateFields+10 {
		t.Errorf("%d fields after a template got smaller", s.fields)
	}
	m := encode.NewIPFIX()
	m.AddTemplate(encode.Template{ID: 401}) // zero fields: a withdrawal in IPFIX
	d.Decode(m.IPFIX(uint32(base.Unix()), 102, 1), exp, base)
	if s.fields != maxSessionFields-2*maxTemplateFields+10 || s.templates[401] != nil {
		t.Errorf("%d fields after a withdrawal (template present: %v)", s.fields, s.templates[401] != nil)
	}
}

// Whatever the datagrams contain, what the decoder holds for them has an
// upper limit: many domains of one address, each defining as many large
// templates as it can, do not grow the heap past a fixed amount.
func TestMemoryHeldIsBounded(t *testing.T) {
	d := NewDecoder()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	fs := make([]encode.Field, maxTemplateFields)
	for i := range fs {
		fs[i] = encode.Field{ID: ieOctetDelta, Len: 8}
	}
	for dom := uint32(1); dom <= 4*maxDomainsPerAddr; dom++ {
		for tid := 0; tid < maxTemplates+50; tid++ {
			m := encode.NewIPFIX()
			m.AddTemplate(encode.Template{ID: uint16(256 + tid), Fields: fs})
			m.AddData(uint16(2000+tid%40), []encode.Values{{encode.U(1, 4)}})
			d.Decode(m.IPFIX(uint32(base.Unix()), uint32(tid), dom), exp, base)
		}
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	grown := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	runtime.KeepAlive(d)
	if grown > 150<<20 {
		t.Errorf("the decoder holds %d MB after %d domains of one address", grown>>20, 4*maxDomainsPerAddr)
	}
	t.Logf("held after the flood: %d MB in %d sessions", grown>>20, len(d.sessions))
}

// A session that has sent only templates is dropped sooner than one that
// has delivered records.
func TestEmptySessionExpiresSooner(t *testing.T) {
	d := NewDecoder()
	base := time.Unix(1_700_000_000, 0)
	exp := netip.MustParseAddr("192.0.2.9")
	m := encode.NewIPFIX()
	m.AddTemplate(tinyTemplate(400))
	if _, err := d.Decode(m.IPFIX(uint32(base.Unix()), 0, 1), exp, base); err != nil {
		t.Fatal(err)
	}
	d.Flush(base.Add(emptyIdle - time.Minute))
	if len(d.sessions) != 1 {
		t.Fatalf("session dropped too early")
	}
	d.Flush(base.Add(emptyIdle + time.Minute))
	if len(d.sessions) != 0 {
		t.Errorf("empty session kept: %d", len(d.sessions))
	}
}
