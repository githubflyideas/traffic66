package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/s3/s3test"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Sealing and opening give the bytes back at every length around the
// chunk size; a changed byte, a dropped chunk, a cut-off end and another
// key all fail.
func TestSealOpen(t *testing.T) {
	s, other := &sealer{key: bytes.Repeat([]byte{1}, 32)}, &sealer{key: bytes.Repeat([]byte{2}, 32)}
	for _, n := range []int{0, 1, cryptChunk - 1, cryptChunk, cryptChunk + 1, 3*cryptChunk + 17} {
		plain := make([]byte, n)
		rand.Read(plain)
		sealed, err := io.ReadAll(s.seal(bytes.NewReader(plain)))
		if err != nil {
			t.Fatal(err)
		}
		if n > 64 && bytes.Contains(sealed, plain[:64]) {
			t.Fatalf("%d: the plaintext shows in the sealed object", n)
		}
		open := func(s *sealer, b []byte) ([]byte, error) {
			r, err := s.open(bytes.NewReader(b))
			if err != nil {
				return nil, err
			}
			return io.ReadAll(r)
		}
		if got, err := open(s, sealed); err != nil || !bytes.Equal(got, plain) {
			t.Fatalf("%d: open: %v, equal %v", n, err, bytes.Equal(got, plain))
		}
		if _, err := open(other, sealed); err == nil {
			t.Errorf("%d: opened with another key", n)
		}
		changed := append([]byte(nil), sealed...)
		changed[len(changed)-1] ^= 1
		if _, err := open(s, changed); err == nil {
			t.Errorf("%d: a changed byte was not noticed", n)
		}
		head := len(cryptMagic) + cryptSalt
		if n > cryptChunk {
			if _, err := open(s, sealed[:head+cryptChunk+16]); err == nil {
				t.Errorf("%d: an object cut at a chunk boundary was taken as whole", n)
			}
			dropped := append(append([]byte(nil), sealed[:head]...), sealed[head+cryptChunk+16:]...)
			if _, err := open(s, dropped); err == nil {
				t.Errorf("%d: a dropped chunk was not noticed", n)
			}
		}
		if _, err := open(s, sealed[:len(sealed)-1]); err == nil {
			t.Errorf("%d: a cut-off end was not noticed", n)
		}
	}
}

