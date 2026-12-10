package store

import (
	"errors"
	"testing"
)

// DuckDB words the same refusal differently by platform. Both wordings
// mean the database is held by another process; nearby failures do not,
// even when their path or text happens to contain "lock".
func TestDatabaseInUseWording(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "unix lock wording",
			err:  errors.New(`IO Error: Could not set lock on file "/data/traffic66.duckdb": Conflicting lock is held in /usr/local/bin/traffic66 (PID 123) by user traffic66`),
			want: true,
		},
		{
			name: "windows sharing wording",
			err:  errors.New("IO Error: Cannot open file \"C:\\data\\traffic66.duckdb\": The process cannot access the file because it is being used by another process.\n\nFile is already open in \nC:\\traffic66\\traffic66.exe (PID 123)"),
			want: true,
		},
		{
			name: "windows holder wording alone",
			err:  errors.New("File is already open in C:\\traffic66\\traffic66.exe (PID 123)"),
			want: true,
		},
		{
			name: "permission failure under a lock path",
			err:  errors.New(`IO Error: Cannot open file "/srv/lock/traffic66.duckdb": Permission denied`),
		},
		{
			name: "unrelated block failure",
			err:  errors.New("IO Error: Could not read block 12 from the database file"),
		},
		{
			name: "damaged lock file",
			err:  errors.New("IO Error: The lock file is damaged"),
		},
		{name: "no error"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := databaseInUse(tc.err); got != tc.want {
				t.Errorf("databaseInUse(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
