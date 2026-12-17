package nf

import (
	"net/netip"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
)

// Templates as Juniper and Cisco devices export them. The field ids and
// lengths, in their order, are those of captures of the devices named
// (a "s" marks an options scope field); the values in the records are
// made up for each test. What is checked is what a collector gets wrong
// with these devices: the sampling rate each declares in its own way,
// the time fields each uses, and the counters of firewall events.

// layout reads "8/4 12/4 ..." into template fields; scope fields ("s1/4")
// go first in an options template.
func layout(id uint16, s string) encode.Template {
	t := encode.Template{ID: id}
	for _, f := range strings.Fields(s) {
		scope := strings.HasPrefix(f, "s")
		f = strings.TrimPrefix(f, "s")
		i := strings.IndexByte(f, '/')
		fid, _ := strconv.Atoi(f[:i])
		flen, _ := strconv.Atoi(f[i+1:])
		fd := encode.Field{ID: uint16(fid), Len: uint16(flen)}
		if scope {
			t.Scope = append(t.Scope, fd)
		} else {
			t.Fields = append(t.Fields, fd)
		}
	}
	return t
}

// record makes one data record of t: the values given by field id, zeros
// for the rest (an empty value for a variable-length field). A number is
// written in the field's length; an address or bytes as they are.
func record(t encode.Template, vals map[uint16]any) encode.Values {
	var out encode.Values
	for _, f := range append(append([]encode.Field{}, t.Scope...), t.Fields...) {
		v, ok := vals[f.ID]
		switch {
		case f.Len == 0xFFFF:
			b, _ := v.([]byte)
			out = append(out, append([]byte{byte(len(b))}, b...))
		case !ok:
			out = append(out, make([]byte, f.Len))
		default:
			switch x := v.(type) {
			case netip.Addr:
				out = append(out, encode.A(x))
			case []byte:
				b := make([]byte, f.Len)
				copy(b, x)
				out = append(out, b)
			case int:
				out = append(out, encode.U(uint64(x), int(f.Len)))
			case uint64:
				out = append(out, encode.U(x, int(f.Len)))
			}
		}
	}
	return out
}

func decodeAll(t *testing.T, d *Decoder, msgs ...[]byte) []recSummary {
	t.Helper()
	var out []recSummary
	for _, m := range msgs {
		res, err := d.Decode(m, exp, base)
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range res.Records {
			out = append(out, recSummary{r.Src.String(), r.Bytes, r.Mult, r.SamplingKnown, r.Start, r.End})
		}
	}
	return out
}

type recSummary struct {
	src   string
	bytes uint64
	mult  float64
	known bool
	start time.Time
	end   time.Time
}

// Cisco IOS-XR, IPFIX: the sampler table is an options template scoped
// by selectorId (302) with samplingPacketInterval (305), selectorAlgorithm
// (304), samplingSize (309) and samplingPopulation (310), and no
// samplingPacketSpace (306). Releases differ in what they put in 305: one
// in 256 came as 305=1, 309=1, 310=256 and as 305=256, 309=1, 310=256.
// Read as packets selected without any passed over, 305 made every one of
// them one in one. The flow times are uptime fields (22/21) against the
// system's start time from another options template (149 scope, 160).
func TestCiscoIOSXRIPFIX(t *testing.T) {
	samplers := layout(257, "s302/4 305/4 304/2 309/4 310/4 84/90 335/65535")
	sysInit := layout(338, "s149/4 160/8")
	data := layout(342, "2/8 1/8 27/16 28/16 10/4 14/4 22/4 21/4 31/4 64/4 7/2 11/2 16/4 17/4 63/16 30/1 29/1 4/1 6/2 5/1 61/1 89/4 302/4 234/4 235/4 52/1 53/1 198/8")
	src6, dst6 := netip.MustParseAddr("2001:db8::1"), netip.MustParseAddr("2001:db8:1::2")
	// up longer than one wrap of the 32-bit uptime fields: 60 days
	initMs := base.Add(-60 * 24 * time.Hour).UnixMilli()
	upNow := uint64(base.UnixMilli()-initMs) & 0xFFFFFFFF
	m := encode.NewIPFIX()
	m.AddTemplate(samplers)
	m.AddTemplate(sysInit)
	m.AddTemplate(data)
	m.AddData(338, []encode.Values{record(sysInit, map[uint16]any{149: 7, 160: uint64(initMs)})})
	m.AddData(257, []encode.Values{
		record(samplers, map[uint16]any{302: 1, 305: 1, 304: 3, 309: 1, 310: 256, 84: []byte("OLD-STYLE"), 335: []byte("OLD-STYLE")}),
		record(samplers, map[uint16]any{302: 2, 305: 1024, 304: 3, 309: 1, 310: 1024, 84: []byte("NEW-STYLE"), 335: []byte("NEW-STYLE")}),
		record(samplers, map[uint16]any{302: 3, 305: 1, 304: 3, 309: 1, 310: 1, 84: []byte("UNSAMPLED"), 335: []byte("UNSAMPLED")}),
	})
	flow := func(sel int, bytes int) encode.Values {
		return record(data, map[uint16]any{1: bytes, 2: 1, 27: src6, 28: dst6, 4: 6, 302: sel,
			22: upNow - 30000, 21: upNow - 2000})
	}
	m.AddData(342, []encode.Values{flow(1, 100), flow(2, 100), flow(3, 100)})
	got := decodeAll(t, NewDecoder(), m.IPFIX(uint32(base.Unix()), 0, 7))
	if len(got) != 3 {
		t.Fatalf("%d records", len(got))
	}
	for i, want := range []float64{256, 1024, 1} {
		if got[i].mult != want || !got[i].known {
			t.Errorf("selector %d: mult %v known %v, want %v", i+1, got[i].mult, got[i].known, want)
		}
	}
	if want := base.Add(-2 * time.Second); !got[0].end.Equal(want) || !got[0].start.Equal(want.Add(-28*time.Second)) {
		t.Errorf("times %v – %v, want the end at %v: the uptime wrapped since the start", got[0].start, got[0].end, want)
	}
}

