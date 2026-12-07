package atomicfile

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
)

// Many writes of the same file at once: each succeeds, the file holds one
// of them whole, and no temporary file is left behind.
func TestConcurrentWrites(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "blocked.txt")
	const n = 64
	want := map[string]bool{}
	for i := range n {
		want[strings.Repeat(string(rune('a'+i%26)), 1000+i*977)] = true
	}
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for s := range want {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs <- WriteFile(path, []byte(s), 0o600)
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Error(err)
		}
	}
	b, err := os.ReadFile(path)
	if err != nil || !want[string(b)] {
		t.Fatalf("the file is not one of the writes whole (%d bytes, %v)", len(b), err)
	}
	if fi, _ := os.Stat(path); runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", fi.Mode().Perm())
	}
	left, _ := filepath.Glob(filepath.Join(dir, "*.tmp"))
	if len(left) != 0 {
		t.Errorf("temporary files left: %v", left)
	}
}
