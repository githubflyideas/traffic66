package store

import (
	"context"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// After one query has spilled into the temporary directory, connections
// opened later must still work: each new connection used to run SET
// temp_directory, which DuckDB refuses once the directory has been used, so
// a busy installation answered 503 to every page and to /healthz.
func TestNewConnectionsAfterSpilling(t *testing.T) {
	if testing.Short() {
		t.Skip("spills 256 MB of memory to disk")
	}
	s, err := Open(Options{Dir: t.TempDir(), Threads: 2, MemoryFraction: 0.00001}) // the 256 MB floor
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	ctx := context.Background()
	// two connections held, so that every later one is a new connection
	c1, err := s.DB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c1.Close()
	c2, err := s.DB.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer c2.Close()
	// a sort of more than the memory limit goes to the temporary directory
	var n int64
	if err := c1.QueryRowContext(ctx, `SELECT count(*) FROM (SELECT i, hash(i) AS h FROM range(60000000) t(i) ORDER BY h DESC, i)`).Scan(&n); err != nil || n != 60000000 {
		t.Fatalf("sort: %d rows, %v", n, err)
	}
	var wg sync.WaitGroup
	for range 6 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c, err := s.DB.Conn(ctx)
			if err != nil {
				t.Errorf("a connection opened after a spill: %v", err)
				return
			}
			defer c.Close()
			var x int
			if err := c.QueryRowContext(ctx, `SELECT 1`).Scan(&x); err != nil {
				t.Error(err)
			}
			// the directory is still the data directory's own
			var dir string
			if err := c.QueryRowContext(ctx, `SELECT current_setting('temp_directory')`).Scan(&dir); err != nil || !strings.HasSuffix(filepath.ToSlash(dir), "/tmp") {
				t.Errorf("temp_directory = %q, %v", dir, err)
			}
		}()
	}
	wg.Wait()
}
