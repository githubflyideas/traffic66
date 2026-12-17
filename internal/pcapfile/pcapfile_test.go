package pcapfile

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"
	"time"
)

func readAll(t *testing.T, b []byte) []Packet {
	t.Helper()
	rd, err := NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	var out []Packet
	for {
		var p Packet
		err := rd.Next(&p)
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		p.Data = append([]byte(nil), p.Data...)
		out = append(out, p)
	}
}

func TestPcapRoundTrip(t *testing.T) {
	var buf bytes.Buffer
	w, _ := NewWriter(&buf, LinkEthernet)
	t0 := time.Date(2026, 9, 1, 10, 0, 0, 123456000, time.UTC)
	w.Write(t0, []byte{1, 2, 3}, 60)
	w.Write(t0.Add(time.Second), []byte{4, 5}, 2)
	for _, b := range [][]byte{buf.Bytes()} {
		ps := readAll(t, b)
		if len(ps) != 2 || !ps[0].Time.Equal(t0) || ps[0].WireLen != 60 || ps[1].Link != LinkEthernet || !bytes.Equal(ps[1].Data, []byte{4, 5}) {
			t.Fatalf("%+v", ps)
		}
	}
	// cut off in the middle of a packet: the complete ones are kept
	if ps := readAll(t, buf.Bytes()[:buf.Len()-1]); len(ps) != 1 {
		t.Fatalf("truncated: %d packets", len(ps))
	}
}

// pcapng written by hand: section header, two interfaces (the second with
// nanosecond resolution), enhanced and simple packet blocks, an unknown block.
func TestPcapng(t *testing.T) {
	le := binary.LittleEndian
	var b bytes.Buffer
	block := func(typ uint32, body []byte) {
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
		n := uint32(12 + len(body))
		b.Write(le.AppendUint32(le.AppendUint32(nil, typ), n))
		b.Write(body)
		b.Write(le.AppendUint32(nil, n))
	}
	shb := le.AppendUint32(nil, 0x1a2b3c4d)
	shb = append(shb, 1, 0, 0, 0)
	shb = append(shb, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff)
	block(0x0a0d0d0a, shb)
	idb := func(link uint16, opts []byte) []byte {
		x := le.AppendUint16(nil, link)
		x = append(x, 0, 0)
		x = le.AppendUint32(x, 0)
		return append(x, opts...)
	}
	block(1, idb(LinkEthernet, nil))
	block(1, idb(LinkRaw, []byte{9, 0, 1, 0, 9, 0, 0, 0, 0, 0, 0, 0})) // if_tsresol=9, end
	epb := func(id uint32, ts uint64, data []byte, orig uint32) []byte {
		x := le.AppendUint32(nil, id)
		x = le.AppendUint32(x, uint32(ts>>32))
		x = le.AppendUint32(x, uint32(ts))
		x = le.AppendUint32(x, uint32(len(data)))
		x = le.AppendUint32(x, orig)
		return append(x, data...)
	}
	t0 := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	block(6, epb(0, uint64(t0.UnixMicro()), []byte{1, 2, 3}, 100))
	block(99, []byte{1, 2, 3, 4})
	block(6, epb(1, uint64(t0.Add(time.Second+7).UnixNano()), []byte{0x45, 0}, 2))
	block(3, append(le.AppendUint32(nil, 5), 9, 9, 9, 9, 9, 9, 9))
	ps := readAll(t, b.Bytes())
	if len(ps) != 3 {
		t.Fatalf("%d packets", len(ps))
	}
	if !ps[0].Time.Equal(t0) || ps[0].WireLen != 100 || ps[0].Link != LinkEthernet {
		t.Errorf("first %+v", ps[0])
	}
	if !ps[1].Time.Equal(t0.Add(time.Second+7)) || ps[1].Link != LinkRaw {
		t.Errorf("second %+v", ps[1])
	}
	if len(ps[2].Data) != 5 || !ps[2].Time.Equal(ps[1].Time) {
		t.Errorf("simple %+v", ps[2])
	}
}

