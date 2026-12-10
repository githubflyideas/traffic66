// Package auth stores the login password as a salted PBKDF2 hash in the
// data directory, so a password survives restarts without being kept in
// clear text or passed on the command line.
package auth

import (
	"bufio"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
)

// FileName is the password file inside the data directory.
const FileName = "password"

// DefaultPassword is the password of the first user of a new installation
// and of the demo. A new installation asks for a new one at the first
// sign-in, before anything else is shown.
const DefaultPassword = "traffic66"

// MinLength is the shortest password accepted from the web UI.
const MinLength = 8

// iterations is the PBKDF2 count new hashes are made with: OWASP's
// recommendation for PBKDF2-HMAC-SHA256. The count travels inside the
// hash string, so raising it never strands an older hash — Verify uses
// the count the hash was made with, and FileChecker remakes a weaker
// hash at the next successful sign-in (see Check).
const iterations = 600000

var b64 = base64.RawStdEncoding

// Hash returns "pbkdf2-sha256$<iterations>$<salt>$<key>" for pw.
func Hash(pw string) string {
	salt := make([]byte, 16)
	rand.Read(salt)
	key, _ := pbkdf2.Key(sha256.New, pw, salt, iterations, 32)
	return fmt.Sprintf("pbkdf2-sha256$%d$%s$%s", iterations, b64.EncodeToString(salt), b64.EncodeToString(key))
}

// Verify reports whether pw matches a hash made by Hash.
func Verify(hash, pw string) bool {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return false
	}
	iter, err := strconv.Atoi(parts[1])
	if err != nil || iter < 1 {
		return false
	}
	salt, err1 := b64.DecodeString(parts[2])
	want, err2 := b64.DecodeString(parts[3])
	if err1 != nil || err2 != nil || len(want) == 0 {
		return false
	}
	got, err := pbkdf2.Key(sha256.New, pw, salt, iter, len(want))
	return err == nil && subtle.ConstantTimeCompare(got, want) == 1
}

