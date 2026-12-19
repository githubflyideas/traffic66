package backup

// Backups to S3, taken while traffic66 runs.
//
// Under the prefix the bucket holds:
//
//	backups/<id>.json      one per backup, written last: what makes it up
//	db/<id>.tar.gz         the database at one moment and the small files,
//	                       in the format of Create (without the flow detail)
//	raw/<day>/<name>.<v>.parquet
//	                       the flow files, each sent once: a file unchanged
//	                       since the backup before is named again, not sent
//	encryption.json        with a passphrase: how its key is made (s3crypt.go);
//	                       the objects above are then encrypted, the
//	                       manifests are not
//
// A flow file that was rewritten (trimmed by a cleanup) gets a new <v>, so
// an object is never overwritten and every backup kept stays whole. Old
// backups go only when a number to keep is given; then their manifests go
// first, and an object no backup kept names goes after.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/diskfree"
	"github.com/githubflyideas/traffic66/internal/s3"
	"github.com/githubflyideas/traffic66/internal/store"
)

const s3FormatNo = 1

// S3Options are the choices of BackupS3.
type S3Options struct {
	Client *s3.Client
	Prefix string // the keys start with it, a folder of the bucket
	// Keep is how many backups to keep; older ones are deleted after a
	// backup succeeds. 0 deletes nothing.
	Keep    int
	Version string
	// KeepFree is the free space the disk guard keeps on the data disk.
	// The copy of the database is not started when it would take the
	// disk below that, where the guard would remove flow files for it.
	KeepFree uint64
	// Installation is this installation's number. A folder whose latest
	// backup is another installation's is refused: keeping a number of
	// backups there would delete the other's.
	Installation string
	// Passphrase encrypts every object on this machine before it is sent.
	// Empty sends them as they are, and is refused in a folder whose
	// backups are encrypted.
	Passphrase string
	// Archive sends the flow files in the archive directory too, as
	// archive/<day>/<file>; a restore puts them in the folder archive of
	// the data directory. Without it they stay out of the backup.
	Archive bool
}

