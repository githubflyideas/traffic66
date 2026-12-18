package tlscert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

func TestManagerLifecycle(t *testing.T) {
	dir := t.TempDir()
	m, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st := m.Status(); st.Mode != ModeOff || st.Active {
		t.Fatalf("default status = %+v", st)
	}

	st, err := m.Apply(ApplyRequest{Mode: ModeSelf, Redirect: true, SANs: []string{"10.0.0.8", "flow.lan"}})
	if err != nil {
		t.Fatalf("apply self: %v", err)
	}
	if !st.Active || !st.SelfSigned || time.Until(st.NotAfter) < 300*24*time.Hour {
		t.Fatalf("self status = %+v", st)
	}
	if c, err := m.GetCertificate(&tls.ClientHelloInfo{}); err != nil || c == nil {
		t.Fatalf("GetCertificate = %v, %v", c, err)
	}

	h := m.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest("GET", "http://flow.lan/", nil))
	if rr.Code != http.StatusTemporaryRedirect {
		t.Fatalf("redirect = %d, want 307 (a permanent redirect would be cached past switching HTTPS off)", rr.Code)
	}

	// Automatic certificates are the registered feature.
	if _, err := m.Apply(ApplyRequest{Mode: ModeACME, Domains: []string{"flow.example.com"}}); !errors.Is(err, ErrACMERegistered) {
		t.Fatalf("acme unregistered err = %v", err)
	}
	m.SetACMEAllowed(true)
	st, err = m.Apply(ApplyRequest{Mode: ModeACME, Domains: []string{"flow.example.com"}, Email: "ops@example.com"})
	if err != nil || st.Mode != ModeACME {
		t.Fatalf("acme = %+v, err=%v", st, err)
	}

	st, err = m.Apply(ApplyRequest{Mode: ModeOff})
	if err != nil || st.Active || st.Mode != ModeOff {
		t.Fatalf("off = %+v, err=%v", st, err)
	}
	// Switching off removes the stored key material.
	for _, name := range []string{KeyFile, CertFile, acmeDir} {
		if _, err := os.Stat(filepath.Join(dir, sslDirName, name)); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s still present after off (err=%v)", name, err)
		}
	}
}

// A saved ACME configuration does not activate on an unregistered
// installation, and activates when registration opens the gate.
func TestSavedACMEWaitsForRegistration(t *testing.T) {
	dir := t.TempDir()
	m, _ := NewManager(dir)
	m.SetACMEAllowed(true)
	if _, err := m.Apply(ApplyRequest{Mode: ModeACME, Domains: []string{"flow.example.com"}}); err != nil {
		t.Fatal(err)
	}
	m2, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st := m2.Status(); st.Active {
		t.Fatalf("saved acme active without registration: %+v", st)
	}
	if m2.acmeMgr != nil {
		t.Fatal("saved acme manager running without registration")
	}
	m2.SetACMEAllowed(true)
	if m2.acmeMgr == nil {
		t.Fatal("saved acme manager not started after registration")
	}
	m2.SetACMEAllowed(false)
	if m2.acmeMgr != nil {
		t.Fatal("acme manager still running after gate closed")
	}
}

