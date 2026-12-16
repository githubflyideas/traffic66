package main

import (
	"os"
	"path/filepath"
	"testing"
)

// A first start that stops before HTTPS by default is settled is still
// pending at the next start, though the database it made is there; an
// installation from before the marker keeps its scheme.
func TestHTTPSDefaultMarker(t *testing.T) {
	dir := t.TempDir()
	if p, err := httpsDefaultPending(dir, isFreshInstall(dir)); err != nil || !p {
		t.Fatalf("fresh directory: pending=%v %v", p, err)
	}
	// the first start dies after making the database
	os.WriteFile(filepath.Join(dir, "traffic66.duckdb"), []byte("x"), 0o600)
	if p, err := httpsDefaultPending(dir, isFreshInstall(dir)); err != nil || !p {
		t.Fatalf("after an interrupted first start: pending=%v %v", p, err)
	}
	if err := markHTTPSDefaultDone(dir); err != nil {
		t.Fatal(err)
	}
	if p, _ := httpsDefaultPending(dir, isFreshInstall(dir)); p {
		t.Fatal("still pending once settled")
	}

	old := t.TempDir() // written by a version from before the marker
	os.WriteFile(filepath.Join(old, "traffic66.duckdb"), []byte("x"), 0o600)
	if p, err := httpsDefaultPending(old, isFreshInstall(old)); err != nil || p {
		t.Fatalf("upgraded installation: pending=%v %v", p, err)
	}
	if b, _ := os.ReadFile(filepath.Join(old, httpsInitFile)); string(b) != "done\n" {
		t.Fatalf("upgraded installation not marked settled: %q", b)
	}
}
