package store

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
)

// SetArchive names the directory expired flow files are moved to instead
// of being deleted. Moved files stay in the segment list, so queries read
// them as before; traffic66 never deletes anything in the archive. An
// empty name goes back to deleting.
func (s *Store) SetArchive(dir string) {
	if dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
	}
	s.archMu.Lock()
	s.archDir = dir
	s.archMu.Unlock()
}

// ArchiveDir is the archive directory, empty when files are deleted.
func (s *Store) ArchiveDir() string {
	s.archMu.RLock()
	defer s.archMu.RUnlock()
	return s.archDir
}

// archiveFile moves one flow file into the archive, keeping its day
// folder, and returns its new path. A rename is tried first; across
// devices the file is copied, flushed to disk and only then removed.
func (s *Store) archiveFile(g segment) (string, bool) {
	dir := s.ArchiveDir()
	if dir == "" {
		return "", false
	}
	dst := filepath.Join(dir, filepath.Base(filepath.Dir(g.path)), filepath.Base(g.path))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		log.Printf("store: archive %s: %v", dir, err)
		return "", false
	}
	if _, err := os.Stat(dst); err == nil {
		log.Printf("store: archive already holds %s; kept in place", dst)
		return "", false
	}
	if err := os.Rename(g.path, dst); err == nil {
		return dst, true
	}
	if err := copyFileSync(g.path, dst); err != nil {
		os.Remove(dst + ".part")
		log.Printf("store: archive %s: %v", filepath.Base(g.path), err)
		return "", false
	}
	if err := os.Remove(g.path); err != nil {
		log.Printf("store: archived %s but could not remove the original: %v", filepath.Base(g.path), err)
	}
	return dst, true
}

func copyFileSync(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, in)
	if err == nil {
		err = out.Sync()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if fi, err := os.Stat(src); err == nil && fi.Size() != n {
		return fmt.Errorf("copied %d of %d bytes", n, fi.Size())
	}
	return os.Rename(tmp, dst)
}