// Impossible forms are refused plainly, near-misses with the correction
// named, and a refused Apply changes nothing.
func TestApplyValidation(t *testing.T) {
	dir := t.TempDir()
	m, _ := NewManager(dir)
	m.SetACMEAllowed(true)
	if _, err := m.Apply(ApplyRequest{Mode: ModeSelf, SANs: []string{"flow.lan"}}); err != nil {
		t.Fatal(err)
	}
	cfgBefore, _ := os.ReadFile(filepath.Join(dir, sslDirName, configFile))
	certBefore, _ := os.ReadFile(filepath.Join(dir, sslDirName, CertFile))

	cases := []struct {
		req  ApplyRequest
		want string
	}{
		{ApplyRequest{Mode: ModeSelf, SANs: []string{"https://flow.lan/"}}, "did you mean"},
		{ApplyRequest{Mode: ModeSelf, SANs: []string{"my_host.lan"}}, "my-host.lan"},
		{ApplyRequest{Mode: ModeSelf, SANs: []string{"10.0.0.0/24"}}, "did you mean"},
		{ApplyRequest{Mode: ModeSelf, SANs: []string{"10.0.0.999"}}, "not a valid IPv4"},
		{ApplyRequest{Mode: ModeSelf, SANs: []string{"flow.lan:8443"}}, "did you mean"},
		{ApplyRequest{Mode: ModeSelf, SANs: []string{"-flow.lan"}}, "hyphen"},
		{ApplyRequest{Mode: ModeACME, Domains: []string{"flow.lan"}}, "self-signed"},
		{ApplyRequest{Mode: ModeACME, Domains: []string{"203.0.113.8"}}, "IP address"},
		{ApplyRequest{Mode: ModeACME, Domains: []string{"*.example.com"}}, "wildcard"},
		{ApplyRequest{Mode: ModeACME, Domains: []string{"localhost"}}, "public domain"},
		{ApplyRequest{Mode: ModeACME, Domains: []string{"flow.example.com"}, Email: "not-an-email"}, "not an email"},
		{ApplyRequest{Mode: ModeACME, Domains: []string{"flow.example.com"}, Email: "Ops <ops@example.com>"}, "ops@example.com"},
		{ApplyRequest{Mode: "bogus"}, "unknown SSL mode"},
	}
	for _, tc := range cases {
		if _, err := m.Apply(tc.req); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("Apply(%+v) err = %v, want mention of %q", tc.req, err, tc.want)
		}
	}
	if st := m.Status(); st.Mode != ModeSelf || !st.Active {
		t.Fatalf("state changed by refused applies: %+v", st)
	}
	cfgAfter, _ := os.ReadFile(filepath.Join(dir, sslDirName, configFile))
	certAfter, _ := os.ReadFile(filepath.Join(dir, sslDirName, CertFile))
	if string(cfgBefore) != string(cfgAfter) || string(certBefore) != string(certAfter) {
		t.Fatal("files changed by refused applies")
	}
}

// makePair builds a certificate for the upload tests.
func makePair(t *testing.T, tmpl *x509.Certificate, parent *x509.Certificate, parentKey *ecdsa.PrivateKey) (certPEM, keyPEM string, cert *x509.Certificate, key *ecdsa.PrivateKey) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	if tmpl.SerialNumber == nil {
		tmpl.SerialNumber = big.NewInt(time.Now().UnixNano())
	}
	if parent == nil {
		parent, parentKey = tmpl, key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, &key.PublicKey, parentKey)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	cert, err = x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})), cert, key
}

