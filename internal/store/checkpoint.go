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
		if strings.Contains(err.Error(), "lock") {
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
