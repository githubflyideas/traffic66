// Package atomicfile replaces a file in one step.
package atomicfile

import (
	"os"
	"path/filepath"
	"sync"
)

// mu lets one write at a time through. On Windows a rename onto a file
// that another rename is replacing at that moment is refused ("Access is
// denied"), so two saves at once failed; settings are saved rarely, and
// waiting costs nothing. Each write still has a temporary file of its own.
var mu sync.Mutex

// WriteFile replaces path with data: through a temporary file of its own
// in the same directory, written to disk before it is renamed into place.
// A reader sees the old file or the new one, never part of one; a crash
// leaves one of the two; and two writes at the same time cannot rename
// each other's temporary file away half written (a fixed ".tmp" name did).
func WriteFile(path string, data []byte, perm os.FileMode) error {
	mu.Lock()
	defer mu.Unlock()
	f, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(tmp, perm)
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		os.Remove(tmp)
	}
	return err
}