func serverTemplate() *x509.Certificate {
	return &x509.Certificate{
		Subject:               pkix.Name{CommonName: "flow.example.com"},
		DNSNames:              []string{"flow.example.com"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(90 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
}

func TestUploadSuccessAndChecks(t *testing.T) {
	dir := t.TempDir()
	m, _ := NewManager(dir)

	certPEM, keyPEM, _, _ := makePair(t, serverTemplate(), nil, nil)
	st, err := m.Apply(ApplyRequest{Mode: ModeUpload, Redirect: true, CertPEM: certPEM, KeyPEM: keyPEM})
	if err != nil || !st.Active || st.SelfSigned || len(st.Names) != 1 || st.Names[0] != "flow.example.com" {
		t.Fatalf("upload = %+v, err=%v", st, err)
	}
	if c, err := m.GetCertificate(&tls.ClientHelloInfo{}); err != nil || c == nil {
		t.Fatalf("GetCertificate after upload = %v, %v", c, err)
	}
	// Redirect-only change keeps the pair.
	if st, err := m.Apply(ApplyRequest{Mode: ModeUpload, Redirect: false}); err != nil || !st.Active || st.Redirect {
		t.Fatalf("redirect-only upload change = %+v, err=%v", st, err)
	}

	bad := map[string]func() (string, string){
		"expired": func() (string, string) {
			tmpl := serverTemplate()
			tmpl.NotBefore = time.Now().Add(-48 * time.Hour)
			tmpl.NotAfter = time.Now().Add(-time.Hour)
			c, k, _, _ := makePair(t, tmpl, nil, nil)
			return c, k
		},
		"not yet valid": func() (string, string) {
			tmpl := serverTemplate()
			tmpl.NotBefore = time.Now().Add(48 * time.Hour)
			tmpl.NotAfter = time.Now().Add(96 * time.Hour)
			c, k, _, _ := makePair(t, tmpl, nil, nil)
			return c, k
		},
		"ca certificate": func() (string, string) {
			tmpl := serverTemplate()
			tmpl.IsCA = true
			tmpl.KeyUsage = x509.KeyUsageCertSign
			c, k, _, _ := makePair(t, tmpl, nil, nil)
			return c, k
		},
		"client only": func() (string, string) {
			tmpl := serverTemplate()
			tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
			c, k, _, _ := makePair(t, tmpl, nil, nil)
			return c, k
		},
		"no names": func() (string, string) {
			tmpl := serverTemplate()
			tmpl.DNSNames = nil
			c, k, _, _ := makePair(t, tmpl, nil, nil)
			return c, k
		},
		"mismatched key": func() (string, string) {
			c, _, _, _ := makePair(t, serverTemplate(), nil, nil)
			_, k, _, _ := makePair(t, serverTemplate(), nil, nil)
			return c, k
		},
	}
	for name, mk := range bad {
		c, k := mk()
		if _, err := m.Apply(ApplyRequest{Mode: ModeUpload, CertPEM: c, KeyPEM: k}); err == nil {
			t.Errorf("upload %s accepted", name)
		}
		if st := m.Status(); st.Mode != ModeUpload || !st.Active {
			t.Fatalf("state changed by refused upload %s: %+v", name, st)
		}
	}
}

// A commit that fails part-way (the configuration cannot be written)
// restores the previous files and leaves the previous state serving.
func TestApplyAtomicOnWriteFailure(t *testing.T) {
	dir := t.TempDir()
	m, _ := NewManager(dir)
	if _, err := m.Apply(ApplyRequest{Mode: ModeSelf, SANs: []string{"a.lan"}}); err != nil {
		t.Fatal(err)
	}
	certBefore, _ := os.ReadFile(filepath.Join(dir, sslDirName, CertFile))
	keyBefore, _ := os.ReadFile(filepath.Join(dir, sslDirName, KeyFile))
	// Block the configuration write: a directory where the file goes.
	cfgPath := filepath.Join(dir, sslDirName, configFile)
	if err := os.Remove(cfgPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(cfgPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Apply(ApplyRequest{Mode: ModeSelf, SANs: []string{"b.lan"}}); err == nil {
		t.Fatal("apply succeeded with the configuration unwritable")
	}
	if st := m.Status(); len(st.SANs) != 1 || st.SANs[0] != "a.lan" || !st.Active {
		t.Fatalf("state after failed commit = %+v", st)
	}
	certAfter, _ := os.ReadFile(filepath.Join(dir, sslDirName, CertFile))
	keyAfter, _ := os.ReadFile(filepath.Join(dir, sslDirName, KeyFile))
	if string(certBefore) != string(certAfter) || string(keyBefore) != string(keyAfter) {
		t.Fatal("certificate files not restored after failed commit")
	}
}

// Plain HTTP and HTTPS share the one port; a silent sender is cut at
// the classification deadline.
func TestSniffListener(t *testing.T) {
	dir := t.TempDir()
	m, _ := NewManager(dir)
	if _, err := m.Apply(ApplyRequest{Mode: ModeSelf, SANs: []string{"127.0.0.1"}}); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: m.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			io.WriteString(w, "https")
		} else {
			io.WriteString(w, "http")
		}
	}))}
	go srv.Serve(SniffListener(ln, m.TLSConfig(), 300*time.Millisecond))
	defer srv.Close()
	addr := ln.Addr().String()

	resp, err := http.Get("http://" + addr + "/")
	if err != nil {
		t.Fatalf("plain http: %v", err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "http" {
		t.Fatalf("plain http body = %q", body)
	}

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // test
	resp, err = client.Get("https://" + addr + "/")
	if err != nil {
		t.Fatalf("https on the same port: %v", err)
	}
	body, _ = io.ReadAll(resp.Body)
	resp.Body.Close()
	if string(body) != "https" {
		t.Fatalf("https body = %q", body)
	}

	// A connection that says nothing is closed at the deadline.
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := c.Read(make([]byte, 1)); err == nil {
		t.Fatal("silent connection not closed")
	}
}

// Classification places are bounded: with every place held by a silent
// sender, the next connection is refused at once; a stalled TLS
// handshake is cut at its deadline.
func TestSniffListenerBounds(t *testing.T) {
	dir := t.TempDir()
	m, _ := NewManager(dir)
	if _, err := m.Apply(ApplyRequest{Mode: ModeSelf}); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &sniffListener{
		Listener: ln, conf: m.TLSConfig(), timeout: 5 * time.Second,
		handshakeTimeout: 300 * time.Millisecond,
		slots:            make(chan struct{}, 2),
		conns:            make(chan net.Conn), errs: make(chan error), done: make(chan struct{}),
	}
	go s.loop()
	defer s.Close()
	addr := ln.Addr().String()

	held := make([]net.Conn, 0, 2)
	for range 2 {
		c, err := net.Dial("tcp", addr)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		held = append(held, c)
	}
	time.Sleep(100 * time.Millisecond) // let both take their places
	extra, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	_ = extra.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := extra.Read(make([]byte, 1)); err == nil {
		t.Fatal("connection past the classification cap was not refused")
	}
	for _, c := range held {
		c.Close()
	}
	time.Sleep(100 * time.Millisecond)

	// A handshake that stalls after the first byte is cut.
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if _, err := c.Write([]byte{0x16, 0x03, 0x01}); err != nil {
		t.Fatal(err)
	}
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	buf := make([]byte, 64)
	for {
		if _, err := c.Read(buf); err != nil {
			break
		}
	}
}

// Applying, handshaking and reading status at once: run under -race.
func TestConcurrentApplyAndHandshake(t *testing.T) {
	dir := t.TempDir()
	m, _ := NewManager(dir)
	m.SetACMEAllowed(true)
	certPEM, keyPEM, _, _ := makePair(t, serverTemplate(), nil, nil)
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range 20 {
				switch (i + j) % 4 {
				case 0:
					_, _ = m.Apply(ApplyRequest{Mode: ModeSelf, SANs: []string{"flow.lan"}})
				case 1:
					_, _ = m.Apply(ApplyRequest{Mode: ModeUpload, CertPEM: certPEM, KeyPEM: keyPEM})
				case 2:
					_, _ = m.GetCertificate(&tls.ClientHelloInfo{})
					_ = m.Status()
				case 3:
					h := m.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
					h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "http://flow.lan/", nil))
				}
			}
		}()
	}
	wg.Wait()
}

