package nf

import (
	"math/rand"
	"net/netip"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
)

// ledger checks every total the decoder keeps against the sum of what its
// sessions hold.
func ledger(t *testing.T, d *Decoder, step int) {
	t.Helper()
	var tmpl, fields, held, pend int
	for _, s := range d.sessions {
		tmpl += len(s.templates)
		fields += s.fields
		for _, hs := range s.held {
			for _, h := range hs {
				held += len(h.body) + heldOverhead
			}
		}
		pend += len(s.pending)
	}
	if tmpl != d.templatesTotal || fields != d.fieldsTotal || held != d.heldBytesTotal || pend != d.pendingTotal {
		t.Fatalf("step %d: totals templates %d/%d fields %d/%d held %d/%d pending %d/%d (kept/summed)", step,
			d.templatesTotal, tmpl, d.fieldsTotal, fields, d.heldBytesTotal, held, d.pendingTotal, pend)
	}
}

// After any mix of new sessions, replaced templates, held data, expiry and
// give-ups, the totals the limits rest on equal what the sessions hold.
func TestTotalsMatchWhatSessionsHold(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	d := NewDecoder()
	d.MaxSessions = 200
	d.MaxTemplatesTotal = 300
	d.MaxFieldsTotal = 3000
	d.MaxHeldBytesTotal = 200 << 10
	now := base
	for step := 0; step < 4000; step++ {
		addr := netip.AddrFrom4([4]byte{10, 8, byte(rng.Intn(6)), byte(rng.Intn(40))})
		dom := uint32(rng.Intn(60))
		m := encode.NewIPFIX()
		switch rng.Intn(4) {
		case 0, 1: // a template, often replacing one already there
			fs := make([]encode.Field, 1+rng.Intn(12))
			for i := range fs {
				fs[i] = encode.Field{ID: ieOctetDelta, Len: 8}
			}
			m.AddTemplate(encode.Template{ID: uint16(256 + rng.Intn(6)), Fields: fs})
		case 2: // data for a template that may not be there yet
			vals := make([]encode.Values, 1+rng.Intn(20))
			for i := range vals {
				vals[i] = encode.Values{encode.U(1, 8)}
			}
			m.AddData(uint16(256+rng.Intn(6)), vals)
		default: // the real shape, with a record
			m.AddTemplate(ipfixData)
			m.AddData(ipfixData.ID, []encode.Values{ipfixRec(100)})
		}
		d.Decode(m.IPFIX(uint32(now.Unix()), uint32(step), dom), addr, now)
		if step%97 == 0 {
			now = now.Add(time.Duration(rng.Intn(400)) * time.Second)
			d.Flush(now)
		}
		ledger(t, d, step)
	}
	t.Logf("%d sessions, %d given up, %d templates, %d held bytes at the end", len(d.sessions), d.Evicted, d.templatesTotal, d.heldBytesTotal)
}
