package main

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/license"
	"github.com/githubflyideas/traffic66/internal/sandbox"
)

// run runs a helper to its end and returns its output and exit code.
func run(t *testing.T, kind string, args []string, env ...string) (string, int) {
	t.Helper()
	out, err := startHelper(t, kind, args, env...).CombinedOutput()
	code := 0
	if e, ok := err.(interface{ ExitCode() int }); ok {
		code = e.ExitCode()
	} else if err != nil {
		t.Fatalf("%s %v: %v", kind, args, err)
	}
	return string(out), code
}

// Every branch of "traffic66 passwd": a bad name, an empty list, adding,
// changing, deleting, and the account limit of an unregistered copy.
func TestPasswdBranches(t *testing.T) {
	dir := t.TempDir()
	for _, bad := range []string{"", "a b", "a:b", strings.Repeat("x", 65)} {
		if out, code := run(t, "passwd", []string{"-data", dir, "-user", bad, "-generate"}); code != 2 || !strings.Contains(out, "cannot be empty") {
			t.Errorf("user %q: exit %d, %s", bad, code, out)
		}
	}
	if out, code := run(t, "passwd", []string{"-data", dir, "-list"}); code != 0 || !strings.Contains(out, "no users in") {
		t.Errorf("empty list: exit %d, %s", code, out)
	}
	pw := "TRAFFIC66_PASSWORD=long-enough-1"
	for i, u := range []string{"admin", "ops", "noc"} {
		out, code := run(t, "passwd", []string{"-data", dir, "-user", u}, pw)
		if code != 0 || !strings.Contains(out, "added the new user "+u) {
			t.Fatalf("add %s (%d): exit %d, %s", u, i, code, out)
		}
	}
	if out, code := run(t, "passwd", []string{"-data", dir, "-user", "ops"}, "TRAFFIC66_PASSWORD=another-pass-2"); code != 0 || !strings.Contains(out, "changed the password of ops") {
		t.Errorf("change: exit %d, %s", code, out)
	}
	// an unregistered copy has three accounts at most; changing one still works
	if license.UnregisteredUsers != 3 {
		t.Fatalf("the test assumes 3 accounts unregistered, the limit is %d", license.UnregisteredUsers)
	}
	if out, code := run(t, "passwd", []string{"-data", dir, "-user", "fourth"}, pw); code != 1 || !strings.Contains(out, "allows 3 accounts and 3 exist") {
		t.Errorf("fourth account: exit %d, %s", code, out)
	}
	if out, code := run(t, "passwd", []string{"-data", dir, "-user", "noc", "-delete"}); code != 0 || !strings.Contains(out, "deleted noc") {
		t.Errorf("delete: exit %d, %s", code, out)
	}
	if out, code := run(t, "passwd", []string{"-data", dir, "-user", "fourth"}, pw); code != 0 || !strings.Contains(out, "added the new user fourth") {
		t.Errorf("add after delete: exit %d, %s", code, out)
	}
	out, _ := run(t, "passwd", []string{"-data", dir, "-list"})
	// the child is a test binary: its verdict (and coverage) follow the output
	out, _, _ = strings.Cut(out, "PASS")
	if got := strings.Fields(out); strings.Join(got, ",") != "admin,ops,fourth" {
		t.Errorf("list = %v", got)
	}
	if out, code := run(t, "passwd", []string{"-data", dir, "-user", "nobody", "-delete"}); code != 1 {
		t.Errorf("delete an unknown user: exit %d, %s", code, out)
	}
}

// "traffic66 simulate" sends each format to its own port: sFlow to 6343,
// IPFIX to 4739, NetFlow (v5 and v9) to 2055.
func TestSimulateSendsEachFormatToItsPort(t *testing.T) {
	if testing.Short() {
		t.Skip("listens on the standard flow ports for a few seconds")
	}
	ports := map[int]*net.UDPConn{}
	for _, p := range []int{6343, 2055, 4739} {
		c, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: p})
		if err != nil {
			t.Skipf("port %d is in use here: %v", p, err)
		}
		defer c.Close()
		ports[p] = c
	}
	cmd := startHelper(t, "simulate", []string{"-to", "127.0.0.1"})
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { stopHelper(cmd); waitHelper(t, cmd, 10*time.Second) }()
	versions := map[int]map[uint16]int{}
	type got struct {
		port int
		v    uint16
	}
	ch := make(chan got, 1024)
	for p, c := range ports {
		go func() {
			b := make([]byte, 65536)
			for {
				n, _, err := c.ReadFromUDP(b)
				if err != nil {
					return
				}
				v := uint16(0)
				switch {
				case n >= 4 && p == 6343:
					v = uint16(b[3]) | uint16(b[2])<<8 // sFlow: a 32-bit version
				case n >= 2:
					v = uint16(b[0])<<8 | uint16(b[1])
				}
				ch <- got{p, v}
			}
		}()
	}
	deadline := time.After(20 * time.Second)
	for len(versions) < 3 || versions[2055][5] == 0 || versions[2055][9] == 0 {
		select {
		case g := <-ch:
			if versions[g.port] == nil {
				versions[g.port] = map[uint16]int{}
			}
			versions[g.port][g.v]++
		case <-deadline:
			t.Fatalf("after 20 s: %v", versions)
		}
	}
	want := map[int][]uint16{6343: {5}, 4739: {10}, 2055: {5, 9}}
	for p, vs := range versions {
		for v := range vs {
			ok := false
			for _, w := range want[p] {
				ok = ok || v == w
			}
			if !ok {
				t.Errorf("port %d got version %d, want %v", p, v, want[p])
			}
		}
	}
}

