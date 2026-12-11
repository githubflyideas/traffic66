package store

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/githubflyideas/traffic66/internal/diskfree"
)

// ErrBackfilling is returned while the summaries of existing flow files are
// being built: a file removed before it is summarised would leave a hole in
// the summaries that nothing can fill.
var ErrBackfilling = fmt.Errorf("the summaries of the flow files are still being built")

// DropOldestFlowFile gives disk space back by moving the oldest sealed flow
// file to the archive (when there is one) or removing it. Only files in the
// data directory are touched; one already in the archive never is. The
// summaries stay, so totals, billing and the long charts keep their figures;
// what goes is the per-flow detail of that hour. It returns the size freed in
// the data directory, and false when there is nothing left to take.
func (s *Store) DropOldestFlowFile() (int64, bool, error) {
	if s.backfilling() {
		return 0, false, ErrBackfilling
	}
	raw := filepath.Join(s.opt.Dir, "raw") + string(filepath.Separator)
	s.segMu.RLock()
	var oldest *segment
	for i := range s.segCache {
		g := &s.segCache[i]
		if !strings.HasPrefix(g.path, raw) {
			continue
		}
		if oldest == nil || g.max.Before(oldest.max) {
			oldest = g
		}
	}
	var g segment
	if oldest != nil {
		g = *oldest
	}
	s.segMu.RUnlock()
	if oldest == nil {
		return 0, false, nil
	}
	var size int64
	if fi, err := os.Stat(g.path); err == nil {
		size = fi.Size()
	}
	if dst, ok := s.archiveFile(g); ok {
		if _, err := s.DB.Exec(`UPDATE segments SET path = ? WHERE path = ?`, dst, g.path); err != nil {
			os.Rename(dst, g.path)
			return 0, false, fmt.Errorf("archived %s but could not record it: %w", filepath.Base(g.path), err)
		}
	} else if s.ArchiveDir() != "" {
		// the archive cannot take it: it is not deleted instead
		return 0, false, nil
	} else {
		if err := os.Remove(g.path); err != nil && !os.IsNotExist(err) {
			return 0, false, err
		}
		if _, err := s.DB.Exec(`DELETE FROM segments WHERE path = ?`, g.path); err != nil {
			return size, true, fmt.Errorf("removed %s but its row stayed: %w", filepath.Base(g.path), err)
		}
	}
	err := s.loadSegments()
	s.forgetDetailStart()
	return size, true, err
}

// forgetDetailStart drops the cached start of the flow detail, which a
// removed file moves forward; left alone, a query could be sent to detail
// that is gone for up to a minute.
func (s *Store) forgetDetailStart() {
	s.ddMu.Lock()
	s.ddAt = time.Time{}
	s.ddMu.Unlock()
}

// DefaultMinFree is the free space the guard keeps: a twentieth of the disk,
// at least 1 GiB and at most 5 GiB.
func DefaultMinFree(dir string) uint64 {
	const gib = 1 << 30
	min := diskfree.Total(dir) / 20
	switch {
	case min < gib:
		return gib
	case min > 5*gib:
		return 5 * gib
	}
	return min
}

// GuardState is what the guard reports.
type GuardState struct {
	MinFree  uint64    `json:"min_free"` // the floor, bytes; 0 when the guard is off
	Free     uint64    `json:"free"`     // free space at the last check
	Low      bool      `json:"low"`      // below the floor and nothing left to remove
	Files    int64     `json:"files"`    // flow files removed or archived early since start
	Bytes    int64     `json:"bytes"`    // and what they held
	LastDrop time.Time `json:"last_drop,omitempty"`
}

// DiskGuard keeps free space on the data disk above a floor. Retention
// removes detail by age; it knows nothing of the disk, so a burst of traffic
// can fill it first. The guard looks at the free space every minute and,
// below the floor, takes the oldest flow files until the space is back.
type DiskGuard struct {
	St      *Store
	Dir     string
	MinFree uint64              // 0 turns the guard off
	Free    func(string) uint64 // the disk's free space; the system's by default

	mu sync.Mutex
	gs GuardState
}

func (g *DiskGuard) free() uint64 {
	if g.Free != nil {
		return g.Free(g.Dir)
	}
	return diskfree.Free(g.Dir)
}

// State is the guard's last word.
func (g *DiskGuard) State() GuardState {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.gs
}

// Check makes one pass.
func (g *DiskGuard) Check() {
	if g == nil || g.MinFree == 0 {
		return
	}
	free := g.free()
	g.mu.Lock()
	g.gs.MinFree, g.gs.Free = g.MinFree, free
	g.mu.Unlock()
	if free == 0 { // the system gives no answer: nothing to act on
		return
	}
	var files, bytes int64
	if free < g.MinFree {
		target := g.MinFree + g.MinFree/4
		for free < target {
			n, ok, err := g.St.DropOldestFlowFile()
			if err != nil {
				log.Printf("store: disk guard: %v", err)
			}
			if !ok {
				break
			}
			files++
			bytes += n
			free = g.free()
		}
		// no flow file left to give up and still below the floor:
		// the billing samples go next, oldest month first, so they
		// are inside the guard like everything else
		for free < target {
			n, err := g.St.DropOldestSampleMonth()
			if err != nil {
				log.Printf("store: disk guard: %v", err)
			}
			if n == 0 {
				break
			}
			log.Printf("store: disk guard: %d MB free, below the %d MB kept; deleted the oldest month of billing samples (%d rows) to make room",
				free>>20, g.MinFree>>20, n)
			free = g.free()
		}
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	g.gs.Free = free
	g.gs.Files += files
	g.gs.Bytes += bytes
	wasLow := g.gs.Low
	g.gs.Low = free < g.MinFree
	if files > 0 {
		g.gs.LastDrop = time.Now()
		log.Printf("store: disk guard: %d MB free, below the %d MB kept; moved or removed %d flow files (%d MB), oldest first",
			free>>20, g.MinFree>>20, files, bytes>>20)
	}
	if g.gs.Low && !wasLow {
		log.Printf("store: disk guard: %d MB free, below the %d MB kept, and no flow file is left to give up; free space on this disk",
			free>>20, g.MinFree>>20)
	}
}

// Run checks at once and then every minute until ctx ends.
func (g *DiskGuard) Run(ctx context.Context) {
	if g == nil || g.MinFree == 0 {
		return
	}
	g.Check()
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			g.Check()
		}
	}
}
