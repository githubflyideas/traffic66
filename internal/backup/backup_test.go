package backup

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

// dataDir makes a data directory with a database holding sealed flow
// files and summaries, and the small files a real one has.
func dataDir(t *testing.T) (dir string, wire int64) {
	t.Helper()
	dir = t.TempDir()
	s, err := store.Open(store.Options{Dir: dir, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Truncate(time.Hour).Add(-6 * time.Hour)
	for i := 0; i < 3; i++ {
		ts := base.Add(time.Duration(i) * time.Hour)
		if err := s.AppendRows([]store.Row{{TS: ts.Add(time.Minute), Src: "10.0.0.1", Dst: "198.51.100.1", Client: "10.0.0.1", Server: "198.51.100.1",
			Bytes: 1000, Wire: 1000, Pkts: 1, Flows: 1, Exporter: "10.0.0.9", Dir: store.DirOutbound}}); err != nil {
			t.Fatal(err)
		}
		if err := s.Seal(ts.Add(time.Hour + 10*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	wire = flowBytes(t, s, base)
	s.Close()
	for name, body := range map[string]string{"password": "admin:hash\n", "license.json": "{}", "inventory.txt": "net 10.0.0.0/8 LAN\n", "threats/c2.txt": "203.0.113.9\n",
		"tmp/scratch": "x", "sandbox/files.json": "[]", "password.lock": ""} {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir, wire
}

// flowBytes is the wire bytes of the flow records, read from the flow files.
func flowBytes(t *testing.T, s *store.Store, base time.Time) int64 {
	t.Helper()
	var n int64
	from, to := base.Add(-time.Hour), base.Add(10*time.Hour)
	if err := s.DB.QueryRow(`SELECT CAST(coalesce(sum(wire), 0) AS BIGINT) FROM `+s.Source(from, to)+` WHERE ts >= ? AND ts < ?`, from, to).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// checkOwnerOnly checks the 0600 a snapshot and a restored secret file
// are written with. That mode is a Unix property: Windows reports 0666
// for ordinary files whatever mode was asked for, so there the file's
// existence is what can be checked.
func checkOwnerOnly(t *testing.T, path, what string) {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Errorf("%s: %v", what, err)
		return
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("%s: mode %v, want 0600", what, fi.Mode().Perm())
	}
}

func TestBackupRoundTrip(t *testing.T) {
	dir, wire := dataDir(t)
	out := filepath.Join(t.TempDir(), "snap.tar.gz")
	m, err := Create(Options{Dir: dir, Out: out, Version: "9.9.9"})
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, f := range m.Files {
		have[f.Path] = true
	}
	for _, want := range []string{"traffic66.duckdb", "password", "license.json", "inventory.txt", "threats/c2.txt"} {
		if !have[want] {
			t.Errorf("%s is not in the snapshot", want)
		}
	}
	for _, no := range []string{"tmp/scratch", "sandbox/files.json", "password.lock"} {
		if have[no] {
			t.Errorf("%s is in the snapshot", no)
		}
	}
	raw := 0
	for p := range have {
		if strings.HasPrefix(p, "raw/") {
			raw++
		}
	}
	if raw != 3 {
		t.Errorf("%d flow files in the snapshot, want 3", raw)
	}
	checkOwnerOnly(t, out, "the snapshot")
	if _, err := os.Stat(out + ".part"); !os.IsNotExist(err) {
		t.Error("the .part file was left")
	}
	if got, err := Verify(out); err != nil || len(got.Files) != len(m.Files) || got.Version != "9.9.9" {
		t.Fatalf("verify: %+v %v", got, err)
	}

	// the original goes first: the restored directory is read on its own,
	// as on another machine, and not from the files it was copied from
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "restored")
	if _, aside, err := Restore(out, dest, false); err != nil || aside != "" {
		t.Fatalf("restore: %q %v", aside, err)
	}
	checkOwnerOnly(t, filepath.Join(dest, "password"), "the password file after restore")
	s, err := store.Open(store.Options{Dir: dest, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatalf("the restored directory does not open: %v", err)
	}
	defer s.Close()
	base := time.Now().UTC().Truncate(time.Hour).Add(-6 * time.Hour)
	if got := flowBytes(t, s, base); got != wire || wire != 3000 {
		t.Errorf("restored flow bytes %d, want %d (3000 stored)", got, wire)
	}
}

func TestBackupWithoutFlowDetail(t *testing.T) {
	dir, _ := dataDir(t)
	out := filepath.Join(t.TempDir(), "snap.tar.gz")
	m, err := Create(Options{Dir: dir, Out: out, NoRaw: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range m.Files {
		if strings.HasPrefix(f.Path, "raw/") {
			t.Errorf("%s is in a snapshot made without the flow detail", f.Path)
		}
	}
	if !m.NoRaw {
		t.Error("the manifest does not say so")
	}
}

// A snapshot with a byte changed never restores anything but what was put
// in. Most changes are found (the stream's own checksum, the file checksums);
// a few land in bits of the compressed stream that do not change what it
// decodes to, and such a snapshot restores exactly the original files, which
// is checked. The gzip trailer is read to its end, so damage there is always
// found.
func TestDamagedSnapshotIsRefused(t *testing.T) {
	dir, _ := dataDir(t)
	out := filepath.Join(t.TempDir(), "snap.tar.gz")
	orig, err := Create(Options{Dir: dir, Out: out})
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	same := func(m Manifest) bool {
		if len(m.Files) != len(orig.Files) {
			return false
		}
		for i := range m.Files {
			if m.Files[i] != orig.Files[i] {
				return false
			}
		}
		return true
	}
	var at []int
	for i := 1; i <= 40; i++ {
		at = append(at, len(b)*i/42)
	}
	at = append(at, len(b)-40, len(b)-9, len(b)-5, len(b)-1)
	detected := 0
	for _, pos := range at {
		c := append([]byte(nil), b...)
		c[pos] ^= 0xff
		bad := filepath.Join(t.TempDir(), "bad.tar.gz")
		os.WriteFile(bad, c, 0o600)
		got, verr := Verify(bad)
		dest := filepath.Join(t.TempDir(), "dest")
		_, _, rerr := Restore(bad, dest, false)
		if verr != nil {
			detected++
			if rerr == nil {
				t.Errorf("byte %d: verify refused the snapshot but restore took it", pos)
			}
			if _, err := os.Stat(dest); err == nil {
				t.Errorf("byte %d: a refused restore left %s", pos, dest)
			}
			if _, err := os.Stat(dest + ".restoring"); err == nil {
				t.Errorf("byte %d: a refused restore left its staging directory", pos)
			}
			continue
		}
		if pos >= len(b)-12 {
			t.Errorf("damage at byte %d, in the gzip trailer, was not found", pos)
		}
		if !same(got) || rerr != nil {
			t.Errorf("byte %d: the snapshot verified but is not the original (%v)", pos, rerr)
		}
	}
	if detected < len(at)*3/4 {
		t.Errorf("only %d of %d changes were found", detected, len(at))
	}
	// truncated
	cut := filepath.Join(filepath.Dir(out), "cut.tar.gz")
	os.WriteFile(cut, b[:len(b)/2], 0o600)
	if _, err := Verify(cut); err == nil {
		t.Error("a truncated snapshot verified")
	}
}

// Paths that leave the directory, and links, are refused.
func TestHostileSnapshotIsRefused(t *testing.T) {
	for _, name := range []string{"../evil", "/etc/evil", "a/../../evil", "a\\b", ""} {
		p := filepath.Join(t.TempDir(), "h.tar.gz")
		f, _ := os.Create(p)
		gz := gzip.NewWriter(f)
		tw := tar.NewWriter(gz)
		tw.WriteHeader(&tar.Header{Name: name, Mode: 0o600, Size: 1, Typeflag: tar.TypeReg})
		tw.Write([]byte("x"))
		tw.Close()
		gz.Close()
		f.Close()
		dest := filepath.Join(t.TempDir(), "dest")
		if _, _, err := Restore(p, dest, false); err == nil {
			t.Errorf("%q was restored", name)
		}
	}
	p := filepath.Join(t.TempDir(), "l.tar.gz")
	f, _ := os.Create(p)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "link", Linkname: "/etc/passwd", Typeflag: tar.TypeSymlink})
	tw.Close()
	gz.Close()
	f.Close()
	if _, err := Verify(p); err == nil {
		t.Error("a link was accepted")
	}
}

func TestRestoreNeverOverwrites(t *testing.T) {
	dir, _ := dataDir(t)
	out := filepath.Join(t.TempDir(), "snap.tar.gz")
	if _, err := Create(Options{Dir: dir, Out: out}); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	os.WriteFile(filepath.Join(dest, "mine.txt"), []byte("keep"), 0o600)
	if _, _, err := Restore(out, dest, false); err == nil || !strings.Contains(err.Error(), "-force") {
		t.Fatalf("a directory with files was accepted: %v", err)
	}
	if b, _ := os.ReadFile(filepath.Join(dest, "mine.txt")); string(b) != "keep" {
		t.Fatal("the existing file was touched")
	}
	m, aside, err := Restore(out, dest, true)
	if err != nil || aside == "" || len(m.Files) == 0 {
		t.Fatalf("forced restore: %q %v", aside, err)
	}
	if b, _ := os.ReadFile(filepath.Join(aside, "mine.txt")); string(b) != "keep" {
		t.Error("what was there is not in the directory moved aside")
	}
	if _, err := os.Stat(filepath.Join(dest, "traffic66.duckdb")); err != nil {
		t.Error("the restored database is missing")
	}
}

// The lock on a database is the process's: a second process holding the
// directory is what a running traffic66 is, so the test starts one (this
// test binary, asked to hold the directory until its input closes).
func TestMain(m *testing.M) {
	if dir := os.Getenv("T66_HOLD_DIR"); dir != "" {
		s, err := store.Open(store.Options{Dir: dir, Threads: 1})
		if err != nil {
			os.Stderr.WriteString("hold: " + err.Error() + "\n")
			os.Exit(2)
		}
		os.Stdout.WriteString("held\n")
		io.Copy(io.Discard, os.Stdin)
		s.Close()
		return
	}
	os.Exit(m.Run())
}

func TestBackupRefusesDirectoryInUse(t *testing.T) {
	dir, _ := dataDir(t)
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), "T66_HOLD_DIR="+dir)
	in, _ := cmd.StdinPipe()
	outp, _ := cmd.StdoutPipe()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { in.Close(); cmd.Wait() }()
	buf := make([]byte, 5)
	if _, err := io.ReadFull(outp, buf); err != nil || string(buf) != "held\n" {
		t.Fatalf("the holding process did not start: %q %v", buf, err)
	}
	_, err := Create(Options{Dir: dir, Out: filepath.Join(t.TempDir(), "s.tar.gz")})
	if err == nil || !strings.Contains(err.Error(), "running") {
		t.Fatalf("a database in use was copied: %v", err)
	}
	if _, _, err := Restore(filepath.Join(t.TempDir(), "none"), dir, true); err == nil {
		t.Error("restore into a directory in use was accepted")
	}
	in.Close()
	cmd.Wait()
	if _, err := Create(Options{Dir: t.TempDir(), Out: filepath.Join(t.TempDir(), "s.tar.gz")}); err == nil {
		t.Error("an empty directory was accepted")
	}
	if _, err := Create(Options{Dir: dir, Out: filepath.Join(dir, "inside.tar.gz")}); err == nil {
		t.Error("a snapshot inside the data directory was accepted")
	}
}
