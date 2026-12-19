package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/s3/s3test"
	"github.com/githubflyideas/traffic66/internal/store"
)

func objectsUnder(f *s3test.Fake, prefix string) (n int) {
	for k := range f.Objs {
		if strings.HasPrefix(k, prefix) {
			n++
		}
	}
	return
}

// A backup taken while the store is open sends every flow file once; the
// next sends only what is new; keeping two deletes the oldest backup and
// nothing a kept one needs; and a restore into a fresh directory, with the
// original gone, holds every flow record, those not yet sealed included.
func TestS3BackupWhileRunning(t *testing.T) {
	dir, _ := dataDir(t)
	s, err := store.Open(store.Options{Dir: dir, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	base := time.Now().UTC().Truncate(time.Hour).Add(-6 * time.Hour)
	row := func(ts time.Time) []store.Row {
		return []store.Row{{TS: ts, Src: "10.0.0.2", Dst: "198.51.100.2", Client: "10.0.0.2", Server: "198.51.100.2",
			Bytes: 500, Wire: 500, Pkts: 1, Flows: 1, Exporter: "10.0.0.9", Dir: store.DirOutbound}}
	}
	// a record not sealed yet: it is only in the database
	if err := s.AppendRows(row(time.Now().UTC().Add(-time.Minute))); err != nil {
		t.Fatal(err)
	}
	f := s3test.New()
	opt := S3Options{Client: s3test.Client(t, f), Prefix: "/site-a/", Version: "9.9.9"}
	ctx := context.Background()

	r1, err := BackupS3(ctx, s, dir, opt)
	if err != nil {
		t.Fatal(err)
	}
	if r1.Sent != 3 || r1.Reused != 0 || len(r1.Manifest.Raw) != 3 || r1.Manifest.DB.Size == 0 {
		t.Fatalf("first backup: %+v", r1)
	}
	if _, ok := f.Objs["site-a/backups/"+r1.Manifest.ID+".json"]; !ok {
		t.Fatal("no manifest under the prefix")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "tmp", "s3backup-*")); len(left) != 0 {
		t.Errorf("the copy of the database was left in tmp: %v", left)
	}

	// a new hour is sealed, and one file is rewritten (as a cleanup does)
	ts := base.Add(3 * time.Hour)
	if err := s.AppendRows(row(ts.Add(time.Minute))); err != nil {
		t.Fatal(err)
	}
	if err := s.Seal(ts.Add(time.Hour + 10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(filepath.Join(dir, filepath.FromSlash(r1.Manifest.Raw[0].Path)), later, later); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond) // backups are named by the second
	r2, err := BackupS3(ctx, s, dir, opt)
	if err != nil {
		t.Fatal(err)
	}
	if r2.Sent != 2 || r2.Reused != 2 {
		t.Fatalf("second backup sent %d and named again %d flow files, want 2 and 2", r2.Sent, r2.Reused)
	}
	if objectsUnder(f, "site-a/raw/") != 5 {
		t.Errorf("%d flow objects, want 5 (four files, one of them twice)", objectsUnder(f, "site-a/raw/"))
	}

	time.Sleep(1100 * time.Millisecond)
	opt.Keep = 2
	r3, err := BackupS3(ctx, s, dir, opt)
	if err != nil {
		t.Fatal(err)
	}
	if len(r3.Pruned) != 1 || r3.Pruned[0] != r1.Manifest.ID {
		t.Errorf("pruned %v, want the first backup", r3.Pruned)
	}
	// the first backup's database and the old version of the rewritten file
	if r3.PrunedObjects != 2 || objectsUnder(f, "site-a/raw/") != 4 || objectsUnder(f, "site-a/db/") != 2 || objectsUnder(f, "site-a/backups/") != 2 {
		t.Errorf("after keeping two: %d objects deleted, %d flow objects, %d databases, %d manifests", r3.PrunedObjects,
			objectsUnder(f, "site-a/raw/"), objectsUnder(f, "site-a/db/"), objectsUnder(f, "site-a/backups/"))
	}
	list, err := ListS3(ctx, opt.Client, opt.Prefix)
	if err != nil || len(list) != 2 || list[1].ID != r3.Manifest.ID {
		t.Fatalf("list: %v %v", list, err)
	}
	s.Close()

	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "restored")
	m, aside, err := RestoreS3(ctx, opt.Client, opt.Prefix, "", dest, "", false)
	if err != nil || aside != "" || m.ID != r3.Manifest.ID {
		t.Fatalf("restore: %v %q %s", err, aside, m.ID)
	}
	if _, err := os.Stat(filepath.Join(dest, "password")); err != nil {
		t.Error("the small files were not restored")
	}
	r, err := store.Open(store.Options{Dir: dest, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	if got := flowBytes(t, r, base); got != 3000+500+500 {
		t.Errorf("restored flow bytes %d, want 4000 (three sealed hours, a fourth, and a record not sealed)", got)
	}
}

// A backup whose objects were changed in the bucket is refused, and
// nothing is put into the directory.
func TestS3RestoreRefusesDamage(t *testing.T) {
	dir, _ := dataDir(t)
	s, err := store.Open(store.Options{Dir: dir, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	f := s3test.New()
	opt := S3Options{Client: s3test.Client(t, f), Version: "9.9.9"}
	r, err := BackupS3(context.Background(), s, dir, opt)
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{r.Manifest.Raw[1].Key, r.Manifest.DB.Key} {
		good := f.Objs[key]
		bad := append([]byte(nil), good...)
		bad[len(bad)/2] ^= 1
		f.Objs[key] = bad
		dest := filepath.Join(t.TempDir(), "restored")
		if _, _, err := RestoreS3(context.Background(), opt.Client, "", "", dest, "", false); err == nil {
			t.Errorf("a changed %s was restored", key)
		}
		if _, err := os.Stat(dest); !os.IsNotExist(err) {
			t.Errorf("a refused restore left %s", dest)
		}
		f.Objs[key] = good
	}
}

// A backup that would take the disk below the guard's floor is not
// started; one into a folder another installation backs up to is refused.
func TestS3BackupRefusals(t *testing.T) {
	dir, _ := dataDir(t)
	s, err := store.Open(store.Options{Dir: dir, Threads: 1, RawDays: 30, RollupDays: 400})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	f := s3test.New()
	ctx := context.Background()
	opt := S3Options{Client: s3test.Client(t, f), Version: "9.9.9", Installation: "aaaaaaaaaaaa", KeepFree: 1 << 62}
	if _, err := BackupS3(ctx, s, dir, opt); err == nil || !strings.Contains(err.Error(), "disk guard") {
		t.Fatalf("below the floor: %v", err)
	}
	if len(f.Objs) != 0 {
		t.Fatalf("%d objects sent", len(f.Objs))
	}
	opt.KeepFree = 0
	r, err := BackupS3(ctx, s, dir, opt)
	if err != nil {
		t.Fatal(err)
	}
	if r.Manifest.Installation != "aaaaaaaaaaaa" {
		t.Errorf("manifest installation %q", r.Manifest.Installation)
	}
	if at, err := LatestS3(ctx, opt.Client, ""); err != nil || !at.Equal(r.Manifest.Created) {
		t.Errorf("latest %v (%v), want %v", at, err, r.Manifest.Created)
	}
	n := len(f.Objs)
	other := opt
	other.Installation, other.Keep = "bbbbbbbbbbbb", 1
	if _, err := BackupS3(ctx, s, dir, other); err == nil || !strings.Contains(err.Error(), "aaaaaaaa") {
		t.Fatalf("another installation's folder: %v", err)
	}
	if len(f.Objs) != n {
		t.Errorf("objects %d, want %d: the refused backup changed the folder", len(f.Objs), n)
	}
}
