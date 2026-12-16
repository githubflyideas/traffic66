package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
)

// The default-HTTPS decision of a fresh installation is kept in a file
// of its own, written before anything else in the data directory, so a
// first start that stops half-way (the database made, the certificate
// not yet) is still a first start the next time, instead of passing for
// an existing installation by the database it left behind.
//
//	"pending"  the installation started fresh and HTTPS by default has
//	           not been settled yet: the next start settles it
//	"done"     settled: switched on, or the owner chose in Settings
//
// A directory with no such file is either fresh (nothing in it yet) or
// was written by a version from before the file: that one keeps the
// scheme it has, as upgrades always did, and is marked done.
const httpsInitFile = ".https-default"

// httpsDefaultPending reports whether this start should settle HTTPS
// by default. It must run after the data directory exists and before
// this start writes anything else in it; fresh is isFreshInstall's
// verdict, taken before the directory was made.
func httpsDefaultPending(dir string, fresh bool) (bool, error) {
	path := filepath.Join(dir, httpsInitFile)
	b, err := os.ReadFile(path)
	if err == nil {
		return strings.TrimSpace(string(b)) == "pending", nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	state := "done"
	if fresh {
		state = "pending"
	}
	if err := atomicfile.WriteFile(path, []byte(state+"\n"), 0o600); err != nil {
		return false, err
	}
	return fresh, nil
}

// markHTTPSDefaultDone records that HTTPS by default is settled.
func markHTTPSDefaultDone(dir string) error {
	return atomicfile.WriteFile(filepath.Join(dir, httpsInitFile), []byte("done\n"), 0o600)
}
