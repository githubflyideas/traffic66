// Package backup makes and restores snapshots of a traffic66 data
// directory: one .tar.gz holding the files and a manifest with the SHA-256
// of every one of them, so a snapshot that was damaged on the way or on the
// shelf is found out before anything is restored from it.
//
// A snapshot is taken with traffic66 stopped: the database is one file that
// is only consistent when nobody is writing to it, and the flow files it
// refers to are copied beside it.
package backup

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

const (
	manifestName = "MANIFEST.json"
	formatNo     = 1
)

// Entry is one file of a snapshot.
type Entry struct {
	Path   string `json:"path"` // relative, with forward slashes
	Size   int64  `json:"size"`
	Mode   uint32 `json:"mode"`
	SHA256 string `json:"sha256"`
}

// Manifest describes a snapshot.
type Manifest struct {
	Format  int       `json:"format"`
	Created time.Time `json:"created"`
	Version string    `json:"version"` // the traffic66 that made it
	NoRaw   bool      `json:"no_raw,omitempty"`
	Files   []Entry   `json:"files"`
}

// Bytes is the total size of the files.
func (m Manifest) Bytes() (n int64) {
	for _, f := range m.Files {
		n += f.Size
	}
	return
}

// Options are the choices of Create.
type Options struct {
	Dir     string // the data directory
	Out     string // the snapshot file to write
	NoRaw   bool   // leave out the flow detail (raw/); the summaries, and so the figures of past periods, stay in the database
	Version string
}

// skipped says what a snapshot leaves out: scratch space, the offline
// analysis (made again from its capture files), lock files and what is not
// a plain file.
func skipped(rel string, d fs.DirEntry, noRaw bool) bool {
	top := rel
	if i := strings.IndexByte(rel, '/'); i >= 0 {
		top = rel[:i]
	}
	switch top {
	case "tmp", "sandbox", "sandbox-sample":
		return true
	case "raw":
		if noRaw {
			return true
		}
	}
	name := d.Name()
	return strings.HasSuffix(name, ".lock") || strings.HasSuffix(name, ".tmp") || strings.HasSuffix(name, ".wal")
}

// Create writes a snapshot of opt.Dir to opt.Out and checks it by reading
// it back. The data directory must not be in use.
func Create(opt Options) (Manifest, error) {
	var m Manifest
	dir, err := filepath.Abs(opt.Dir)
	if err != nil {
		return m, err
	}
	if _, err := os.Stat(filepath.Join(dir, "traffic66.duckdb")); err != nil {
		return m, fmt.Errorf("%s holds no traffic66 database; give the data directory with -data", dir)
	}
	out, err := filepath.Abs(opt.Out)
	if err != nil {
		return m, err
	}
	if rel, err := filepath.Rel(dir, out); err == nil && !strings.HasPrefix(rel, "..") {
		return m, fmt.Errorf("the snapshot would be written inside the data directory it copies; choose another place with -out")
	}
	if err := store.Checkpoint(dir); err != nil {
		if errors.Is(err, store.ErrInUse) {
			return m, fmt.Errorf("traffic66 is running on %s; stop it first (a copy of a database in use is not a snapshot)", dir)
		}
		return m, err
	}
	part := out + ".part"
	f, err := os.OpenFile(part, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return m, err
	}
	fail := func(err error) (Manifest, error) {
		f.Close()
		os.Remove(part)
		return Manifest{}, err
	}
	m, err = writeArchive(f, dir, archiveOptions{NoRaw: opt.NoRaw, Version: opt.Version})
	if err != nil {
		return fail(err)
	}
	if err := f.Sync(); err != nil {
		return fail(err)
	}
	if err := f.Close(); err != nil {
		os.Remove(part)
		return Manifest{}, err
	}
	// read it back: a snapshot nobody has read is a hope
	if _, err := Verify(part); err != nil {
		os.Remove(part)
		return Manifest{}, fmt.Errorf("the snapshot did not read back correctly: %w", err)
	}
	if err := os.Rename(part, out); err != nil {
		os.Remove(part)
		return Manifest{}, err
	}
	return m, nil
}

// archiveOptions are the choices of writeArchive.
type archiveOptions struct {
	NoRaw   bool
	Version string
	// Live reads a data directory traffic66 is writing to: a file that
	// goes while the directory is read is left out, and a file that grows
	// is copied as far as it reached when it was opened (the logs are only
	// ever appended to).
	Live bool
	// Database, when set, is copied as traffic66.duckdb in place of the
	// data directory's own: a snapshot taken while traffic66 runs.
	Database string
}

