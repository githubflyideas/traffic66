package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/store"
)

func TestParseMinFree(t *testing.T) {
	dir := t.TempDir()
	for in, want := range map[string]uint64{
		"0": 0, "5GB": 5 << 30, "5 gb": 5 << 30, "512MB": 512 << 20, "1.5GB": 3 << 29, "2TB": 2 << 40, "1024": 1024, "10KB": 10 << 10,
	} {
		got, err := parseMinFree(in, dir)
		if err != nil || got != want {
			t.Errorf("%q: %d, %v; want %d", in, got, err, want)
		}
	}
	for _, in := range []string{"", "auto", "AUTO"} {
		got, err := parseMinFree(in, dir)
		if err != nil || got < 1<<30 || got > 20<<30 {
			t.Errorf("%q: %d, %v; want between 1 and 20 GiB", in, got, err)
		}
	}
	for _, in := range []string{"abc", "-1GB", "GB", "5XB"} {
		if _, err := parseMinFree(in, dir); err == nil {
			t.Errorf("%q accepted", in)
		}
	}
}

func TestStoreHelp(t *testing.T) {
	if h := storeHelp(errors.New("cannot open the database in /d: io error"), "/d"); !strings.Contains(h, "traffic66 restore") || !strings.Contains(h, "/d") {
		t.Errorf("no guidance for a damaged database: %q", h)
	}
	for _, err := range []error{store.ErrInUse, errors.New("the data directory /d is in use by another traffic66"), errors.New("the data was written by a newer version")} {
		if h := storeHelp(err, "/d"); h != "" {
			t.Errorf("%v: guidance added to a message that already says what to do: %q", err, h)
		}
	}
}
