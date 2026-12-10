package diskfree

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// A real directory has a disk with a size, and the free space on it is
// never more than that size. Writing a file does not make it grow.
func TestFreeAndTotal(t *testing.T) {
	dir := t.TempDir()
	total, free := Total(dir), Free(dir)
	switch runtime.GOOS {
	case "linux", "darwin", "freebsd", "windows":
		if total == 0 {
			t.Fatalf("Total(%s) = 0 on %s", dir, runtime.GOOS)
		}
		if free > total {
			t.Fatalf("free %d > total %d", free, total)
		}
		if err := os.WriteFile(filepath.Join(dir, "f"), make([]byte, 1<<20), 0o644); err != nil {
			t.Fatal(err)
		}
		if after := Free(dir); after > total {
			t.Fatalf("free after write %d > total %d", after, total)
		}
	default:
		if total != 0 || free != 0 {
			t.Fatalf("unsupported system answered %d/%d, want unknown (0)", free, total)
		}
	}
}

// A directory that does not exist is unknown, 0 — never an error or a guess.
func TestMissingDirectoryIsUnknown(t *testing.T) {
	p := filepath.Join(t.TempDir(), "does", "not", "exist")
	if Free(p) != 0 || Total(p) != 0 {
		t.Fatalf("missing dir: free %d total %d, want 0", Free(p), Total(p))
	}
}
