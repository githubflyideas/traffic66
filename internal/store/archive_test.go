package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sealedStore(t *testing.T, raw int) (*Store, time.Time) {
	t.Helper()
	base := time.Now().UTC().Truncate(time.Hour).AddDate(0, 0, -20)
	s, err := Open(Options{Dir: t.TempDir(), Threads: 2, RawDays: raw})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	s.stopFold()
	if err := s.AppendRows(routeFixture(base)); err != nil {
		t.Fatal(err)
	}
	if err := s.Seal(time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if len(s.segCache) == 0 {
		t.Fatal("nothing sealed")
	}
	return s, base
}

func countRows(t *testing.T, s *Store, from, to time.Time) int64 {
	t.Helper()
	var n int64
	if err := s.DB.QueryRow(`SELECT count(*) FROM ` + s.Source(from, to)).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func parquets(dir string) (n int) {
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && filepath.Ext(p) == ".parquet" {
			n++
		}
		return nil
	})
	return
}

// With an archive directory the expired files are moved there, queries
// keep reading them, and a later pass never deletes them.
func TestRetainMovesExpiredFilesToArchive(t *testing.T) {
	s, base := sealedStore(t, 7)
	from, to := base.Add(-time.Hour), base.Add(24*time.Hour)
	before := countRows(t, s, from, to)
	if before == 0 {
		t.Fatal("no rows")
	}
	arch := t.TempDir()
	s.SetArchive(arch)
	if err := s.Retain(time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if parquets(filepath.Join(s.opt.Dir, "raw")) != 0 {
		t.Error("expired files are still in the data directory")
	}
	if parquets(arch) == 0 {
		t.Fatal("nothing reached the archive")
	}
	if got := countRows(t, s, from, to); got != before {
		t.Errorf("rows after archiving: %d, want %d", got, before)
	}
	if s.DetailStart().IsZero() {
		t.Error("the archived records no longer count as records")
	}
	// the archive is never emptied by traffic66, even with it switched off
	s.SetArchive("")
	if err := s.Retain(time.Now().UTC().AddDate(0, 0, 400)); err != nil {
		t.Fatal(err)
	}
	if parquets(arch) == 0 {
		t.Error("a pass deleted files from the archive")
	}
}

// Without one, the files are deleted as before.
func TestRetainDeletesWithoutArchive(t *testing.T) {
	s, _ := sealedStore(t, 7)
	if err := s.Retain(time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if parquets(s.opt.Dir) != 0 {
		t.Error("expired files were kept")
	}
}

// A hold released twice counts once: one more decrement left the count
// below zero, and no retention pass ran again until a restart.
func TestHoldExpiryReleasedTwice(t *testing.T) {
	s, _ := sealedStore(t, 7)
	release := s.HoldExpiry()
	release()
	release()
	if n := s.holds.Load(); n != 0 {
		t.Fatalf("holds after a double release: %d, want 0", n)
	}
	arch := t.TempDir()
	s.SetArchive(arch)
	if err := s.Retain(time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if parquets(arch) == 0 {
		t.Error("retention did not run after a double release")
	}
}
