package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// The data directory is the service account's own, whether this start
// creates it or finds it there.
func TestDataDirIsTheOwnersOnly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows keeps its own access lists")
	}
	fresh := filepath.Join(t.TempDir(), "new", "data")
	if err := makeDataDir(fresh); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(t.TempDir(), "old")
	if err := os.Mkdir(old, 0o755); err != nil {
		t.Fatal(err)
	}
	os.Chmod(old, 0o755)
	if err := makeDataDir(old); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{fresh, old} {
		st, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if p := st.Mode().Perm(); p != 0o700 {
			t.Errorf("%s: mode %o, want 700", dir, p)
		}
	}
}
