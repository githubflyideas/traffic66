package backup

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/s3/s3test"
)

// Pruning deletes archive/ objects no kept backup names, as it does
// db/ and raw/.
func TestPruneS3DeletesExpiredArchive(t *testing.T) {
	f := s3test.New()
	c := s3test.Client(t, f)
	mk := func(id string, keys ...string) {
		m := S3Manifest{Format: 1, ID: id, DB: S3File{Key: "db/" + id + ".tar.gz"}}
		for _, k := range keys {
			m.Raw = append(m.Raw, S3File{Key: k})
		}
		b, _ := json.Marshal(m)
		f.Objs["backups/"+id+".json"] = b
		f.Objs[m.DB.Key] = []byte("x")
		for _, k := range keys {
			f.Objs[k] = []byte("x")
		}
	}
	mk("20260101T000000Z", "archive/2026-01-01/old.parquet", "raw/2026-01-01/old.parquet")
	mk("20260102T000000Z", "archive/2026-01-02/new.parquet")
	if _, _, err := pruneS3(context.Background(), c, "", 1); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.Objs["archive/2026-01-01/old.parquet"]; ok {
		t.Error("expired archive object still in bucket")
	}
	if _, ok := f.Objs["archive/2026-01-02/new.parquet"]; !ok {
		t.Error("kept archive object was deleted")
	}
}

// A sealer refuses a plain object: neither is ever written.
func TestUnwrapRefusesPlainWithSealer(t *testing.T) {
	s := &sealer{key: make([]byte, 32)}
	if _, err := s.unwrap(strings.NewReader("plain"), S3File{Encrypted: false}); err == nil {
		t.Error("plain object accepted while holding a sealer")
	}
}

// Key derivation parameters that would allocate far beyond the folder's
// own are refused before any work is done.
func TestDeriveKeyRefusesOversizedParams(t *testing.T) {
	salt := "00112233445566778899aabbccddeeff"
	for _, p := range []cryptParams{
		{KDF: "scrypt", N: 1 << 18, R: 8, P: 1, Salt: salt},
		{KDF: "scrypt", N: 1 << 20, R: 32, P: 1, Salt: salt},
	} {
		if _, err := deriveKey("pass", p); err == nil {
			t.Fatalf("n=%d r=%d accepted", p.N, p.R)
		}
	}
	// the parameters traffic66 writes itself still derive
	p := cryptParams{KDF: "scrypt", N: 1 << 16, R: 8, P: 1, Salt: salt}
	if _, err := deriveKey("pass", p); err != nil {
		t.Errorf("own parameters refused: %v", err)
	}
}

// Closing a sealed reader given up on ends the writer behind it.
func TestSealedReaderCloseEndsWriter(t *testing.T) {
	s := &sealer{key: make([]byte, 32)}
	big := bytes.Repeat([]byte("x"), 4<<20)
	before := runtime.NumGoroutine()
	for i := 0; i < 5; i++ {
		r := s.wrap(bytes.NewReader(big))
		buf := make([]byte, 1024)
		r.Read(buf) // then give up, as a failed upload does
		r.Close()
	}
	sealed, err := io.ReadAll(s.seal(bytes.NewReader(big)))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 5; i++ {
		r, err := s.open(bytes.NewReader(sealed))
		if err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 1024)
		r.Read(buf)
		r.Close()
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= before+1 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("goroutines before %d, now %d", before, runtime.NumGoroutine())
}