// Cisco IOS-XR, NetFlow v9: the sampler table is an options template
// scoped by system with samplerId (48, two bytes), samplerRandomInterval
// (50), samplerMode (49) and samplerName (84); the data records name
// their sampler in 48. The times are uptime fields against the header's
// uptime, which runs for months on a router and wraps every 49.7 days.
func TestCiscoIOSXRv9(t *testing.T) {
	samplers := layout(257, "s1/4 48/2 50/4 49/1 84/32")
	data := layout(260, "2/4 1/4 8/4 12/4 10/4 14/4 21/4 22/4 7/2 11/2 16/4 17/4 18/4 9/1 13/1 4/1 6/1 5/1 61/1 89/1 48/2 234/4 235/4")
	d := NewDecoder()
	m := encode.NewV9()
	m.AddTemplate(samplers)
	m.AddTemplate(data)
	m.AddData(257, []encode.Values{
		record(samplers, map[uint16]any{48: 1, 50: 1000, 49: 2, 84: []byte("SM-1000")}),
		record(samplers, map[uint16]any{48: 2, 50: 4000, 49: 2, 84: []byte("SM-4000")}),
	})
	// The header was stamped just after the uptime wrapped; the first flow
	// ended just before the wrap, the second 5 ms after the header's
	// uptime (devices stamp the header first), the third normally.
	var up uint32 = 3000 // up-10000 is before the wrap
	flow := func(sampler, first, last uint32) encode.Values {
		return record(data, map[uint16]any{1: 1500, 2: 1, 8: cli, 12: srv, 4: 17, 48: int(sampler),
			22: uint64(first), 21: uint64(last)})
	}
	m.AddData(260, []encode.Values{
		flow(1, 0xFFFFFFFF-20000, 0xFFFFFFFF-1000),
		flow(2, up-10000, up+5),
		flow(1, up-4000, up-1000),
	})
	got := decodeAll(t, d, m.V9(up, uint32(base.Unix()), 1, 2081))
	if len(got) != 3 {
		t.Fatalf("%d records", len(got))
	}
	if got[0].mult != 1000 || got[1].mult != 4000 || got[2].mult != 1000 {
		t.Errorf("mults %v %v %v", got[0].mult, got[1].mult, got[2].mult)
	}
	if want := base.Add(-4001 * time.Millisecond); !got[0].end.Equal(want) {
		t.Errorf("across the wrap: end %v, want %v", got[0].end, want)
	}
	if want := base.Add(5 * time.Millisecond); !got[1].end.Equal(want) {
		t.Errorf("ended after the header: end %v, want %v (not 49.7 days earlier)", got[1].end, want)
	}
	if want := base.Add(-time.Second); !got[2].end.Equal(want) || !got[2].start.Equal(want.Add(-3*time.Second)) {
		t.Errorf("times %v – %v", got[2].start, got[2].end)
	}
}

