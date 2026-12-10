package capture

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestHtons(t *testing.T) {
	if htons(0x0003) != 0x0300 || htons(0x1234) != 0x3412 {
		t.Fatal("htons does not swap bytes")
	}
}

func TestInterfacesListsLoopback(t *testing.T) {
	ifs, err := Interfaces()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, s := range ifs {
		if strings.HasPrefix(s, "lo ") {
			found = true
		}
	}
	if !found {
		t.Fatalf("loopback not listed: %v", ifs)
	}
}

// On the loopback interface: without CAP_NET_RAW the error says what is
// missing; with it, packets sent to 127.0.0.1 are seen and become flows.
func TestStartLoopback(t *testing.T) {
	sink := &sliceSink{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c, err := Start(ctx, "lo", sink)
	if err != nil {
		if !strings.Contains(err.Error(), "CAP_NET_RAW") {
			t.Fatalf("permission error does not name CAP_NET_RAW: %v", err)
		}
		t.Skip("no CAP_NET_RAW here: ", err)
	}
	if c.Method != "AF_PACKET" || c.Iface != "lo" {
		t.Fatalf("method %q iface %q", c.Method, c.Iface)
	}
	conn, err := net.Dial("udp", "127.0.0.1:9")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && c.Packets.Load() == 0 {
		conn.Write([]byte("traffic66"))
		time.Sleep(20 * time.Millisecond)
	}
	if c.Packets.Load() == 0 {
		t.Fatal("no packets seen on lo")
	}
	_ = c.src.Drops()
	cancel()
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && len(sink.all()) == 0 {
		time.Sleep(20 * time.Millisecond)
	}
	if len(sink.all()) == 0 {
		t.Fatal("stopping the capture flushed no flows")
	}
}
