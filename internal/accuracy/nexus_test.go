package accuracy

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"net/netip"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/encode"
)

// nexusSample is one flow_sample_expanded (sFlow v5 format 3), as a Cisco
// Nexus sends it: the data source index in a word of its own.
func nexusSample(seq, index, rate uint32, frameLen uint32, hdr []byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, seq)
	for _, v := range []uint32{0, index, rate, rate * seq, 0, 0, index, 0, 0x1a000400, 1} {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	rec := binary.BigEndian.AppendUint32(nil, 1) // ethernet
	rec = binary.BigEndian.AppendUint32(rec, frameLen)
	rec = binary.BigEndian.AppendUint32(rec, 4) // FCS stripped
	rec = binary.BigEndian.AppendUint32(rec, uint32(len(hdr)))
	rec = append(rec, hdr...)
	for len(rec)%4 != 0 {
		rec = append(rec, 0)
	}
	b = binary.BigEndian.AppendUint32(b, 1) // sampled_header
	b = binary.BigEndian.AppendUint32(b, uint32(len(rec)))
	b = append(b, rec...)
	s := binary.BigEndian.AppendUint32(nil, 3)
	s = binary.BigEndian.AppendUint32(s, uint32(len(b)))
	return append(s, b...)
}

func nexusDatagram(agent netip.Addr, seq uint32, samples [][]byte) []byte {
	b := binary.BigEndian.AppendUint32(nil, 5)
	b = binary.BigEndian.AppendUint32(b, 1)
	b = append(b, agent.AsSlice()...)
	for _, v := range []uint32{0, seq, 1000, uint32(len(samples))} {
		b = binary.BigEndian.AppendUint32(b, v)
	}
	for _, s := range samples {
		b = append(b, s...)
	}
	return b
}

// A Nexus numbers its interfaces above 2^24 (Ethernet1/1 is 0x1a000000,
// Ethernet1/2 0x1a000200, port-channel1 0x16000000) and sends expanded
// samples. Each interface's traffic is stored under that interface, and each
// keeps its own sequence of sample numbers, so the losses measured on one do
// not change the rate of another. Cutting the index to 24 bits put
// Ethernet1/1 and port-channel1 under interface 0 with one sequence between
// them, and Ethernet1/2 under interface 512; the two sequences read as one
// looked like lost samples, and the total came out 21% too high.
func TestNexusInterfacesAboveTwoToThe24(t *testing.T) {
	c, p, st := setup(t)
	agent := netip.MustParseAddr("10.0.0.9")
	rng := rand.New(rand.NewPCG(5, 6))
	const rate = 1000
	ifs := []struct {
		name  string
		index uint32
		share int // samples per round
	}{{"Ethernet1/1", 0x1a000000, 4}, {"Ethernet1/2", 0x1a000200, 2}, {"port-channel1", 0x16000000, 1}}
	truth := map[uint32]float64{}
	seqs := map[uint32]uint32{}
	start := time.Now().UTC().Truncate(time.Minute).Add(-20 * time.Minute)
	var dseq uint32
	const rounds = 6000
	for i := 0; i < rounds; i++ {
		now := start.Add(time.Duration(i) * 100 * time.Millisecond)
		var samples [][]byte
		for _, f := range ifs {
			for k := 0; k < f.share; k++ {
				ip := 46 + rng.IntN(1500-46+1)
				// a sample stands for rate packets of about its size
				truth[f.index] += float64(ip+18) * rate
				seqs[f.index]++
				hdr, _ := encode.Frame(clients[rng.IntN(len(clients))], servers[rng.IntN(len(servers))], 40000, 443, 6, 0, ip, 0x18)
				samples = append(samples, nexusSample(seqs[f.index], f.index, rate, uint32(ip+18), hdr))
			}
		}
		dseq++
		if rng.Float64() >= 0.03 { // 3% of datagrams lost on the way
			c.Handle(nexusDatagram(agent, dseq, samples), agent, now)
		}
	}
	p.FlushRows()
	p.FlushRollups()
	rows, err := st.DB.Query(`SELECT val, sum(wire)::DOUBLE FROM r_dim WHERE dim IN ('obsif', 'obsunk') GROUP BY val`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]float64{}
	for rows.Next() {
		var v string
		var w float64
		if err := rows.Scan(&v, &w); err != nil {
			t.Fatal(err)
		}
		got[v] = w
	}
	var sum float64
	for _, f := range ifs {
		key := fmt.Sprintf("%s/%d", agent, f.index)
		sum += got[key]
		check(t, f.name+" ("+key+")", got[key], truth[f.index], 0.02)
		delete(got, key)
	}
	if len(got) != 0 {
		t.Errorf("traffic stored under interfaces the switch does not have: %v", got)
	}
	var all float64
	for _, w := range truth {
		all += w
	}
	check(t, "all interfaces", wireTotal(t, p, st, agent.String(), start.Add(-time.Hour), start.Add(time.Hour)), all, 0.01)
}
