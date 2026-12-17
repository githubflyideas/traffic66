package main

import (
	"bytes"
	"image/png"
	"os"
	"testing"
)

// The tray picks the image of the tray's size out of tray.ico: the
// smallest one at least that large, else the largest.
func TestIcoImage(t *testing.T) {
	ico, err := os.ReadFile("tray.ico")
	if err != nil {
		t.Fatal(err)
	}
	for size, want := range map[int]int{16: 16, 20: 20, 24: 24, 30: 32, 32: 32, 48: 48, 64: 64, 96: 64, 1: 16} {
		img, ok := icoImage(ico, size)
		if !ok {
			t.Fatalf("size %d: no image", size)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(img))
		if err != nil {
			t.Fatalf("size %d: %v", size, err)
		}
		if cfg.Width != want || cfg.Height != want {
			t.Errorf("size %d: got %dx%d, want %d", size, cfg.Width, cfg.Height, want)
		}
	}
	for _, bad := range [][]byte{nil, ico[:5], ico[:20], append([]byte{0, 0, 2, 0}, ico[4:]...)} {
		if _, ok := icoImage(bad, 16); ok {
			t.Errorf("accepted %d damaged bytes", len(bad))
		}
	}
}
