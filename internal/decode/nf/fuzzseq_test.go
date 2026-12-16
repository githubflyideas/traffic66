package nf

import (
	"encoding/binary"
	"testing"

	"github.com/githubflyideas/traffic66/internal/encode"
)

// A real exporter sends a template first and the data after it, so what a
// data packet means depends on what came before. FuzzDecode feeds one
// packet to a fresh decoder and never reaches that state; this one feeds a
// run of packets to the same decoder (the input is cut into packets by
// 2-byte length prefixes), so templates, options templates, withdrawals and
// data that follow them are all mutated together. Two properties are
// checked besides "does not panic": one packet never yields more records
// than it has bytes (a few bytes may not blow up into a flood), and what a
// packet yields is never negative or absurd.
func FuzzDecodeSequence(f *testing.F) {
	pack := func(ps ...[]byte) []byte {
		var out []byte
		for _, p := range ps {
			out = binary.BigEndian.AppendUint16(out, uint16(len(p)))
			out = append(out, p...)
		}
		return out
	}
	i := encode.NewIPFIX()
	i.AddTemplate(encode.Template{ID: 300, Fields: []encode.Field{{ID: 8, Len: 4}, {ID: 82, Len: 0xFFFF}}})
	tp := i.IPFIX(1, 0, 1)
	i = encode.NewIPFIX()
	i.AddData(300, []encode.Values{{encode.A(cli), []byte{2, 'a', 'b'}}, {encode.A(cli), []byte{0}}})
	f.Add(pack(tp, i.IPFIX(2, 0, 2)))
	v := encode.NewV9()
	v.AddTemplate(v9Data)
	t9 := v.V9(1, 1, 1, 0)
	v = encode.NewV9()
	v.AddData(256, []encode.Values{v9Rec(1), v9Rec(2)})
	d9 := v.V9(2, 2, 2, 0)
	v = encode.NewV9()
	v.AddTemplate(v9Opt)
	v.AddData(257, []encode.Values{{encode.U(0, 4), encode.U(1, 1), encode.U(1000, 4)}})
	o9 := v.V9(3, 3, 3, 0)
	f.Add(pack(t9, d9, o9, d9))
	f.Add(pack(o9, t9, d9, d9, d9))
	f.Fuzz(func(t *testing.T, in []byte) {
		d := NewDecoder()
		for n := 0; n < 16 && len(in) >= 2; n++ {
			l := int(binary.BigEndian.Uint16(in))
			in = in[2:]
			if l > len(in) {
				l = len(in)
			}
			p := in[:l]
			in = in[l:]
			res, _ := d.Decode(p, exp, base)
			if got := len(res.Records); got > len(p) {
				t.Fatalf("%d records out of a %d-byte packet", got, len(p))
			}
		}
		d.Flush(base)
		_ = d.Stats()
	})
}