// With a passphrase every object in the bucket is encrypted and the
// restore gives back the data; a wrong or missing passphrase is refused,
// both for a backup and for a restore; and turning encryption on sends
// every flow file again, encrypted, instead of naming the plain ones.
func TestS3BackupEncrypted(t *testing.T) {
	dir, _ := dataDir(t)
	s, err := store.Open(store.Options{Dir: dir, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Truncate(time.Hour).Add(-6 * time.Hour)
	f := s3test.New()
	ctx := context.Background()
	opt := S3Options{Client: s3test.Client(t, f), Prefix: "site", Version: "9.9.9"}

	// a plain backup first, then encryption is turned on
	if _, err := BackupS3(ctx, s, dir, opt); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	opt.Passphrase = "correct horse battery staple"
	r, err := BackupS3(ctx, s, dir, opt)
	if err != nil {
		t.Fatal(err)
	}
	if !r.Manifest.Encrypted || r.Sent != 3 || r.Reused != 0 || !r.Manifest.DB.Encrypted {
		t.Fatalf("encrypted backup: encrypted %v, sent %d, named again %d", r.Manifest.Encrypted, r.Sent, r.Reused)
	}
	if _, ok := f.Objs["site/"+cryptFile]; !ok {
		t.Fatal("no encryption.json in the folder")
	}
	for _, e := range append(r.Manifest.Raw, r.Manifest.DB) {
		obj := f.Objs[e.Key]
		if !e.Encrypted || !strings.HasSuffix(e.Key, ".enc") || !bytes.HasPrefix(obj, []byte(cryptMagic)) {
			t.Errorf("%s is not encrypted", e.Key)
		}
		if bytes.Contains(obj, []byte("PAR1")) || bytes.Contains(obj, []byte("traffic66.duckdb")) {
			t.Errorf("%s shows its plaintext", e.Key)
		}
	}

	// another backup with the same passphrase names the encrypted files again
	time.Sleep(1100 * time.Millisecond)
	if r2, err := BackupS3(ctx, s, dir, opt); err != nil || r2.Reused != 3 {
		t.Fatalf("second encrypted backup: %v, named again %d", err, r2.Reused)
	}
	// no passphrase, or another, is refused before anything is sent
	puts := f.Puts
	for _, pass := range []string{"", "wrong"} {
		o := opt
		o.Passphrase = pass
		if _, err := BackupS3(ctx, s, dir, o); err == nil {
			t.Errorf("a backup with passphrase %q was taken", pass)
		}
	}
	if f.Puts != puts {
		t.Error("a refused backup sent something")
	}
	s.Close()
	os.RemoveAll(dir)

	dest := filepath.Join(t.TempDir(), "restored")
	if _, _, err := RestoreS3(ctx, opt.Client, opt.Prefix, "", dest, "", false); err == nil || !strings.Contains(err.Error(), PassphraseEnv) {
		t.Errorf("restore without the passphrase: %v", err)
	}
	if _, _, err := RestoreS3(ctx, opt.Client, opt.Prefix, "", dest, "wrong", false); !errors.Is(err, ErrPassphrase) {
		t.Errorf("restore with a wrong passphrase: %v", err)
	}
	if _, err := os.Stat(dest); err == nil {
		t.Error("a refused restore made the directory")
	}
	m, _, err := RestoreS3(ctx, opt.Client, opt.Prefix, "", dest, opt.Passphrase, false)
	if err != nil || !m.Encrypted {
		t.Fatalf("restore: %v", err)
	}
	st, err := store.Open(store.Options{Dir: dest, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if got := flowBytes(t, st, base); got != 3000 {
		t.Errorf("restored flow bytes %d, want 3000", got)
	}
}

// Flow files moved to the archive directory stay out of a backup unless
// S3Options.Archive is given; with it they are sent (named again when
// they were sent from raw/ before), and a restore puts them in archive/
// of the data directory, where the store finds them.
func TestS3BackupArchive(t *testing.T) {
	dir, _ := dataDir(t)
	s, err := store.Open(store.Options{Dir: dir, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Truncate(time.Hour).Add(-6 * time.Hour)
	f := s3test.New()
	ctx := context.Background()
	opt := S3Options{Client: s3test.Client(t, f), Prefix: "site", Version: "9.9.9", Archive: true}
	if r, err := BackupS3(ctx, s, dir, opt); err != nil || r.Sent != 3 {
		t.Fatalf("first backup: %v, sent %d", err, r.Sent)
	}
	arch := filepath.Join(t.TempDir(), "archive-disk")
	s.SetArchive(arch)
	// a pass waits while the store summarises the files after its start
	for i := 0; ; i++ {
		if err := s.Retain(time.Now().UTC().AddDate(0, 0, 40)); err != nil {
			t.Fatal(err)
		}
		if moved, _ := filepath.Glob(filepath.Join(arch, "*", "*.parquet")); len(moved) == 3 {
			break
		}
		if i == 100 {
			t.Fatal("the flow files never reached the archive")
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(1100 * time.Millisecond)
	r, err := BackupS3(ctx, s, dir, opt)
	if err != nil || r.Manifest.Outside != 0 || len(r.Manifest.Raw) != 3 || r.Reused != 3 {
		t.Fatalf("backup with Archive: %v, outside %d, flow files %d, named again %d", err, r.Manifest.Outside, len(r.Manifest.Raw), r.Reused)
	}
	for _, e := range r.Manifest.Raw {
		if !strings.HasPrefix(e.Path, "archive/") {
			t.Errorf("archived file recorded as %s", e.Path)
		}
	}
	withArchive := r.Manifest.ID
	time.Sleep(1100 * time.Millisecond)
	o := opt
	o.Archive = false
	if r, err := BackupS3(ctx, s, dir, o); err != nil || r.Manifest.Outside != 3 || len(r.Manifest.Raw) != 0 {
		t.Fatalf("backup without Archive: %v, outside %d, flow files %d", err, r.Manifest.Outside, len(r.Manifest.Raw))
	}
	s.Close()
	os.RemoveAll(dir)
	os.RemoveAll(arch) // the archive disk is lost too

	dest := filepath.Join(t.TempDir(), "restored")
	if _, _, err := RestoreS3(ctx, opt.Client, opt.Prefix, withArchive, dest, "", false); err != nil {
		t.Fatal(err)
	}
	got, _ := filepath.Glob(filepath.Join(dest, "archive", "*", "*.parquet"))
	if len(got) != 3 {
		t.Fatalf("restored %d archived files, want 3", len(got))
	}
	st, err := store.Open(store.Options{Dir: dest, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if n := flowBytes(t, st, base); n != 3000 {
		t.Errorf("restored flow bytes %d, want 3000", n)
	}
}