// Iterations is the PBKDF2 count a stored hash was made with, or 0 when
// the string is not one of ours.
func Iterations(hash string) int {
	parts := strings.Split(hash, "$")
	if len(parts) != 4 || parts[0] != "pbkdf2-sha256" {
		return 0
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// Generate returns a random password.
func Generate() string {
	b := make([]byte, 8)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Entry is one line of the password file: "user:hash".
type Entry struct{ User, Hash string }

// Load reads the password file in dir. It returns nil and no error when
// the file does not exist.
func Load(dir string) ([]Entry, error) {
	es, _, err := loadFile(dir)
	return es, err
}

// adminMark is the comment line that names the administrator. Who manages
// the others is recorded, not inferred from the order of the lines or from
// somebody being called "admin": both change when passwords change or
// users are added.
const adminMark = "# admin: "

// loadFile reads the entries and the recorded administrator, if any.
func loadFile(dir string) ([]Entry, string, error) {
	f, err := os.Open(filepath.Join(dir, FileName))
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	var out []Entry
	var admin string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, adminMark) {
			admin = strings.TrimSpace(strings.TrimPrefix(line, adminMark))
			continue
		}
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		u, h, ok := strings.Cut(line, ":")
		if !ok || u == "" {
			return nil, "", fmt.Errorf("%s: malformed line", FileName)
		}
		out = append(out, Entry{u, h})
	}
	return out, admin, sc.Err()
}

// adminOf is the recorded administrator while that user exists. Files
// written before the record existed keep the rule they were read with
// then: "admin" when there is one, else the first user.
func adminOf(es []Entry, recorded string) string {
	for _, e := range es {
		if recorded != "" && e.User == recorded {
			return recorded
		}
	}
	for _, e := range es {
		if e.User == "admin" {
			return e.User
		}
	}
	if len(es) > 0 {
		return es[0].User
	}
	return ""
}

// fileMu serialises changes to password files in this process, so that
// two changes at once cannot each read the old file and the later write
// drop the earlier change.
var fileMu sync.Mutex

// Set stores pw for user in dir, replacing any earlier password of that user.
func Set(dir, user, pw string) error {
	if user == "" || strings.ContainsAny(user, ":\r\n") || strings.HasPrefix(user, "#") {
		return fmt.Errorf("invalid user name %q", user)
	}
	fileMu.Lock()
	defer fileMu.Unlock()
	defer lockDir(dir)()
	entries, recorded, err := loadFile(dir)
	if err != nil {
		return err
	}
	admin := adminOf(entries, recorded)
	if admin == "" {
		admin = user // the first user is the administrator
	}
	// A new password keeps the user's place in the file.
	found := false
	for i, e := range entries {
		if e.User == user {
			entries[i].Hash, found = Hash(pw), true
		}
	}
	if !found {
		entries = append(entries, Entry{user, Hash(pw)})
	}
	return write(dir, entries, admin)
}

// RecordAdmin names user as the administrator of a password file that
// does not record one yet, when that user has an account. Files written
// before the record existed could have lost track of a "-user" other than
// admin, so the user the service is started with settles it.
func RecordAdmin(dir, user string) error {
	fileMu.Lock()
	defer fileMu.Unlock()
	defer lockDir(dir)()
	entries, recorded, err := loadFile(dir)
	if err != nil || recorded != "" {
		return err
	}
	for _, e := range entries {
		if e.User == user {
			return write(dir, entries, user)
		}
	}
	return nil
}

// ErrNoUser is returned when deleting a user that does not exist.
var ErrNoUser = errors.New("no user")

// ErrLastUser is returned when deleting the only remaining user.
var ErrLastUser = errors.New("this is the only user; add another user first")

// Delete removes user from the password file in dir.
func Delete(dir, user string) error {
	fileMu.Lock()
	defer fileMu.Unlock()
	defer lockDir(dir)()
	entries, recorded, err := loadFile(dir)
	if err != nil {
		return err
	}
	admin := adminOf(entries, recorded)
	var out []Entry
	for _, e := range entries {
		if e.User != user {
			out = append(out, e)
		}
	}
	if len(out) == len(entries) {
		return fmt.Errorf("%w %q", ErrNoUser, user)
	}
	if len(out) == 0 {
		return ErrLastUser
	}
	if admin == user {
		admin = adminOf(out, "")
	}
	return write(dir, out, admin)
}

func write(dir string, entries []Entry, admin string) error {
	var b strings.Builder
	b.WriteString("# traffic66 login, one user per line; change with: traffic66 passwd\n")
	b.WriteString(adminMark + admin + "\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "%s:%s\n", e.User, e.Hash)
	}
	return atomicfile.WriteFile(filepath.Join(dir, FileName), []byte(b.String()), 0o600)
}

// Checker verifies logins against fixed passwords or stored hashes. A
// verified hash check is remembered so that later requests with the same
// credentials do not pay for PBKDF2 again.
type Checker struct {
	plain  map[string]string
	hashes map[string]string
	mu     sync.Mutex
	ok     map[[32]byte]bool
}

// NewChecker accepts plain (user → password) and hashed entries.
func NewChecker(plain map[string]string, hashed []Entry) *Checker {
	c := &Checker{plain: plain, hashes: map[string]string{}, ok: map[[32]byte]bool{}}
	for _, e := range hashed {
		c.hashes[e.User] = e.Hash
	}
	return c
}

// dummyHash is a PBKDF2 hash, made with the same iteration count as a
// real one, of a password nobody has. Checking a password against it
// costs exactly what checking against a real user's hash costs.
const dummyHash = "pbkdf2-sha256$600000$dDY2LWR1bW15LXNhbHQxNg$8MMvGxFCV0wCzbs7hF3Nvic0yG0BKr+BoQpR58XV1ao"

// verifyDummy runs a password against dummyHash and throws the answer
// away. A variable so a test can see that the work happened.
var verifyDummy = func(pw string) bool { return Verify(dummyHash, pw) }

// Password hashing is slow on purpose, and it is the one piece of work a
// request can ask for before it has proved anything. At most hashSlots hashes
// are computed at the same time, in the whole program (half the CPUs, at
// least one), so what is left of the machine goes on serving everything else.
var gate = make(chan struct{}, DefaultHashSlots())

// DefaultHashSlots is how many hashes may run at once unless set otherwise.
func DefaultHashSlots() int {
	if n := runtime.NumCPU() / 2; n > 1 {
		return n
	}
	return 1
}

// HashWait is how long CheckGated waits for a free place before it says the
// checker is busy.
var HashWait = 300 * time.Millisecond

// SetHashSlots sets how many hashes may be computed at once; for tests and
// start-up, not while checks are running.
func SetHashSlots(n int) { gate = make(chan struct{}, max(n, 1)) }

// slot takes a place for one hash; wait 0 waits for as long as it takes.
func slot(wait time.Duration) (release func(), ok bool) {
	g := gate
	release = func() { <-g }
	if wait <= 0 {
		g <- struct{}{}
		return release, true
	}
	select {
	case g <- struct{}{}:
		return release, true
	default:
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case g <- struct{}{}:
		return release, true
	case <-t.C:
		return nil, false
	}
}

// Check reports whether user and pw are valid.
func (c *Checker) Check(user, pw string) bool {
	ok, _ := c.check(user, pw, 0)
	return ok
}

// CheckGated is Check that does not wait long for a place to hash in:
// busy is true when none came free within HashWait, and then nothing was
// learnt about the password. A password checked before is answered at once.
func (c *Checker) CheckGated(user, pw string) (ok, busy bool) {
	return c.check(user, pw, HashWait)
}

func (c *Checker) check(user, pw string, wait time.Duration) (ok, busy bool) {
	if want, found := c.plain[user]; found {
		return subtle.ConstantTimeCompare([]byte(want), []byte(pw)) == 1, false
	}
	h, found := c.hashes[user]
	if !found {
		// No such user. Do the same work a wrong password for a real
		// user costs, so how long a check takes does not say whether
		// the user exists.
		release, got := slot(wait)
		if !got {
			return false, true
		}
		verifyDummy(pw)
		release()
		return false, false
	}
	k := sha256.Sum256([]byte(user + "\x00" + pw + "\x00" + h))
	c.mu.Lock()
	hit := c.ok[k]
	c.mu.Unlock()
	if hit {
		return true, false
	}
	release, got := slot(wait)
	if !got {
		return false, true
	}
	good := Verify(h, pw)
	release()
	if !good {
		return false, false
	}
	c.mu.Lock()
	if len(c.ok) > 1000 {
		c.ok = map[[32]byte]bool{}
	}
	c.ok[k] = true
	c.mu.Unlock()
	return true, false
}

// FileChecker checks logins against the password file in a directory and
// picks up changes made by "traffic66 passwd" without a restart. When
// fixed passwords are given, the file is not used.
type FileChecker struct {
	dir   string
	fixed map[string]string
	mu    sync.Mutex
	stamp string
	c     *Checker
	// HasDefault's answer and the file state it was computed for
	def      bool
	defStamp string
}

// NewFileChecker returns a checker for dir; fixed may be nil.
func NewFileChecker(dir string, fixed map[string]string) *FileChecker {
	f := &FileChecker{dir: dir, fixed: fixed}
	if fixed != nil {
		f.c = NewChecker(fixed, nil)
	}
	return f
}

// checker returns the checker for the password file as it now stands,
// reloading it when the file changed.
func (f *FileChecker) checker() *Checker {
	if f.fixed != nil {
		return f.c
	}
	stamp := ""
	if fi, err := os.Stat(filepath.Join(f.dir, FileName)); err == nil {
		stamp = fmt.Sprint(fi.ModTime().UnixNano(), fi.Size())
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.c == nil || stamp != f.stamp {
		es, err := Load(f.dir)
		if err != nil {
			es = nil
		}
		f.c, f.stamp = NewChecker(nil, es), stamp
	}
	return f.c
}

// Check reports whether user and pw are valid.
func (f *FileChecker) Check(user, pw string) bool {
	ok, _ := f.check(user, pw, 0)
	return ok
}

// CheckGated is Check that says busy instead of waiting long for a place to
// hash in (see Checker.CheckGated).
func (f *FileChecker) CheckGated(user, pw string) (ok, busy bool) {
	return f.check(user, pw, HashWait)
}

func (f *FileChecker) check(user, pw string, wait time.Duration) (ok, busy bool) {
	if f.fixed != nil {
		return f.c.check(user, pw, wait)
	}
	c := f.checker()
	if ok, busy := c.check(user, pw, wait); !ok {
		return false, busy
	}
	// A hash made at a lower iteration count is remade at the current
	// one. The password is at hand only here, at a successful sign-in,
	// so this is the one moment the upgrade can happen without asking
	// for it again. Best effort: a failure is simply retried at the
	// next sign-in.
	if h := c.hashes[user]; Iterations(h) < iterations {
		Set(f.dir, user, pw)
	}
	return true, false
}

// Fixed reports whether the passwords were given at start (-password or
// TRAFFIC66_PASSWORD) rather than kept in the password file.
func (f *FileChecker) Fixed() bool { return f.fixed != nil }

// Users lists the users in the password file, in file order.
func (f *FileChecker) Users() []string {
	if f.fixed != nil {
		var out []string
		for u := range f.fixed {
			out = append(out, u)
		}
		return out
	}
	es, _ := Load(f.dir)
	var out []string
	for _, e := range es {
		out = append(out, e.User)
	}
	return out
}

// Admin is the user who manages the others: the one the password file
// records (see adminOf).
func (f *FileChecker) Admin() string {
	if f.fixed != nil {
		us := f.Users()
		if len(us) > 0 {
			return us[0]
		}
		return ""
	}
	es, recorded, _ := loadFile(f.dir)
	return adminOf(es, recorded)
}

// HasDefault reports whether some user still has DefaultPassword, for the
// hint on the sign-in page. It is checked once per change of the file.
func (f *FileChecker) HasDefault() bool {
	if f.fixed != nil {
		return false
	}
	stamp := ""
	if fi, err := os.Stat(filepath.Join(f.dir, FileName)); err == nil {
		stamp = fmt.Sprint(fi.ModTime().UnixNano(), fi.Size())
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.defStamp == stamp && stamp != "" {
		return f.def
	}
	es, _ := Load(f.dir)
	f.def = false
	for _, e := range es {
		if Verify(e.Hash, DefaultPassword) {
			f.def = true
			break
		}
	}
	f.defStamp = stamp
	return f.def
}

// Exists reports whether user can currently sign in.
func (f *FileChecker) Exists(user string) bool {
	if f.fixed != nil {
		_, ok := f.fixed[user]
		return ok
	}
	_, ok := f.checker().hashes[user]
	return ok
}