// Juniper MX (inline J-Flow), IPFIX: the rate is samplingInterval (34) in
// an options template scoped by exportingProcessId (144), sent by each
// line card under its own observation domain; data records carry MPLS
// labels, 64-bit counters and absolute millisecond times. A line card
// that has not sent its options yet borrows the rate its device declared
// in another domain.
func TestJuniperMXIPFIX(t *testing.T) {
	opts := layout(512, "s144/4 41/8 42/8 160/8 130/4 131/16 34/4 36/2 37/2 214/1 215/1")
	data := layout(260, "70/3 71/3 72/3 47/4 8/4 12/4 5/1 4/1 7/2 11/2 32/2 10/4 58/2 9/1 13/1 16/4 17/4 15/4 6/1 14/4 52/1 53/1 136/1 60/1 18/4 61/1 243/2 245/2 54/4 1/8 2/8 152/8 153/8")
	ms := base.UnixMilli()
	flow := func(bytes int) encode.Values {
		return record(data, map[uint16]any{8: cli, 12: srv, 4: 6, 7: 50522, 11: 443, 10: 532, 14: 540,
			1: bytes, 2: 3, 152: uint64(ms - 60000), 153: uint64(ms - 1000), 60: 4})
	}
	d := NewDecoder()
	m := encode.NewIPFIX()
	m.AddTemplate(opts)
	m.AddTemplate(data)
	m.AddData(512, []encode.Values{record(opts, map[uint16]any{144: 1, 160: uint64(ms - 86400000), 34: 1000, 36: 60, 37: 60})})
	m.AddData(260, []encode.Values{flow(4500)})
	got := decodeAll(t, d, m.IPFIX(uint32(base.Unix()), 0, 524288))
	if len(got) != 1 || got[0].mult != 1000 || !got[0].known || got[0].bytes != 4500 {
		t.Fatalf("FPC 0: %+v", got)
	}
	if !got[0].end.Equal(base.Add(-time.Second)) || !got[0].start.Equal(base.Add(-time.Minute)) {
		t.Errorf("times %v – %v", got[0].start, got[0].end)
	}
	// another line card: templates and data, no options of its own yet
	m = encode.NewIPFIX()
	m.AddTemplate(data)
	m.AddData(260, []encode.Values{flow(1500)})
	got = decodeAll(t, d, m.IPFIX(uint32(base.Unix()), 0, 851968))
	if len(got) != 1 || got[0].mult != 1000 {
		t.Fatalf("FPC 1: %+v", got)
	}
}

// Juniper SRX, NetFlow v9: the options template's system scope field has
// a length of zero, and an unsampled SRX declares samplingInterval 1. The
// times are uptime fields against the header.
func TestJuniperSRXv9(t *testing.T) {
	opts := layout(256, "s1/0 35/1 34/4")
	data := layout(257, "8/4 12/4 5/1 4/1 7/2 11/2 32/2 10/4 9/1 13/1 16/4 17/4 18/4 6/1 14/4 15/4 1/4 2/4 22/4 21/4 60/1")
	m := encode.NewV9()
	m.AddTemplate(opts)
	m.AddTemplate(data)
	m.AddData(256, []encode.Values{record(opts, map[uint16]any{35: 2, 34: 1})})
	m.AddData(257, []encode.Values{record(data, map[uint16]any{8: cli, 12: srv, 4: 6, 1: 9000, 2: 6,
		22: 100000 - 30000, 21: 100000 - 500, 60: 4})})
	got := decodeAll(t, NewDecoder(), m.V9(100000, uint32(base.Unix()), 1, 0))
	if len(got) != 1 || got[0].mult != 1 || !got[0].known || got[0].bytes != 9000 {
		t.Fatalf("%+v", got)
	}
	if !got[0].end.Equal(base.Add(-500*time.Millisecond)) || !got[0].start.Equal(base.Add(-30*time.Second)) {
		t.Errorf("times %v – %v", got[0].start, got[0].end)
	}
}