// writeArchive writes the snapshot of dir to w: a .tar.gz of its files
// and, last, the manifest with their checksums.
func writeArchive(w io.Writer, dir string, opt archiveOptions) (Manifest, error) {
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	m := Manifest{Format: formatNo, Created: time.Now().UTC().Truncate(time.Second), Version: opt.Version, NoRaw: opt.NoRaw}
	if opt.Database != "" {
		e, err := addFile(tw, opt.Database, "traffic66.duckdb", false)
		if err != nil {
			return Manifest{}, err
		}
		m.Files = append(m.Files, e)
	}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if opt.Live && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if skipped(rel, d, opt.NoRaw) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() { // links and the like are not followed
			return nil
		}
		if opt.Database != "" && rel == "traffic66.duckdb" {
			return nil
		}
		e, err := addFile(tw, p, rel, opt.Live)
		if opt.Live && errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		m.Files = append(m.Files, e)
		return nil
	})
	if err != nil {
		return Manifest{}, err
	}
	sort.Slice(m.Files, func(i, j int) bool { return m.Files[i].Path < m.Files[j].Path })
	mb, _ := json.MarshalIndent(m, "", "  ")
	if err := tw.WriteHeader(&tar.Header{Name: manifestName, Mode: 0o600, Size: int64(len(mb)), ModTime: m.Created, Typeflag: tar.TypeReg}); err != nil {
		return Manifest{}, err
	}
	if _, err := tw.Write(mb); err != nil {
		return Manifest{}, err
	}
	if err := tw.Close(); err != nil {
		return Manifest{}, err
	}
	if err := gz.Close(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func addFile(tw *tar.Writer, p, rel string, live bool) (Entry, error) {
	src, err := os.Open(p)
	if err != nil {
		return Entry{}, err
	}
	defer src.Close()
	fi, err := src.Stat()
	if err != nil {
		return Entry{}, err
	}
	if err := tw.WriteHeader(&tar.Header{Name: rel, Mode: int64(fi.Mode().Perm()), Size: fi.Size(), ModTime: fi.ModTime(), Typeflag: tar.TypeReg}); err != nil {
		return Entry{}, err
	}
	h := sha256.New()
	var from io.Reader = src
	if live {
		from = io.LimitReader(src, fi.Size())
	}
	n, err := io.Copy(io.MultiWriter(tw, h), from)
	if err != nil {
		return Entry{}, err
	}
	if n != fi.Size() { // the file changed while it was read
		if live {
			return Entry{}, fmt.Errorf("%s got shorter while it was being copied", rel)
		}
		return Entry{}, fmt.Errorf("%s changed while it was being copied; is traffic66 still running?", rel)
	}
	return Entry{Path: rel, Size: n, Mode: uint32(fi.Mode().Perm()), SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

// safeName accepts a relative path inside the directory and nothing else.
func safeName(n string) (string, bool) {
	if n == "" || strings.Contains(n, "\\") || strings.HasPrefix(n, "/") {
		return "", false
	}
	c := path.Clean(n)
	if c == "." || c == ".." || strings.HasPrefix(c, "../") || c != n {
		return "", false
	}
	return c, true
}

// read goes through a snapshot once. With stage set, the files are written
// under it as they are read; every file is hashed against the manifest, which
// is the last entry, and any difference is an error.
func read(archive, stage string) (Manifest, error) {
	f, err := os.Open(archive)
	if err != nil {
		return Manifest{}, err
	}
	defer f.Close()
	return readFrom(f, filepath.Base(archive), stage)
}

// readFrom is read on a stream; name names it in errors.
func readFrom(r io.Reader, name, stage string) (Manifest, error) {
	var m Manifest
	gz, err := gzip.NewReader(r)
	if err != nil {
		return m, fmt.Errorf("%s is not a traffic66 snapshot: %w", name, err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	seen := map[string]Entry{}
	haveManifest := false
	for {
		hd, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return m, fmt.Errorf("the snapshot is damaged: %w", err)
		}
		if hd.Typeflag != tar.TypeReg {
			return m, fmt.Errorf("the snapshot holds %q, which is not a plain file", hd.Name)
		}
		if hd.Name == manifestName {
			if err := json.NewDecoder(io.LimitReader(tr, 64<<20)).Decode(&m); err != nil {
				return m, fmt.Errorf("the manifest cannot be read: %w", err)
			}
			haveManifest = true
			continue
		}
		name, ok := safeName(hd.Name)
		if !ok {
			return m, fmt.Errorf("the snapshot holds the path %q, which is not allowed", hd.Name)
		}
		if _, dup := seen[name]; dup {
			return m, fmt.Errorf("the snapshot holds %q twice", name)
		}
		var dst io.Writer = io.Discard
		var out *os.File
		if stage != "" {
			p := filepath.Join(stage, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return m, err
			}
			out, err = os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, os.FileMode(hd.Mode)&0o777|0o600)
			if err != nil {
				return m, err
			}
			dst = out
		}
		h := sha256.New()
		n, err := io.Copy(io.MultiWriter(dst, h), tr)
		if out != nil {
			if cerr := out.Close(); err == nil {
				err = cerr
			}
		}
		if err != nil {
			return m, fmt.Errorf("the snapshot is damaged at %s: %w", name, err)
		}
		seen[name] = Entry{Path: name, Size: n, Mode: uint32(hd.Mode), SHA256: hex.EncodeToString(h.Sum(nil))}
	}
	// the tar ends at its end marker, before the gzip stream does: reading
	// on to the end is what checks the stream's own checksum and length,
	// so damage in the last bytes of the file is found too
	if _, err := io.Copy(io.Discard, gz); err != nil {
		return m, fmt.Errorf("the snapshot is damaged: %w", err)
	}
	if !haveManifest {
		return m, fmt.Errorf("the snapshot has no manifest; it is incomplete or not made by traffic66 backup")
	}
	if m.Format != formatNo {
		return m, fmt.Errorf("the snapshot is of format %d; this traffic66 reads format %d", m.Format, formatNo)
	}
	for _, e := range m.Files {
		got, ok := seen[e.Path]
		if !ok {
			return m, fmt.Errorf("the snapshot lacks %s", e.Path)
		}
		if got.Size != e.Size || got.SHA256 != e.SHA256 {
			return m, fmt.Errorf("%s does not match its checksum: the snapshot is damaged", e.Path)
		}
		delete(seen, e.Path)
	}
	for extra := range seen {
		return m, fmt.Errorf("the snapshot holds %s, which its manifest does not list", extra)
	}
	return m, nil
}

// Verify reads a snapshot through and checks every file against its
// checksum, extracting nothing.
func Verify(archive string) (Manifest, error) { return read(archive, "") }

// Restore puts a snapshot into dest. The files are written beside dest and
// checked first, and only a snapshot that checks is moved into place. A dest
// that already holds something is refused unless force is set, which moves
// it aside (never deletes it).
func Restore(archive, dest string, force bool) (m Manifest, aside string, err error) {
	if _, err := os.Stat(archive); err != nil {
		return m, "", err
	}
	aside, err = restoreWith(dest, force, func(stage string) error {
		m, err = read(archive, stage)
		return err
	})
	return m, aside, err
}

// restoreWith checks dest, has fill write the snapshot into a stage beside
// it, and moves the stage into place once fill has checked it all.
func restoreWith(dest string, force bool, fill func(stage string) error) (aside string, err error) {
	dest, err = filepath.Abs(dest)
	if err != nil {
		return "", err
	}
	entries, _ := os.ReadDir(dest)
	if len(entries) > 0 {
		if _, err := os.Stat(filepath.Join(dest, "traffic66.duckdb")); err == nil {
			if err := store.Checkpoint(dest); errors.Is(err, store.ErrInUse) {
				return "", fmt.Errorf("traffic66 is running on %s; stop it first", dest)
			}
		}
		if !force {
			return "", fmt.Errorf("%s is not empty; restore into an empty directory, or add -force to move what is there aside", dest)
		}
	}
	stage := dest + ".restoring"
	if err := os.RemoveAll(stage); err != nil {
		return "", err
	}
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return "", err
	}
	if err := fill(stage); err != nil {
		os.RemoveAll(stage)
		return "", err
	}
	if _, err := os.Stat(filepath.Join(stage, "traffic66.duckdb")); err != nil {
		os.RemoveAll(stage)
		return "", fmt.Errorf("the snapshot holds no traffic66 database")
	}
	if len(entries) > 0 {
		aside = fmt.Sprintf("%s.before-restore-%s", dest, time.Now().UTC().Format("20060102-150405"))
		if err := os.Rename(dest, aside); err != nil {
			os.RemoveAll(stage)
			return "", err
		}
	} else {
		os.Remove(dest) // an empty directory; the move below makes it again
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return aside, err
	}
	if err := os.Rename(stage, dest); err != nil {
		return aside, err
	}
	os.Chmod(dest, 0o700)
	return aside, nil
}