// A fresh installation starts on HTTPS: EnsureDefaultSelf switches a
// self-signed certificate on, without the HTTP redirect, and persists
// it. A saved configuration — including plain HTTP chosen in the page
// — is never overridden.
func TestEnsureDefaultSelf(t *testing.T) {
	dir := t.TempDir()
	m, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	on, err := m.EnsureDefaultSelf()
	if err != nil || !on {
		t.Fatalf("fresh: on=%v err=%v", on, err)
	}
	st := m.Status()
	if st.Mode != ModeSelf || !st.Active || !st.SelfSigned || st.Redirect {
		t.Fatalf("fresh status: %+v", st)
	}
	if cert, err := m.GetCertificate(&tls.ClientHelloInfo{}); err != nil || cert == nil {
		t.Fatalf("fresh certificate: %v %v", cert, err)
	}
	// Persisted: a new manager sees it, and the default does not
	// switch it again.
	m2, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if on, err := m2.EnsureDefaultSelf(); err != nil || on {
		t.Fatalf("saved self: on=%v err=%v", on, err)
	}
	if st := m2.Status(); st.Mode != ModeSelf || !st.Active {
		t.Fatalf("saved self status: %+v", st)
	}
	// The owner switches to plain HTTP; the default must not undo it.
	if _, err := m2.Apply(ApplyRequest{Mode: ModeOff}); err != nil {
		t.Fatal(err)
	}
	m3, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if on, err := m3.EnsureDefaultSelf(); err != nil || on {
		t.Fatalf("saved off: on=%v err=%v", on, err)
	}
	if st := m3.Status(); st.Mode != ModeOff || st.Active {
		t.Fatalf("saved off status: %+v", st)
	}
}