// Cisco ASA, NSEL over NetFlow v9: one record per connection event, no
// sampling declared because event logging is not sampled. A flow-create
// event carries no traffic; a teardown carries the initiator's and the
// responder's bytes (231, 232), the connection's start (152) and the
// event's time (323), which is when the flow ended. Older software marks
// the event in 40005 and counts the bytes as a running total (85). The
// records must leave at once as unsampled, not wait five minutes for a
// rate that never comes and then be marked as a guess.
func TestCiscoASANSEL(t *testing.T) {
	v2 := layout(263, "148/4 8/4 7/2 10/2 12/4 11/2 14/2 4/1 176/1 177/1 225/4 226/4 227/2 228/2 233/1 33002/2 323/8 231/4 232/4 152/8")
	v1 := layout(263, "148/4 8/4 7/2 10/2 12/4 11/2 14/2 4/1 176/1 177/1 40001/4 40002/4 40003/2 40004/2 40005/1 33002/2 323/8 85/4")
	ms := base.UnixMilli()
	m := encode.NewV9()
	m.AddTemplate(v2)
	m.AddData(263, []encode.Values{
		// flow created
		record(v2, map[uint16]any{148: 77, 8: cli, 12: srv, 7: 61775, 11: 80, 4: 6, 233: 1, 323: uint64(ms - 60000), 152: uint64(ms - 60000)}),
		// flow torn down a minute later
		record(v2, map[uint16]any{148: 77, 8: cli, 12: srv, 7: 61775, 11: 80, 4: 6, 233: 2, 323: uint64(ms - 1000), 231: 81, 232: 763, 152: uint64(ms - 60000)}),
	})
	got := decodeAll(t, NewDecoder(), m.V9(1000000, uint32(base.Unix()), 1, 0))
	if len(got) != 2 {
		t.Fatalf("%d records: %+v", len(got), got)
	}
	if got[0].bytes != 81 || got[1].bytes != 763 || got[0].src != cli.String() || got[1].src != srv.String() {
		t.Errorf("bytes %d (%s) and %d (%s)", got[0].bytes, got[0].src, got[1].bytes, got[1].src)
	}
	for _, r := range got {
		if r.mult != 1 || !r.known {
			t.Errorf("mult %v known %v: unsampled, and known to be", r.mult, r.known)
		}
		if !r.start.Equal(base.Add(-time.Minute)) || !r.end.Equal(base.Add(-time.Second)) {
			t.Errorf("times %v – %v", r.start, r.end)
		}
	}

	m = encode.NewV9()
	m.AddTemplate(v1)
	m.AddData(263, []encode.Values{record(v1, map[uint16]any{148: 78, 8: cli, 12: srv, 4: 1, 40005: 2, 323: uint64(ms - 2000), 85: 56})})
	got = decodeAll(t, NewDecoder(), m.V9(1000000, uint32(base.Unix()), 1, 0))
	if len(got) != 1 || got[0].bytes != 56 || got[0].mult != 1 || !got[0].known || !got[0].end.Equal(base.Add(-2*time.Second)) {
		t.Fatalf("older NSEL: %+v", got)
	}
}

// Cisco IOS and IOS-XE Flexible NetFlow over v9: a record may carry no
// time at all (an ISR 1941 exporting a record without timestamps), or
// absolute millisecond times (an ASR 1001-X).
func TestCiscoFNFv9Times(t *testing.T) {
	isr := layout(256, "8/4 12/4 10/4 7/2 11/2 5/1 4/1 6/1 61/1 243/2 56/6 15/4 1/4 2/4 95/4")
	asr := layout(259, "8/4 12/4 5/1 4/1 7/2 11/2 10/4 95/4 15/4 14/4 61/1 1/4 2/4 152/8 153/8")
	ms := base.UnixMilli()
	m := encode.NewV9()
	m.AddTemplate(isr)
	m.AddTemplate(asr)
	m.AddData(256, []encode.Values{record(isr, map[uint16]any{8: cli, 12: srv, 4: 6, 1: 700, 2: 2})})
	m.AddData(259, []encode.Values{record(asr, map[uint16]any{8: cli, 12: srv, 4: 6, 1: 900, 2: 3, 152: uint64(ms - 20000), 153: uint64(ms - 3000)})})
	d := NewDecoder()
	d.Unsampled[exp] = true // neither declares a rate: the operator said these are unsampled
	got := decodeAll(t, d, m.V9(500000, uint32(base.Unix()), 1, 0))
	if len(got) != 2 {
		t.Fatalf("%d records", len(got))
	}
	if !got[0].end.Equal(base) || !got[0].start.Equal(base) {
		t.Errorf("no time fields: %v – %v, want the export time", got[0].start, got[0].end)
	}
	if !got[1].end.Equal(base.Add(-3*time.Second)) || !got[1].start.Equal(base.Add(-20*time.Second)) {
		t.Errorf("absolute times: %v – %v", got[1].start, got[1].end)
	}
}
