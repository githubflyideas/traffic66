package main

import (
	"os"
	"runtime"
)

// makeDataDir creates the data directory, or opens one that is there,
// as the service account's own: it holds the password hashes, the
// licence, the private key of the HTTPS certificate and the alert
// settings, so other accounts on the machine have no reason to look
// inside. A directory that is there already is set the same way when
// this account owns it; one it cannot change is used as it is.
// Windows keeps its own access lists and is left alone.
func makeDataDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	st, err := os.Stat(dir)
	if err != nil {
		return err
	}
	if perm := st.Mode().Perm(); perm&0o077 != 0 {
		os.Chmod(dir, perm&^0o077)
	}
	return nil
}
