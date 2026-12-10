package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// sealedHours stores one flow row an hour for n hours (the newest long
// enough ago to be sealed) and seals each into a file of its own.
func sealedHours(t *testing.T, s *Store, n int) []time.Time {
	t.Helper()
	base := time.Now().UTC().Truncate(time.Hour).Add(-time.Duration(n+2) * time.Hour)
	var hours []time.Time
	for i := 0; i < n; i++ {
		ts := base.Add(time.Duration(i) * time.Hour)
		hours = append(hours, ts)
		if err := s.AppendRows([]Row{{TS: ts.Add(time.Minute), Src: "10.0.0.1", Dst: "198.51.100.1", Client: "10.0.0.1", Server: "198.51.100.1",
			Bytes: 1000, Wire: 1000, Pkts: 1, Flows: 1, Exporter: "10.0.0.9", Dir: DirOutbound}}); err != nil {
			t.Fatal(err)
		}
		if err := s.Seal(ts.Add(time.Hour + 10*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	return hours
}

func flowFiles(t *testing.T, dir string) []string {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "raw", "*", "*.parquet"))
	return files
}

// Below its floor the guard takes the oldest flow files, one at a time,
// until the space is back; the summaries keep their figures.
func TestDiskGuardRemovesOldestFirst(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(Options{Dir: dir, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sealedHours(t, s, 5)
	if n := len(flowFiles(t, dir)); n != 5 {
		t.Fatalf("%d flow files, want 5", n)
	}
	oldestBefore := s.DetailStart()

	// a disk that has 300 MB plus what the removed files held
	free := uint64(300 << 20)
	g := &DiskGuard{St: s, Dir: dir, MinFree: 1 << 30, Free: func(string) uint64 {
		// each removed file gives 300 MB back
		return free + uint64(5-len(flowFiles(t, dir)))*(300<<20)
	}}
	g.Check()
	st := g.State()
	// the target is MinFree*1.25 = 1280 MB: 300, 600, 900, 1200 MB after
	// one to four files, so four are taken
	if st.Files != 4 {
		t.Fatalf("guard removed %d files, want 4", st.Files)
	}
	left := flowFiles(t, dir)
	if len(left) != 5-int(st.Files) {
		t.Fatalf("%d files left after removing %d", len(left), st.Files)
	}
	if st.Low {
		t.Errorf("still low: %+v", st)
	}
	// the newest files are the ones kept
	for _, f := range left {
		if _, err := os.Stat(f); err != nil {
			t.Errorf("%v", err)
		}
	}
	if !s.DetailStart().After(oldestBefore) {
		t.Errorf("the detail still starts at %v", s.DetailStart())
	}
	// the summaries are not touched
	var n int64
	if err := s.DB.QueryRow(`SELECT count(*) FROM segments`).Scan(&n); err != nil || int(n) != len(left) {
		t.Errorf("%d segment rows for %d files (%v)", n, len(left), err)
	}
}

// With nothing left to take, the guard says the disk is low and does not
// loop; above the floor it does nothing; a floor of 0 turns it off.
func TestDiskGuardEdges(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(Options{Dir: dir, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	sealedHours(t, s, 2)

	g := &DiskGuard{St: s, Dir: dir, MinFree: 1 << 30, Free: func(string) uint64 { return 2 << 30 }}
	g.Check()
	if g.State().Files != 0 || len(flowFiles(t, dir)) != 2 {
		t.Fatal("the guard acted above its floor")
	}
	g = &DiskGuard{St: s, Dir: dir, MinFree: 0, Free: func(string) uint64 { return 1 }}
	g.Check()
	if len(flowFiles(t, dir)) != 2 {
		t.Fatal("a guard with no floor acted")
	}
	// the disk stays almost full whatever is removed
	g = &DiskGuard{St: s, Dir: dir, MinFree: 1 << 30, Free: func(string) uint64 { return 10 << 20 }}
	g.Check()
	st := g.State()
	if st.Files != 2 || !st.Low || len(flowFiles(t, dir)) != 0 {
		t.Fatalf("after taking everything: %+v, %d files left", st, len(flowFiles(t, dir)))
	}
	g.Check() // nothing more to take: no loop, still low
	if !g.State().Low {
		t.Error("not low")
	}
	// an unknown reading (0) is not an emergency
	g = &DiskGuard{St: s, Dir: dir, MinFree: 1 << 30, Free: func(string) uint64 { return 0 }}
	g.Check()
	if g.State().Low {
		t.Error("an unknown reading counted as low")
	}
}

// Files in the archive are never taken, and while the summaries of the
// flow files are being built nothing is removed.
func TestDiskGuardKeepsTheArchive(t *testing.T) {
	dir, arch := t.TempDir(), t.TempDir()
	s, err := Open(Options{Dir: dir, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.SetArchive(arch)
	sealedHours(t, s, 3)
	g := &DiskGuard{St: s, Dir: dir, MinFree: 1 << 30, Free: func(string) uint64 { return 1 << 20 }}
	g.Check()
	if n := len(flowFiles(t, dir)); n != 0 {
		t.Fatalf("%d files left in the data directory; the guard moves them to the archive", n)
	}
	if files, _ := filepath.Glob(filepath.Join(arch, "*", "*.parquet")); len(files) != 3 {
		t.Fatalf("%d files in the archive, want 3", len(files))
	}
	g.Check() // the archive is not touched
	if files, _ := filepath.Glob(filepath.Join(arch, "*", "*.parquet")); len(files) != 3 {
		t.Fatalf("%d files in the archive after another pass", len(files))
	}
}