// The -http flag locks plain HTTP for the run without touching the
// saved configuration: the page cannot change it, no certificate is
// served, and starting without the flag brings HTTPS back.
func TestHTTPLocked(t *testing.T) {
	dir := t.TempDir()
	m, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.EnsureDefaultSelf(); err != nil {
		t.Fatal(err)
	}
	m.SetHTTPLocked()
	st := m.Status()
	if st.Mode != ModeOff || st.Active || !st.CLILocked || !st.CLIHTTP {
		t.Fatalf("locked status: %+v", st)
	}
	if m.Active() {
		t.Fatal("locked manager reports HTTPS active")
	}
	if _, err := m.Apply(ApplyRequest{Mode: ModeSelf}); err == nil || !strings.Contains(err.Error(), "-http") {
		t.Fatalf("apply while locked: %v", err)
	}
	if _, err := m.GetCertificate(&tls.ClientHelloInfo{}); err == nil {
		t.Fatal("locked manager serves a certificate")
	}
	if on, err := m.EnsureDefaultSelf(); err != nil || on {
		t.Fatalf("default while locked: on=%v err=%v", on, err)
	}
	// The saved configuration survived the locked run.
	m2, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	if st := m2.Status(); st.Mode != ModeSelf || !st.Active {
		t.Fatalf("after locked run: %+v", st)
	}
}

// flakyListener fails its first Accept calls with EMFILE.
type flakyListener struct {
	net.Listener
	fails int
}

func (f *flakyListener) Accept() (net.Conn, error) {
	if f.fails > 0 {
		f.fails--
		return nil, &net.OpError{Op: "accept", Net: "tcp", Err: os.NewSyscallError("accept", syscall.EMFILE)}
	}
	return f.Listener.Accept()
}

// Running out of descriptors for a moment does not stop the listener
// for good: it waits and accepts again.
func TestSniffListenerSurvivesTemporaryAcceptErrors(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &sniffListener{
		Listener: &flakyListener{Listener: ln, fails: 3}, timeout: 2 * time.Second,
		slots: make(chan struct{}, 2),
		conns: make(chan net.Conn), errs: make(chan error), done: make(chan struct{}),
	}
	go s.loop()
	defer s.Close()
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	c.Write([]byte("GET / HTTP/1.0\r\n\r\n"))
	select {
	case got := <-s.conns:
		got.Close()
	case err := <-s.errs:
		t.Fatalf("listener stopped on a temporary error: %v", err)
	case <-time.After(3 * time.Second):
		t.Fatal("no connection accepted after the temporary errors")
	}
}

// Strict HTTPS serves nothing over plain HTTP: a page is sent to HTTPS,
// a write is refused rather than forwarded. Compatible mode serves both,
// and the status says which of the two is running.
func TestStrictAndCompatibleHTTPS(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	h := m.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	call := func(method string) int {
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(method, "http://flow.lan/api/login", nil))
		return rr.Code
	}
	if st := m.Status(); !st.PlainHTTP {
		t.Fatalf("off: %+v", st)
	}
	st, err := m.Apply(ApplyRequest{Mode: ModeSelf})
	if err != nil || !st.PlainHTTP {
		t.Fatalf("compatible: %+v %v", st, err)
	}
	if call("POST") != 200 || call("GET") != 200 {
		t.Fatal("compatible mode refused plain HTTP")
	}
	st, err = m.Apply(ApplyRequest{Mode: ModeSelf, Redirect: true})
	if err != nil || st.PlainHTTP {
		t.Fatalf("strict: %+v %v", st, err)
	}
	if c := call("GET"); c != http.StatusTemporaryRedirect {
		t.Errorf("strict GET: %d", c)
	}
	if c := call("POST"); c != http.StatusForbidden {
		t.Errorf("strict POST: %d, want 403", c)
	}
}