// The demo puts the example capture into the sandbox once; one deleted
// stays deleted.
func TestDemoSampleOnce(t *testing.T) {
	dir := t.TempDir()
	inv := enrich.NewInventory()
	sb := sandbox.New(filepath.Join(dir, "sandbox"), inv, enrich.NewASNDB(), enrich.NewThreats())
	defer sb.Close()
	demoSample(dir, sb)
	in := sb.Info()
	if len(in.Files) != 1 || in.Files[0].Name != sandbox.SampleName {
		t.Fatalf("after the first start: %+v", in.Files)
	}
	demoSample(dir, sb)
	if n := len(sb.Info().Files); n != 1 {
		t.Fatalf("after the second start: %d files", n)
	}
	if err := sb.Delete(sandbox.SampleName); err != nil {
		t.Fatal(err)
	}
	demoSample(dir, sb)
	if n := len(sb.Info().Files); n != 0 {
		t.Fatalf("the deleted example came back: %d files", n)
	}
}

// An archive directory needs a registration that includes it; without
// one the flag is ignored and expired files are deleted as before.
func TestArchiveDirNeedsRegistration(t *testing.T) {
	if d, ok := archiveDir(serveFlags{archive: "/srv/archive"}, nil); ok || d != "" {
		t.Errorf("no licence checker: %q %v", d, ok)
	}
	lic, err := license.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if d, ok := archiveDir(serveFlags{archive: "/srv/archive"}, lic); ok || d != "" {
		t.Errorf("unregistered: %q %v", d, ok)
	}
	if d, ok := archiveDir(serveFlags{}, lic); ok || d != "" {
		t.Errorf("no flag: %q %v", d, ok)
	}
}

// "traffic66 capture.pcap" end to end: it prints how to sign in, the
// one-time link signs in once, the capture is analysed, and on exit the
// temporary database is gone and the capture file is untouched.
func TestOfflineEndToEnd(t *testing.T) {
	if testing.Short() {
		t.Skip("starts traffic66 on a capture")
	}
	dir := t.TempDir()
	pcap := filepath.Join(dir, "office.pcap")
	var buf bytes.Buffer
	if err := sandbox.Sample(&buf, time.Now().Add(-time.Hour).Truncate(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pcap, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(buf.Bytes())
	tmp := filepath.Join(dir, "tmp")
	os.Mkdir(tmp, 0o755)
	cmd := startHelper(t, "offline", []string{pcap, "-no-browser"}, "TMPDIR="+tmp, "TMP="+tmp, "TEMP="+tmp)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { stopHelper(cmd); waitHelper(t, cmd, 15*time.Second) }()
	var web, auto string
	re := regexp.MustCompile(`Open\s+(http://\S+/auto\?t=\S+)`)
	sc := bufio.NewScanner(stdout)
	for sc.Scan() {
		if m := re.FindStringSubmatch(sc.Text()); m != nil {
			auto = m[1]
			web = auto[:strings.Index(auto, "/auto")]
			break
		}
	}
	if auto == "" {
		t.Fatal("no sign-in link printed")
	}
	go func() {
		for sc.Scan() {
		}
	}()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 10 * time.Second}
	r, err := c.Get(auto)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	var info sandbox.Info
	for end := time.Now().Add(60 * time.Second); ; {
		r, err := c.Get(web + "/api/sandbox")
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != 200 {
			t.Fatalf("/api/sandbox after the sign-in link: %s", r.Status)
		}
		json.NewDecoder(r.Body).Decode(&info)
		r.Body.Close()
		if info.Ready || time.Now().After(end) {
			break
		}
		time.Sleep(500 * time.Millisecond)
	}
	if !info.Ready || len(info.Files) != 1 || info.Files[0].Flows == 0 {
		t.Fatalf("the capture was not analysed: %+v", info)
	}
	// the link signs in once
	jar2, _ := cookiejar.New(nil)
	c2 := &http.Client{Jar: jar2, Timeout: 10 * time.Second}
	if r, err := c2.Get(auto); err == nil {
		r.Body.Close()
		if r2, err := c2.Get(web + "/api/sandbox"); err == nil {
			r2.Body.Close()
			if r2.StatusCode != http.StatusUnauthorized {
				t.Errorf("the link signed in a second time: %s", r2.Status)
			}
		}
	}
	if runtime.GOOS == "windows" {
		return // Kill on Windows skips the clean-up the test checks
	}
	stopHelper(cmd)
	if err := waitHelper(t, cmd, 15*time.Second); err != nil {
		t.Fatalf("exit: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(tmp, "traffic66-offline-*")); len(left) != 0 {
		t.Errorf("temporary database left behind: %v", left)
	}
	b, err := os.ReadFile(pcap)
	if err != nil || sha256.Sum256(b) != sum {
		t.Errorf("the capture file changed: %v", err)
	}
}
