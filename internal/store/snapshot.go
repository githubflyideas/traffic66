package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// SnapshotFile is a flow file the segment list of a snapshot names.
type SnapshotFile struct {
	Path string // as the segment list has it
	Rows int64
}

// Snapshot writes a copy of the database to dst while traffic66 keeps
// running: DuckDB copies what one transaction sees, so the copy is the
// database at one moment, and writing goes on meanwhile. It returns the
// flow files the copy's segment list names; each was written before its
// row, so all of them were there when the copy was taken.
//
// While a snapshot is held (HoldExpiry), retention does not delete or
// archive flow files, so the files named stay there to be copied too.
func (s *Store) Snapshot(ctx context.Context, dst string) ([]SnapshotFile, error) {
	if _, err := os.Stat(dst); err == nil {
		return nil, fmt.Errorf("%s already exists", dst)
	}
	conn, err := s.DB.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	var cur string
	if err := conn.QueryRowContext(ctx, `SELECT current_database()`).Scan(&cur); err != nil {
		return nil, err
	}
	const as = "t66_snapshot"
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`ATTACH '%s' AS %s`, sqlPath(dst), as)); err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	attached := true
	fail := func(err error) ([]SnapshotFile, error) {
		if attached {
			conn.ExecContext(context.Background(), `DETACH `+as)
		}
		os.Remove(dst)
		os.Remove(dst + ".wal")
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	if _, err := conn.ExecContext(ctx, fmt.Sprintf(`COPY FROM DATABASE "%s" TO %s`, strings.ReplaceAll(cur, `"`, `""`), as)); err != nil {
		return fail(err)
	}
	rows, err := conn.QueryContext(ctx, `SELECT path, rows FROM `+as+`.segments ORDER BY min_ts`)
	if err != nil {
		return fail(err)
	}
	var files []SnapshotFile
	for rows.Next() {
		var f SnapshotFile
		if err := rows.Scan(&f.Path, &f.Rows); err != nil {
			rows.Close()
			return fail(err)
		}
		files = append(files, f)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fail(err)
	}
	if _, err := conn.ExecContext(ctx, `DETACH `+as); err != nil {
		attached = false
		return fail(err)
	}
	if _, err := os.Stat(dst + ".wal"); err == nil {
		return fail(fmt.Errorf("the copy was left with a write-ahead log"))
	}
	return files, nil
}

// HoldExpiry keeps retention from deleting or archiving flow files until
// the returned func is called; the files due go in the first pass after.
func (s *Store) HoldExpiry() (release func()) {
	s.holds.Add(1)
	var once sync.Once
	// a second call does nothing: one more decrement would leave the
	// count below zero, and retention would never run again
	return func() { once.Do(func() { s.holds.Add(-1) }) }
}

// SnapshotDir is where snapshots are written before they leave: the
// database's scratch directory, on the data disk and left out of backups.
func (s *Store) SnapshotDir() string { return filepath.Join(s.opt.Dir, "tmp") }

// DatabaseSize is the size of the database file, about what a snapshot
// of it takes on disk (a copy leaves out freed blocks, so it is smaller).
func (s *Store) DatabaseSize() int64 {
	fi, err := os.Stat(filepath.Join(s.opt.Dir, "traffic66.duckdb"))
	if err != nil {
		return 0
	}
	return fi.Size()
}