// S3File is one object of a backup.
type S3File struct {
	Path   string `json:"path,omitempty"` // in the data directory, with forward slashes
	Key    string `json:"key"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
	MTime  int64  `json:"mtime,omitempty"` // UnixNano: an unchanged file is known without reading it
	// Encrypted: the object is sealed with the folder's key. Size and
	// SHA256 are of the file itself, checked after it is opened.
	Encrypted bool `json:"encrypted,omitempty"`
}

// S3Manifest describes one backup.
type S3Manifest struct {
	Format  int       `json:"format"`
	ID      string    `json:"id"`
	Created time.Time `json:"created"`
	Version string    `json:"version"`
	// Installation is the number of the installation that made it.
	Installation string   `json:"installation,omitempty"`
	DB           S3File   `json:"db"`
	Raw          []S3File `json:"raw"`
	// Missing are flow files the database named that were gone before
	// they could be copied (removed to free disk space meanwhile).
	Missing []string `json:"missing,omitempty"`
	// Outside counts flow files in the archive directory that the backup
	// left where they are (S3Options.Archive was not given).
	Outside int `json:"outside,omitempty"`
	// Encrypted: the backup's objects are encrypted with a passphrase.
	Encrypted bool `json:"encrypted,omitempty"`
}

// Bytes is the size of the backup's objects.
func (m S3Manifest) Bytes() int64 {
	n := m.DB.Size
	for _, f := range m.Raw {
		n += f.Size
	}
	return n
}

// S3Report says what one backup did.
type S3Report struct {
	Manifest      S3Manifest
	Sent, Reused  int   // flow files sent, and named again from the backup before
	SentBytes     int64 // including the database
	ReusedBytes   int64
	Pruned        []string // ids of the backups deleted
	PrunedObjects int      // objects deleted with them
}

func keyPrefix(p string) string {
	p = strings.Trim(p, "/")
	if p == "" {
		return ""
	}
	return p + "/"
}

// BackupS3 backs up the data directory dir of the open store st to S3
// while traffic66 keeps running.
func BackupS3(ctx context.Context, st *store.Store, dir string, opt S3Options) (rep S3Report, err error) {
	c, pre := opt.Client, keyPrefix(opt.Prefix)
	dir, err = filepath.Abs(dir)
	if err != nil {
		return rep, err
	}
	// the backup before: S3 is reached before anything is copied
	ids, err := listS3(ctx, c, pre)
	if err != nil {
		return rep, fmt.Errorf("cannot list the backups in the bucket: %w", err)
	}
	seal, err := folderSealer(ctx, c, pre, opt.Passphrase, true)
	if err != nil {
		return rep, err
	}
	known := map[string]S3File{}
	for i := len(ids) - 1; i >= 0; i-- {
		if prev, err := loadS3(ctx, c, pre, ids[i]); err == nil {
			if prev.Installation != "" && opt.Installation != "" && prev.Installation != opt.Installation {
				return rep, fmt.Errorf("the folder %q of the bucket holds the backups of another installation (%s); give this one a folder of its own with -s3-prefix",
					strings.TrimSuffix(pre, "/"), short(prev.Installation))
			}
			for _, f := range prev.Raw {
				known[f.Path] = f
			}
			break
		}
	}
	// the copy of the database is written on the data disk first
	tmp := st.SnapshotDir()
	if need, free := uint64(st.DatabaseSize()), diskfree.Free(tmp); free != 0 && need+opt.KeepFree > free {
		if opt.KeepFree > 0 {
			return rep, fmt.Errorf("the copy of the database needs about %d MB on the data disk on top of the %d MB the disk guard keeps free, and %d MB are free",
				need>>20, opt.KeepFree>>20, free>>20)
		}
		return rep, fmt.Errorf("the copy of the database needs about %d MB on the data disk and %d MB are free", need>>20, free>>20)
	}
	work, err := os.MkdirTemp(tmp, "s3backup-")
	if err != nil {
		return rep, err
	}
	defer os.RemoveAll(work)
	release := st.HoldExpiry()
	defer release()
	snap := filepath.Join(work, "traffic66.duckdb")
	files, err := st.Snapshot(ctx, snap)
	if err != nil {
		return rep, err
	}
	now := time.Now().UTC()
	m := S3Manifest{Format: s3FormatNo, ID: now.Format("20060102T150405Z"), Created: now.Truncate(time.Second), Version: opt.Version,
		Installation: opt.Installation, Encrypted: seal != nil}
	raw := filepath.Join(dir, "raw") + string(filepath.Separator)
	arch := ""
	if a := st.ArchiveDir(); opt.Archive && a != "" {
		arch = filepath.Clean(a) + string(filepath.Separator)
	}
	for _, f := range files {
		var rel string
		prev := S3File{}
		switch {
		case strings.HasPrefix(f.Path, raw):
			rel, _ = filepath.Rel(dir, f.Path)
			rel = filepath.ToSlash(rel)
			prev = known[rel]
		case arch != "" && strings.HasPrefix(f.Path, arch):
			// the archive keeps the day folder of a flow file
			rest := filepath.Base(filepath.Dir(f.Path)) + "/" + filepath.Base(f.Path)
			rel = "archive/" + rest
			if prev = known[rel]; prev.Key == "" {
				prev = known["raw/"+rest] // moved there since: sent before
			}
		default:
			m.Outside++
			continue
		}
		e, sent, err := putRaw(ctx, c, seal, pre, f.Path, rel, prev)
		if errors.Is(err, fs.ErrNotExist) {
			m.Missing = append(m.Missing, rel)
			continue
		}
		if err != nil {
			return rep, fmt.Errorf("%s: %w", rel, err)
		}
		m.Raw = append(m.Raw, e)
		if sent {
			rep.Sent++
			rep.SentBytes += e.Size
		} else {
			rep.Reused++
			rep.ReusedBytes += e.Size
		}
	}
	release() // the flow files are copied; retention may go on
	m.DB, err = putDB(ctx, c, seal, pre+"db/"+m.ID+".tar.gz", dir, snap, opt.Version)
	if err != nil {
		return rep, fmt.Errorf("the database: %w", err)
	}
	rep.SentBytes += m.DB.Size
	os.Remove(snap) // the disk space back before the manifest goes
	mb, _ := json.MarshalIndent(m, "", "  ")
	if err := c.Put(ctx, pre+"backups/"+m.ID+".json", strings.NewReader(string(mb))); err != nil {
		return rep, fmt.Errorf("the manifest: %w", err)
	}
	rep.Manifest = m
	if opt.Keep > 0 {
		rep.Pruned, rep.PrunedObjects, err = pruneS3(ctx, c, pre, opt.Keep)
		if err != nil {
			return rep, fmt.Errorf("the backup is complete, but deleting old ones failed: %w", err)
		}
	}
	return rep, nil
}

// short is the start of an installation number, enough to tell two apart.
func short(id string) string {
	if len(id) > 8 {
		return id[:8]
	}
	return id
}

// counter hashes and counts what goes through it.
type counter struct {
	h hash.Hash
	n int64
}

func newCounter() *counter { return &counter{h: sha256.New()} }

func (c *counter) Write(p []byte) (int, error) {
	c.h.Write(p)
	c.n += int64(len(p))
	return len(p), nil
}

func (c *counter) sum() string { return hex.EncodeToString(c.h.Sum(nil)) }

// putRaw sends one flow file unless prev, from the backup before, is the
// same file unchanged; sent says which.
func putRaw(ctx context.Context, c *s3.Client, seal *sealer, pre, path, rel string, prev S3File) (S3File, bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return S3File{}, false, err
	}
	defer f.Close()
	fi, err := f.Stat() // the file as opened: a rewrite meanwhile replaces another
	if err != nil {
		return S3File{}, false, err
	}
	e := S3File{Path: rel, Size: fi.Size(), MTime: fi.ModTime().UnixNano(), Encrypted: seal != nil}
	if prev.Key != "" && prev.Size == e.Size && prev.MTime == e.MTime && prev.Encrypted == e.Encrypted {
		prev.Path = rel
		return prev, false, nil
	}
	day, name := filepath.Base(filepath.Dir(path)), filepath.Base(path)
	stem := strings.TrimSuffix(name, filepath.Ext(name))
	e.Key = pre + strings.SplitN(rel, "/", 2)[0] + "/" + day + "/" + stem + "." + strconv.FormatInt(e.MTime, 36) + filepath.Ext(name)
	if seal != nil { // never the key of a plain object of the same file
		e.Key += ".enc"
	}
	cnt := newCounter()
	body := seal.wrap(io.TeeReader(io.LimitReader(f, e.Size), cnt))
	defer body.Close() // a failed upload does not leave the sealer waiting
	if err := c.Put(ctx, e.Key, body); err != nil {
		return S3File{}, false, err
	}
	if cnt.n != e.Size {
		return S3File{}, false, fmt.Errorf("read %d bytes of %d", cnt.n, e.Size)
	}
	e.SHA256 = cnt.sum()
	return e, true, nil
}

// putDB sends the snapshot of the database with the small files of dir, as
// one .tar.gz made while it is sent: nothing but the copy of the database
// is written to disk.
func putDB(ctx context.Context, c *s3.Client, seal *sealer, key, dir, snap, version string) (S3File, error) {
	pr, pw := io.Pipe()
	go func() {
		_, err := writeArchive(pw, dir, archiveOptions{NoRaw: true, Version: version, Live: true, Database: snap})
		pw.CloseWithError(err)
	}()
	cnt := newCounter()
	if seal != nil {
		key += ".enc"
	}
	body := seal.wrap(io.TeeReader(pr, cnt))
	defer body.Close()
	err := c.Put(ctx, key, body)
	pr.CloseWithError(errors.New("the upload stopped")) // ends the writer if the upload did
	if err != nil {
		return S3File{}, err
	}
	return S3File{Key: key, Size: cnt.n, SHA256: cnt.sum(), Encrypted: seal != nil}, nil
}

// listS3 returns the ids of the backups under pre, oldest first.
func listS3(ctx context.Context, c *s3.Client, pre string) ([]string, error) {
	objs, err := c.List(ctx, pre+"backups/")
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, o := range objs {
		name := strings.TrimPrefix(o.Key, pre+"backups/")
		if id, ok := strings.CutSuffix(name, ".json"); ok && !strings.Contains(id, "/") {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func loadS3(ctx context.Context, c *s3.Client, pre, id string) (S3Manifest, error) {
	var m S3Manifest
	rc, err := c.Get(ctx, pre+"backups/"+id+".json")
	if err != nil {
		return m, err
	}
	defer rc.Close()
	if err := json.NewDecoder(io.LimitReader(rc, 256<<20)).Decode(&m); err != nil {
		return m, fmt.Errorf("the manifest of %s cannot be read: %w", id, err)
	}
	if m.Format != s3FormatNo {
		return m, fmt.Errorf("the backup %s is of format %d; this traffic66 reads format %d", id, m.Format, s3FormatNo)
	}
	return m, nil
}

// LatestS3 is when the newest backup under prefix was taken, as its id
// says; zero when there is none.
func LatestS3(ctx context.Context, c *s3.Client, prefix string) (time.Time, error) {
	ids, err := listS3(ctx, c, keyPrefix(prefix))
	if err != nil {
		return time.Time{}, err
	}
	for i := len(ids) - 1; i >= 0; i-- {
		if t, err := time.Parse("20060102T150405Z", ids[i]); err == nil {
			return t, nil
		}
	}
	return time.Time{}, nil
}

// ListS3 returns the backups under prefix, oldest first.
func ListS3(ctx context.Context, c *s3.Client, prefix string) ([]S3Manifest, error) {
	pre := keyPrefix(prefix)
	ids, err := listS3(ctx, c, pre)
	if err != nil {
		return nil, err
	}
	var out []S3Manifest
	for _, id := range ids {
		m, err := loadS3(ctx, c, pre, id)
		if err != nil {
			return out, err
		}
		out = append(out, m)
	}
	return out, nil
}

// pruneS3 keeps the newest keep backups: the manifests of the others go
// first, then every object under db/, raw/ and archive/ that no backup kept names,
// leftovers of an upload that stopped half-way among them.
func pruneS3(ctx context.Context, c *s3.Client, pre string, keep int) (removed []string, objects int, err error) {
	ids, err := listS3(ctx, c, pre)
	if err != nil {
		return nil, 0, err
	}
	if len(ids) <= keep {
		keep = len(ids)
	}
	used := map[string]bool{}
	for _, id := range ids[len(ids)-keep:] {
		// a backup kept that cannot be read could name anything: delete nothing
		m, err := loadS3(ctx, c, pre, id)
		if err != nil {
			return nil, 0, err
		}
		used[m.DB.Key] = true
		for _, f := range m.Raw {
			used[f.Key] = true
		}
	}
	for _, id := range ids[:len(ids)-keep] {
		if err := c.Delete(ctx, pre+"backups/"+id+".json"); err != nil {
			return removed, objects, err
		}
		removed = append(removed, id)
	}
	for _, folder := range []string{"db/", "raw/", "archive/"} {
		objs, err := c.List(ctx, pre+folder)
		if err != nil {
			return removed, objects, err
		}
		for _, o := range objs {
			if used[o.Key] {
				continue
			}
			if err := c.Delete(ctx, o.Key); err != nil {
				return removed, objects, err
			}
			objects++
		}
	}
	return removed, objects, nil
}

// RestoreS3 restores the backup id (the newest when empty) into dest, as
// Restore does: everything is checked against its checksum before it is
// moved into place.
//
// An encrypted backup needs the passphrase it was made with.
func RestoreS3(ctx context.Context, c *s3.Client, prefix, id, dest, passphrase string, force bool) (m S3Manifest, aside string, err error) {
	pre := keyPrefix(prefix)
	if id == "" {
		ids, err := listS3(ctx, c, pre)
		if err != nil {
			return m, "", err
		}
		if len(ids) == 0 {
			return m, "", fmt.Errorf("no backups under %q in the bucket", pre)
		}
		id = ids[len(ids)-1]
	}
	if m, err = loadS3(ctx, c, pre, id); err != nil {
		return m, "", err
	}
	var seal *sealer
	if m.Encrypted || m.DB.Encrypted {
		if passphrase == "" {
			return m, "", fmt.Errorf("the backup %s is encrypted: give its passphrase in %s", m.ID, PassphraseEnv)
		}
		if seal, err = folderSealer(ctx, c, pre, passphrase, false); err != nil {
			return m, "", err
		}
		if seal == nil {
			return m, "", fmt.Errorf("the backup %s is encrypted, but the folder has no %s", m.ID, cryptFile)
		}
	}
	aside, err = restoreWith(dest, force, func(stage string) error {
		if err := getDB(ctx, c, seal, m.DB, stage); err != nil {
			return fmt.Errorf("the database: %w", err)
		}
		for _, f := range m.Raw {
			if err := getRaw(ctx, c, seal, f, stage); err != nil {
				return fmt.Errorf("%s: %w", f.Path, err)
			}
		}
		return nil
	})
	return m, aside, err
}

func getDB(ctx context.Context, c *s3.Client, seal *sealer, f S3File, stage string) error {
	rc, err := c.Get(ctx, f.Key)
	if err != nil {
		return err
	}
	defer rc.Close()
	r, err := seal.unwrap(rc, f)
	if err != nil {
		return fmt.Errorf("%s: %w", f.Key, err)
	}
	defer r.Close()
	cnt := newCounter()
	if _, err := readFrom(io.TeeReader(r, cnt), strings.TrimSuffix(filepath.Base(f.Key), ".enc"), stage); err != nil {
		return err
	}
	if _, err := io.Copy(cnt, r); err != nil { // anything after the end of the stream counts too
		return fmt.Errorf("%s: %w", f.Key, err)
	}
	if cnt.n != f.Size || cnt.sum() != f.SHA256 {
		return fmt.Errorf("%s does not match its checksum", f.Key)
	}
	return nil
}

func getRaw(ctx context.Context, c *s3.Client, seal *sealer, f S3File, stage string) error {
	name, ok := safeName(f.Path)
	if !ok || !(strings.HasPrefix(name, "raw/") || strings.HasPrefix(name, "archive/")) {
		return fmt.Errorf("the path %q is not allowed", f.Path)
	}
	p := filepath.Join(stage, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	out, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	rc, err := c.Get(ctx, f.Key)
	if err != nil {
		out.Close()
		return err
	}
	defer rc.Close()
	r, err := seal.unwrap(rc, f)
	if err != nil {
		out.Close()
		return fmt.Errorf("%s: %w", f.Key, err)
	}
	defer r.Close()
	cnt := newCounter()
	_, err = io.Copy(io.MultiWriter(out, cnt), r)
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if cnt.n != f.Size || cnt.sum() != f.SHA256 {
		return fmt.Errorf("%s does not match its checksum", f.Key)
	}
	if f.MTime != 0 {
		t := time.Unix(0, f.MTime)
		os.Chtimes(p, t, t)
	}
	return nil
}
