package store

import (
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"path/filepath"
	"strings"

	"github.com/duckdb/duckdb-go/v2"
)

// ErrInUse is returned when another traffic66 holds the data directory.
var ErrInUse = errors.New("the data directory is in use by a running traffic66")

// databaseInUse recognises DuckDB's refusal to open a database file that
// another process holds. Unix names the conflicting lock; Windows reports
// the sharing violation and then names the process that has the file open.
// Match those whole phrases, not a lone word such as "lock": a path or an
// unrelated failure can contain that without the database being in use.
func databaseInUse(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, phrase := range []string{
		"could not set lock on file",
		"conflicting lock is held",
		"being used by another process",
		"file is already open in",
	} {
		if strings.Contains(msg, phrase) {
			return true
		}
	}
	return false
}

// Checkpoint folds the write-ahead log of the database in dir into its file
// and closes it, so that the file alone holds everything. It fails with
// ErrInUse while a traffic66 is running on dir, which makes it the test for
// "is it safe to copy this directory". It creates nothing.
func Checkpoint(dir string) error {
	dsn := filepath.Join(dir, "traffic66.duckdb") + "?" + url.Values{
		"autoinstall_known_extensions": {"false"},
		"autoload_known_extensions":    {"false"},
		"home_directory":               {dir},
	}.Encode()
	c, err := duckdb.NewConnector(dsn, nil)
	if err != nil {
		if databaseInUse(err) {
			return ErrInUse
		}
		return fmt.Errorf("cannot open the database in %s: %w", dir, err)
	}
	db := sql.OpenDB(c)
	defer c.Close()
	defer db.Close()
	if _, err := db.Exec(`CHECKPOINT`); err != nil {
		return fmt.Errorf("checkpoint: %w", err)
	}
	return nil
}