func TestNotACapture(t *testing.T) {
	gz := []byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 3}
	for _, b := range [][]byte{[]byte("hello world, this is text"), gz, []byte("ustar\x00")} {
		if _, err := NewReader(bytes.NewReader(b)); err != ErrFormat {
			t.Fatalf("%q: %v", b, err)
		}
	}
}

// A capture file is read from an upload: whatever it holds, reading it
// ends, and no packet is longer than the reader allows.
func FuzzReader(f *testing.F) {
	var buf bytes.Buffer
	w, _ := NewWriter(&buf, LinkEthernet)
	t0 := time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)
	w.Write(t0, []byte{1, 2, 3}, 60)
	w.Write(t0.Add(time.Second), []byte{4, 5}, 2)
	f.Add(buf.Bytes())
	le := binary.LittleEndian
	var ng bytes.Buffer
	block := func(typ uint32, body []byte) {
		for len(body)%4 != 0 {
			body = append(body, 0)
		}
		ng.Write(le.AppendUint32(le.AppendUint32(nil, typ), uint32(12+len(body))))
		ng.Write(body)
		ng.Write(le.AppendUint32(nil, uint32(12+len(body))))
	}
	block(0x0a0d0d0a, append(le.AppendUint32(nil, 0x1a2b3c4d), 1, 0, 0, 0, 255, 255, 255, 255, 255, 255, 255, 255))
	block(1, []byte{1, 0, 0, 0, 0, 0, 4, 0})
	block(6, append(make([]byte, 20), 1, 2, 3, 4))
	f.Add(ng.Bytes())
	f.Fuzz(func(t *testing.T, b []byte) {
		rd, err := NewReader(bytes.NewReader(b))
		if err != nil {
			return
		}
		var p Packet
		for i := 0; i < len(b)+2; i++ { // each packet takes at least one byte
			if err := rd.Next(&p); err != nil {
				return
			}
			if len(p.Data) > maxPacket {
				t.Fatalf("packet of %d bytes", len(p.Data))
			}
		}
		t.Fatal("the reader does not stop")
	})
}

func TestPcapNGHighBitLengthsDoNotPanic(t *testing.T) {
	// Section Header Block (28 bytes) + Interface Description Block (20 bytes)
	// + Enhanced Packet Block with high-bit id/incl (would wrap negative on 32-bit int)
	// + Simple Packet Block with high-bit orig (would wrap negative on 32-bit int).
	var buf []byte
	put32 := func(v uint32) {
		buf = append(buf, byte(v), byte(v>>8), byte(v>>16), byte(v>>24))
	}
	// SHB
	put32(0x0a0d0d0a)
	put32(28)
	put32(0x1a2b3c4d)
	put32(0x00010000)
	put32(0xffffffff)
	put32(0xffffffff)
	put32(28)
	// IDB (type 1, len 20)
	put32(1)
	put32(20)
	put32(1) // link=Ethernet, reserved=0
	put32(65535)
	put32(20)
	// EPB (type 6, len 32) with id=0x80000000, incl=0xffffffff
	put32(6)
	put32(32)
	put32(0x80000000)
	put32(0)
	put32(0)
	put32(0xffffffff)
	put32(0xffffffff)
	put32(32)
	// SPB (type 3, len 20) with orig=0x80000000 and 4 bytes of payload
	put32(3)
	put32(20)
	put32(0x80000000)
	put32(0x01020304)
	put32(20)

	rd, err := NewReader(bytes.NewReader(buf))
	if err != nil {
		t.Fatalf("NewReader: %v", err)
	}
	var pkt Packet
	if err := rd.Next(&pkt); err != nil {
		t.Fatalf("expected SPB packet after skipping invalid EPB, got: %v", err)
	}
	if len(pkt.Data) != 4 {
		t.Fatalf("SPB len = %d, want 4", len(pkt.Data))
	}
}