// Strict HTTPS lets a plain-HTTP request through only when the caller's
// judgement says it reached a proxy over HTTPS; a forwarded-scheme header
// alone, from anyone, does not.
func TestStrictHTTPSAsksWhoToBelieve(t *testing.T) {
	m, err := NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Apply(ApplyRequest{Mode: ModeSelf, Redirect: true}); err != nil {
		t.Fatal(err)
	}
	h := m.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	call := func(addr string) int {
		r := httptest.NewRequest("POST", "http://flow.lan/api/login", nil)
		r.RemoteAddr = addr
		r.Header.Set("X-Forwarded-Proto", "https")
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, r)
		return rr.Code
	}
	if c := call("192.0.2.5:40000"); c != http.StatusForbidden {
		t.Errorf("no judgement set: forwarded scheme believed (%d)", c)
	}
	m.SetViaHTTPS(func(r *http.Request) bool {
		return strings.HasPrefix(r.RemoteAddr, "127.0.0.1:") && r.Header.Get("X-Forwarded-Proto") == "https"
	})
	if c := call("192.0.2.5:40000"); c != http.StatusForbidden {
		t.Errorf("peer not believed: %d, want 403", c)
	}
	if c := call("127.0.0.1:40000"); c != 200 {
		t.Errorf("peer believed: %d, want 200", c)
	}
}

// One source holding all of its places is refused more; another source
// still gets in and is served.
func TestSniffListenerPerSource(t *testing.T) {
	dir := t.TempDir()
	m, _ := NewManager(dir)
	if _, err := m.Apply(ApplyRequest{Mode: ModeSelf}); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &sniffListener{
		Listener: ln, conf: m.TLSConfig(), timeout: 5 * time.Second, handshakeTimeout: 5 * time.Second,
		slots: make(chan struct{}, 100), perSource: 2,
		conns: make(chan net.Conn), errs: make(chan error), done: make(chan struct{}),
	}
	go s.loop()
	defer s.Close()
	go func() {
		for {
			c, err := s.Accept()
			if err != nil {
				return
			}
			go func() { c.Write([]byte("ok")); c.Close() }()
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	dial := func(from string) (net.Conn, error) {
		d := net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(from)}, Timeout: 2 * time.Second}
		return d.Dial("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	}
	for range 2 {
		c, err := dial("127.0.0.1")
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
	}
	time.Sleep(100 * time.Millisecond)
	extra, err := dial("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	defer extra.Close()
	_ = extra.SetReadDeadline(time.Now().Add(2 * time.Second))
	if _, err := extra.Read(make([]byte, 1)); err == nil {
		t.Fatal("a third silent connection of one source was not refused")
	}
	other, err := dial("127.0.0.2")
	if err != nil {
		t.Skipf("no second loopback address here: %v", err)
	}
	defer other.Close()
	other.Write([]byte("G"))
	_ = other.SetReadDeadline(time.Now().Add(2 * time.Second))
	b := make([]byte, 2)
	if _, err := io.ReadFull(other, b); err != nil || string(b) != "ok" {
		t.Fatalf("another source was not served: %q %v", b, err)
	}
}

func TestSourceOf(t *testing.T) {
	for _, c := range []struct{ ip, want string }{
		{"192.0.2.7", "192.0.2.7"}, {"::ffff:192.0.2.7", "192.0.2.7"},
		{"2001:db8:1:2:aaaa::1", "2001:db8:1:2::"}, {"2001:db8:1:2:bbbb::9", "2001:db8:1:2::"},
	} {
		if got := sourceOf(&net.TCPAddr{IP: net.ParseIP(c.ip), Port: 1}); got != c.want {
			t.Errorf("%s: %s, want %s", c.ip, got, c.want)
		}
	}
}
