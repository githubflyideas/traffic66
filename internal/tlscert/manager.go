package tlscert

import (
	"bufio"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"net"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
)

const (
	ModeOff    = "off"
	ModeSelf   = "self"
	ModeUpload = "upload"
	ModeACME   = "acme"

	sslDirName = "ssl"
	configFile = "config.json"
	acmeDir    = "acme"

	maxSANs    = 32
	maxDomains = 16
)

// Config is persisted under <dataDir>/ssl/config.json.
type Config struct {
	Mode     string   `json:"mode"`
	Redirect bool     `json:"redirect,omitempty"`
	SANs     []string `json:"sans,omitempty"`
	Domains  []string `json:"domains,omitempty"`
	Email    string   `json:"email,omitempty"`
}

// ApplyRequest updates the UI SSL configuration.
type ApplyRequest struct {
	Mode     string   `json:"mode"`
	Redirect bool     `json:"redirect"`
	SANs     []string `json:"sans,omitempty"`
	Domains  []string `json:"domains,omitempty"`
	Email    string   `json:"email,omitempty"`
	CertPEM  string   `json:"cert_pem,omitempty"`
	KeyPEM   string   `json:"key_pem,omitempty"`
}

// Status describes the current UI HTTPS state.
type Status struct {
	Mode        string    `json:"mode"`
	Redirect    bool      `json:"redirect"`
	SANs        []string  `json:"sans,omitempty"`
	Domains     []string  `json:"domains,omitempty"`
	Email       string    `json:"email,omitempty"`
	CLILocked   bool      `json:"cli_locked,omitempty"`
	CLIHTTP     bool      `json:"cli_http,omitempty"`
	Active      bool      `json:"active"`
	SelfSigned  bool      `json:"self_signed,omitempty"`
	Names       []string  `json:"names,omitempty"`
	NotAfter    time.Time `json:"not_after,omitzero"`
	Fingerprint string    `json:"fingerprint,omitempty"`
	Error       string    `json:"error,omitempty"`
	// PlainHTTP says whether a request over plain HTTP is served as it
	// is. Off, it is answered only with a way to HTTPS (strict HTTPS:
	// Redirect on an active certificate, or a -tls listener, which
	// speaks nothing but TLS); on, HTTPS and HTTP are both served
	// (compatible: the default, so a fresh installation is not stuck
	// behind a browser warning it cannot click through).
	PlainHTTP bool `json:"plain_http"`
}

// Manager holds the active UI certificate and serves live updates without restart.
type Manager struct {
	dir string
	mu  sync.RWMutex
	cfg Config
	// cert and leaf are the self-signed or uploaded pair in use.
	cert *tls.Certificate
	leaf *x509.Certificate
	// cliCfg and cliInfo are the certificate the -tls flags supplied, when
	// they did: the page then only reports it.
	cliCfg    *tls.Config
	cliInfo   Info
	cliLocked bool
	// httpLocked is the -http flag: plain HTTP for this run, whatever
	// the page has saved. The saved configuration is left untouched,
	// so starting without -http brings it back.
	httpLocked bool
	// configured says a configuration file was there at startup (or
	// has been saved since): the choice is the user's, and the
	// fresh-install default must not override it.
	configured bool
	acmeMgr    *acmeManager
	// acmeAllowed is the registration gate for automatic certificates,
	// set by the caller from the licence state. Self-signed and uploaded
	// certificates are not gated.
	acmeAllowed bool
	lastErr     string
	// viaHTTPS judges whether a plain-HTTP request was made over HTTPS
	// to a proxy in front of us (SetViaHTTPS); nil believes no proxy.
	viaHTTPS func(*http.Request) bool
}

// SetViaHTTPS sets how strict HTTPS tells a request that reached a
// reverse proxy over HTTPS and came on to us in plain HTTP, which is
// let through, from a plain-HTTP request, which is redirected or
// refused. The caller decides which proxies are believed; until this
// is set, none is.
func (m *Manager) SetViaHTTPS(f func(*http.Request) bool) {
	m.mu.Lock()
	m.viaHTTPS = f
	m.mu.Unlock()
}

// NewManager initializes a Manager from dataDir/ssl. With no saved
// configuration it defaults to ModeOff (plain HTTP) until the caller
// asks for the fresh-install default with EnsureDefaultSelf. A saved
// ACME configuration is only activated once SetACMEAllowed reports a
// registered installation.
func NewManager(dataDir string) (*Manager, error) {
	m := &Manager{
		dir: filepath.Join(dataDir, sslDirName),
		cfg: Config{Mode: ModeOff},
	}
	b, err := os.ReadFile(filepath.Join(m.dir, configFile))
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return m, nil
		}
		return nil, err
	}
	m.configured = true
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		m.lastErr = err.Error()
		return m, nil
	}
	if cfg.Mode == "" {
		cfg.Mode = ModeOff
	}
	m.cfg = cfg
	switch cfg.Mode {
	case ModeSelf, ModeUpload:
		pair, leaf, err := m.loadPair()
		if err != nil {
			m.lastErr = err.Error()
		} else {
			m.cert, m.leaf = pair, leaf
		}
	case ModeACME:
		m.lastErr = "automatic certificates need a registered installation"
	}
	return m, nil
}

// SetACMEAllowed opens or closes the registration gate for automatic
// certificates. Opening it activates a saved ACME configuration;
// closing it deactivates one in use.
func (m *Manager) SetACMEAllowed(allowed bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.acmeAllowed = allowed
	if m.cliLocked || m.cfg.Mode != ModeACME {
		return
	}
	if !allowed {
		if m.acmeMgr != nil {
			m.acmeMgr.close()
		}
		m.acmeMgr = nil
		m.lastErr = "automatic certificates need a registered installation"
		return
	}
	if m.acmeMgr == nil {
		mgr, err := newACMEManager(m.dir, m.cfg)
		if err != nil {
			m.lastErr = err.Error()
			return
		}
		m.acmeMgr = mgr
		m.lastErr = ""
	}
}

// SetCLICert locks the manager to a certificate supplied via -tls / -tls-cert flags.
func (m *Manager) SetCLICert(cfg *tls.Config, info Info) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cliLocked = true
	m.cliCfg = cfg
	m.cliInfo = info
	m.cfg.Mode = ModeUpload
	if info.SelfSigned {
		m.cfg.Mode = ModeSelf
	}
	m.cfg.Redirect = true
	m.lastErr = ""
}

// SetHTTPLocked locks the manager to plain HTTP for this run (the
// -http flag), symmetric with SetCLICert: the page only reports it,
// and the saved configuration is not touched.
func (m *Manager) SetHTTPLocked() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.cliLocked = true
	m.httpLocked = true
	m.lastErr = ""
}

// EnsureDefaultSelf gives a fresh installation HTTPS from the first
// start: a self-signed certificate, no HTTP redirect (a redirect only
// pushes the first visitor into the browser warning sooner). It does
// nothing when a configuration was already saved — an installation
// that has been running plain HTTP keeps running it until its owner
// switches in the page. It reports whether it switched HTTPS on.
func (m *Manager) EnsureDefaultSelf() (bool, error) {
	m.mu.RLock()
	configured, locked := m.configured, m.cliLocked
	m.mu.RUnlock()
	if configured || locked {
		return false, nil
	}
	if _, err := m.Apply(ApplyRequest{Mode: ModeSelf, Redirect: false}); err != nil {
		return false, err
	}
	return true, nil
}

// SelfSigned reports whether HTTPS is served with a self-signed
// certificate, without the cost of a full Status.
func (m *Manager) SelfSigned() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	switch {
	case m.httpLocked:
		return false
	case m.cliLocked:
		return m.cliInfo.SelfSigned
	}
	return m.cfg.Mode == ModeSelf
}

// Status returns a snapshot of the SSL state.
func (m *Manager) Status() Status {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.statusUnlocked()
}

func (m *Manager) statusUnlocked() Status {
	st := Status{
		Mode:      m.cfg.Mode,
		Redirect:  m.cfg.Redirect,
		SANs:      slices.Clone(m.cfg.SANs),
		Domains:   slices.Clone(m.cfg.Domains),
		Email:     m.cfg.Email,
		CLILocked: m.cliLocked,
		Error:     m.lastErr,
	}
	if m.httpLocked {
		st.Mode = ModeOff
		st.Redirect = false
		st.CLIHTTP = true
		st.Error = ""
		st.PlainHTTP = true
		return st
	}
	if m.cliLocked {
		st.Active = true
		st.SelfSigned = m.cliInfo.SelfSigned
		st.Names = slices.Clone(m.cliInfo.Names)
		st.NotAfter = m.cliInfo.NotAfter
		st.Fingerprint = m.cliInfo.Fingerprint
		st.PlainHTTP = false // a -tls listener speaks only TLS
		return st
	}
	if m.cfg.Mode == ModeSelf || m.cfg.Mode == ModeUpload {
		st.Active = m.cert != nil
		st.SelfSigned = m.cfg.Mode == ModeSelf
		if m.leaf != nil {
			st.Names = certNames(m.leaf)
			st.NotAfter = m.leaf.NotAfter
			st.Fingerprint = certFingerprint(m.leaf)
		}
	} else if m.cfg.Mode == ModeACME {
		st.Names = slices.Clone(m.cfg.Domains)
		if m.acmeMgr != nil {
			cert, leaf, lastErr := m.acmeMgr.state()
			st.Active = cert != nil
			if leaf != nil {
				st.NotAfter = leaf.NotAfter
				st.Fingerprint = certFingerprint(leaf)
			}
			if st.Error == "" {
				st.Error = lastErr
			}
		}
	}
	st.PlainHTTP = !st.Active || !st.Redirect
	return st
}

// prepared is a fully validated new state, ready to commit: the files to
// write (name to contents and mode) and whether the stored key material
// goes away. Nothing in the manager or on disk changes until commit.
type prepared struct {
	cfg     Config
	cert    *tls.Certificate
	leaf    *x509.Certificate
	acmeMgr *acmeManager
	files   map[string]fileWrite
	wipe    bool // remove the stored certificate, key and ACME cache
}

type fileWrite struct {
	data []byte
	perm os.FileMode
}

// Apply validates and persists new SSL settings and hot-reloads the
// certificate. It is atomic: every input is checked and the new state
// prepared before anything changes, and if writing the files fails the
// previous files and state are restored, so a refused or failed Apply
// leaves the installation exactly as it was.
func (m *Manager) Apply(req ApplyRequest) (Status, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.httpLocked {
		return Status{}, errors.New("plain HTTP is locked by the command-line -http flag; start without it to change HTTPS here")
	}
	if m.cliLocked {
		return Status{}, errors.New("TLS certificate is locked by command-line -tls flags")
	}
	p, err := m.prepare(req)
	if err != nil {
		return Status{}, err
	}
	if err := m.commit(p); err != nil {
		if p.acmeMgr != nil {
			p.acmeMgr.close()
		}
		return Status{}, err
	}
	return m.statusUnlocked(), nil
}

func (m *Manager) prepare(req ApplyRequest) (prepared, error) {
	mode := strings.TrimSpace(req.Mode)
	if mode == "" {
		mode = ModeOff
	}
	switch mode {
	case ModeOff:
		return prepared{cfg: Config{Mode: ModeOff}, wipe: true}, nil
	case ModeSelf:
		sans, err := validateSANs(cleanList(req.SANs))
		if err != nil {
			return prepared{}, err
		}
		cfg := Config{Mode: ModeSelf, Redirect: req.Redirect, SANs: sans}
		// The pair in use stays when it is already the self-signed one
		// for these names and not close to running out.
		if m.cfg.Mode == ModeSelf && slices.Equal(sans, m.cfg.SANs) &&
			m.cert != nil && m.leaf != nil && time.Until(m.leaf.NotAfter) >= Renew {
			return prepared{cfg: cfg, cert: m.cert, leaf: m.leaf}, nil
		}
		pair, leaf, certPEM, keyPEM, err := makeSelfSigned(sans)
		if err != nil {
			return prepared{}, err
		}
		return prepared{cfg: cfg, cert: pair, leaf: leaf, files: map[string]fileWrite{
			KeyFile:  {keyPEM, 0o600},
			CertFile: {certPEM, 0o644},
		}}, nil
	case ModeUpload:
		cfg := Config{Mode: ModeUpload, Redirect: req.Redirect}
		certPEM := strings.TrimSpace(req.CertPEM)
		keyPEM := strings.TrimSpace(req.KeyPEM)
		if certPEM == "" && keyPEM == "" {
			// Only the redirect switch changes; the pair in use stays.
			if m.cfg.Mode == ModeUpload && m.cert != nil {
				return prepared{cfg: cfg, cert: m.cert, leaf: m.leaf}, nil
			}
			return prepared{}, errors.New("both certificate PEM and private key PEM are required")
		}
		if certPEM == "" || keyPEM == "" {
			return prepared{}, errors.New("both certificate PEM and private key PEM are required")
		}
		pair, leaf, err := checkUploadedPair(certPEM, keyPEM)
		if err != nil {
			return prepared{}, err
		}
		return prepared{cfg: cfg, cert: pair, leaf: leaf, files: map[string]fileWrite{
			KeyFile:  {[]byte(keyPEM + "\n"), 0o600},
			CertFile: {[]byte(certPEM + "\n"), 0o644},
		}}, nil
	case ModeACME:
		if !m.acmeAllowed {
			return prepared{}, ErrACMERegistered
		}
		domains, err := validateACMEDomains(cleanList(req.Domains))
		if err != nil {
			return prepared{}, err
		}
		email, err := validateEmail(req.Email)
		if err != nil {
			return prepared{}, err
		}
		cfg := Config{Mode: ModeACME, Redirect: req.Redirect, Domains: domains, Email: email}
		mgr, err := newACMEManager(m.dir, cfg)
		if err != nil {
			return prepared{}, err
		}
		return prepared{cfg: cfg, acmeMgr: mgr}, nil
	default:
		return prepared{}, fmt.Errorf("unknown SSL mode %q: use off, self, upload or acme", mode)
	}
}

// ErrACMERegistered is returned when automatic certificates are asked
// for on an installation that is not registered.
var ErrACMERegistered = errors.New("automatic certificates are a registered feature")

// commit writes the prepared files (the configuration last, so a crash
// mid-commit leaves the old configuration naming files that still work
// or are restored below), then swaps the state in. On any failure the
// previous files are put back and the state is untouched.
func (m *Manager) commit(p prepared) error {
	if err := os.MkdirAll(m.dir, 0o700); err != nil {
		return err
	}
	cfgJSON, err := json.MarshalIndent(p.cfg, "", "  ")
	if err != nil {
		return err
	}
	// Snapshot the files this commit may replace, for restoration.
	names := []string{configFile}
	for name := range p.files {
		names = append(names, name)
	}
	type snapshot struct {
		data []byte
		perm os.FileMode
		ok   bool
	}
	before := map[string]snapshot{}
	for _, name := range names {
		path := filepath.Join(m.dir, name)
		if b, err := os.ReadFile(path); err == nil {
			perm := os.FileMode(0o600)
			if st, err := os.Stat(path); err == nil {
				perm = st.Mode().Perm()
			}
			before[name] = snapshot{b, perm, true}
		}
	}
	restore := func() {
		for _, name := range names {
			path := filepath.Join(m.dir, name)
			if snap, ok := before[name]; ok {
				_ = atomicfile.WriteFile(path, snap.data, snap.perm)
			} else {
				_ = os.Remove(path)
			}
		}
	}
	// Key and certificate first, configuration last.
	for _, name := range []string{KeyFile, CertFile} {
		if fw, ok := p.files[name]; ok {
			if err := atomicfile.WriteFile(filepath.Join(m.dir, name), fw.data, fw.perm); err != nil {
				restore()
				return err
			}
		}
	}
	if err := atomicfile.WriteFile(filepath.Join(m.dir, configFile), append(cfgJSON, '\n'), 0o600); err != nil {
		restore()
		return err
	}
	if m.acmeMgr != nil && m.acmeMgr != p.acmeMgr {
		m.acmeMgr.close()
	}
	m.cfg = p.cfg
	m.configured = true
	m.cert = p.cert
	m.leaf = p.leaf
	m.acmeMgr = p.acmeMgr
	m.lastErr = ""
	if p.wipe {
		// HTTPS is off: the stored key material goes with it. A file
		// that cannot be removed is reported on the status, and
		// applying "off" again retries the removal.
		var errs []string
		for _, name := range []string{KeyFile, CertFile} {
			if err := os.Remove(filepath.Join(m.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				errs = append(errs, err.Error())
			}
		}
		if err := os.RemoveAll(filepath.Join(m.dir, acmeDir)); err != nil {
			errs = append(errs, err.Error())
		}
		if len(errs) > 0 {
			m.lastErr = "removing the stored certificate: " + strings.Join(errs, "; ")
		}
	}
	return nil
}

// Active reports whether HTTPS is currently enabled.
func (m *Manager) Active() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return !m.httpLocked && (m.cliLocked || m.acmeActiveLocked() || ((m.cfg.Mode == ModeSelf || m.cfg.Mode == ModeUpload) && m.cert != nil))
}

// acmeActiveLocked reports an issued automatic certificate in use.
func (m *Manager) acmeActiveLocked() bool {
	if m.cfg.Mode != ModeACME || m.acmeMgr == nil {
		return false
	}
	cert, _, _ := m.acmeMgr.state()
	return cert != nil
}

// TLSConfig returns a dynamic tls.Config that serves the active certificate.
func (m *Manager) TLSConfig() *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12,
		NextProtos: []string{"h2", "http/1.1", "acme-tls/1"},
		CipherSuites: []uint16{
			tls.TLS_ECDHE_ECDSA_WITH_AES_128_GCM_SHA256, tls.TLS_ECDHE_RSA_WITH_AES_128_GCM_SHA256,
			tls.TLS_ECDHE_ECDSA_WITH_AES_256_GCM_SHA384, tls.TLS_ECDHE_RSA_WITH_AES_256_GCM_SHA384,
			tls.TLS_ECDHE_ECDSA_WITH_CHACHA20_POLY1305, tls.TLS_ECDHE_RSA_WITH_CHACHA20_POLY1305,
		},
		GetCertificate: m.GetCertificate,
	}
}

// GetCertificate serves the active UI certificate to TLS handshakes.
func (m *Manager) GetCertificate(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
	m.mu.RLock()
	if m.httpLocked {
		m.mu.RUnlock()
		return nil, errors.New("HTTPS is disabled by the -http flag")
	}
	cli := m.cliLocked
	cliCfg := m.cliCfg
	mode := m.cfg.Mode
	cert := m.cert
	leaf := m.leaf
	acmeMgr := m.acmeMgr
	m.mu.RUnlock()

	if cli && cliCfg != nil {
		if cliCfg.GetCertificate != nil {
			return cliCfg.GetCertificate(h)
		}
		if len(cliCfg.Certificates) > 0 {
			return &cliCfg.Certificates[0], nil
		}
		return nil, errors.New("no TLS certificate configured")
	}
	switch mode {
	case ModeSelf:
		if cert == nil || leaf == nil || time.Until(leaf.NotAfter) < Renew {
			cert = m.renewSelfSigned()
		}
		if cert == nil {
			return nil, errors.New("self-signed certificate unavailable")
		}
		return cert, nil
	case ModeUpload:
		if cert == nil {
			return nil, errors.New("uploaded certificate unavailable")
		}
		return cert, nil
	case ModeACME:
		if acmeMgr != nil {
			return acmeMgr.certificate(h)
		}
		return nil, errors.New("ACME manager unavailable")
	default:
		return nil, errors.New("HTTPS is disabled")
	}
}

// renewSelfSigned replaces a self-signed certificate that is close to
// running out. Concurrent handshakes share the one renewal under the
// lock; a failed renewal keeps serving the certificate in use.
func (m *Manager) renewSelfSigned() *tls.Certificate {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.cfg.Mode != ModeSelf {
		return m.cert
	}
	if m.cert != nil && m.leaf != nil && time.Until(m.leaf.NotAfter) >= Renew {
		return m.cert // another handshake renewed it first
	}
	pair, leaf, certPEM, keyPEM, err := makeSelfSigned(m.cfg.SANs)
	if err != nil {
		m.lastErr = err.Error()
		return m.cert
	}
	p := prepared{cfg: m.cfg, cert: pair, leaf: leaf, files: map[string]fileWrite{
		KeyFile:  {keyPEM, 0o600},
		CertFile: {certPEM, 0o644},
	}}
	if err := m.commit(p); err != nil {
		m.lastErr = err.Error()
		return m.cert
	}
	return m.cert
}

// HTTPHandler handles ACME HTTP-01 challenges and optional HTTP -> HTTPS
// redirects. The redirect is 307, never 308: a permanent redirect is
// cached by browsers, and switching HTTPS off again would leave them
// knocking on a TLS port that no longer answers.
func (m *Manager) HTTPHandler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.mu.RLock()
		mode := m.cfg.Mode
		redirect := m.cfg.Redirect
		httpLocked := m.httpLocked
		active := !httpLocked && (m.cliLocked || m.acmeActiveLocked() || ((mode == ModeSelf || mode == ModeUpload) && m.cert != nil))
		acmeMgr := m.acmeMgr
		viaHTTPS := m.viaHTTPS
		m.mu.RUnlock()

		if !httpLocked && mode == ModeACME && acmeMgr != nil && acmeMgr.serveChallenge(w, r) {
			return
		}
		if active && redirect && r.TLS == nil && (viaHTTPS == nil || !viaHTTPS(r)) {
			// Strict HTTPS: nothing is served over plain HTTP. A page
			// is sent to its HTTPS address; anything else (a sign-in,
			// an API write) is refused rather than redirected, so a
			// client is not taught to send its body in clear and have
			// it forwarded.
			if r.Method == http.MethodGet || r.Method == http.MethodHead {
				http.Redirect(w, r, "https://"+r.Host+r.URL.RequestURI(), http.StatusTemporaryRedirect)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"this server accepts only HTTPS","code":"https_required"}` + "\n"))
			return
		}
		next.ServeHTTP(w, r)
	})
}

// CertPEM returns the current PEM certificate file bytes.
func (m *Manager) CertPEM() ([]byte, error) {
	m.mu.RLock()
	if m.httpLocked {
		m.mu.RUnlock()
		return nil, errors.New("no downloadable certificate: plain HTTP is locked by the -http flag")
	}
	cli := m.cliLocked
	cliPath := m.cliInfo.CertPath
	mode := m.cfg.Mode
	m.mu.RUnlock()
	if cli && cliPath != "" {
		return os.ReadFile(cliPath)
	}
	if mode != ModeSelf && mode != ModeUpload {
		return nil, errors.New("no downloadable certificate in current mode")
	}
	return os.ReadFile(filepath.Join(m.dir, CertFile))
}

func (m *Manager) loadPair() (*tls.Certificate, *x509.Certificate, error) {
	pair, err := tls.LoadX509KeyPair(filepath.Join(m.dir, CertFile), filepath.Join(m.dir, KeyFile))
	if err != nil {
		return nil, nil, err
	}
	leaf, err := leafOf(pair)
	if err != nil {
		return nil, nil, err
	}
	pair.Leaf = leaf
	return &pair, leaf, nil
}

// makeSelfSigned builds a fresh self-signed pair for the names, in
// memory only: the caller decides when the files are written.
func makeSelfSigned(sans []string) (*tls.Certificate, *x509.Certificate, []byte, []byte, error) {
	pk, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 127))
	if err != nil {
		return nil, nil, nil, nil, err
	}
	now := time.Now()
	dnsNames := []string{"localhost"}
	ips := []net.IP{net.ParseIP("127.0.0.1"), net.ParseIP("::1")}
	if host, err := os.Hostname(); err == nil && host != "" {
		if name, err := validateDNSName(host, true); err == nil && !slices.Contains(dnsNames, name) {
			dnsNames = append(dnsNames, name)
		}
	}
	for _, s := range sans {
		if ip := net.ParseIP(s); ip != nil {
			if !slices.ContainsFunc(ips, ip.Equal) {
				ips = append(ips, ip)
			}
		} else if !slices.Contains(dnsNames, s) {
			dnsNames = append(dnsNames, s)
		}
	}
	tmpl := &x509.Certificate{
		SerialNumber:          serial,
		Subject:               pkix.Name{CommonName: "Traffic66", Organization: []string{"Traffic66 self-signed"}},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(Life),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dnsNames,
		IPAddresses:           ips,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &pk.PublicKey, pk)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	kb, err := x509.MarshalECPrivateKey(pk)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	pair.Leaf = leaf
	return &pair, leaf, certPEM, keyPEM, nil
}

// checkUploadedPair checks an uploaded pair the way a browser would
// meet it: the key matches, the certificate is in its validity window
// now, it is a server certificate (not a CA, not client-only), and it
// names something.
func checkUploadedPair(certPEM, keyPEM string) (*tls.Certificate, *x509.Certificate, error) {
	pair, err := tls.X509KeyPair([]byte(certPEM), []byte(keyPEM))
	if err != nil {
		return nil, nil, fmt.Errorf("invalid certificate or key pair: %w", err)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil {
		return nil, nil, fmt.Errorf("parse certificate: %w", err)
	}
	now := time.Now()
	if now.Before(leaf.NotBefore) {
		return nil, nil, fmt.Errorf("certificate is not valid before %s", leaf.NotBefore.Format(time.DateOnly))
	}
	if now.After(leaf.NotAfter) {
		return nil, nil, fmt.Errorf("certificate expired on %s", leaf.NotAfter.Format(time.DateOnly))
	}
	if leaf.IsCA {
		return nil, nil, errors.New("this is a CA certificate; upload the server certificate it issued, with its chain")
	}
	if len(leaf.ExtKeyUsage) > 0 &&
		!slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageServerAuth) &&
		!slices.Contains(leaf.ExtKeyUsage, x509.ExtKeyUsageAny) {
		return nil, nil, errors.New("certificate is not for server authentication (its extended key usage does not include serverAuth)")
	}
	if leaf.KeyUsage != 0 &&
		leaf.KeyUsage&(x509.KeyUsageDigitalSignature|x509.KeyUsageKeyEncipherment) == 0 {
		return nil, nil, errors.New("certificate key usage allows neither digital signature nor key encipherment, so it cannot serve TLS")
	}
	if len(leaf.DNSNames) == 0 && len(leaf.IPAddresses) == 0 {
		return nil, nil, errors.New("certificate names no host or address (no subject alternative names); browsers would refuse it for every name")
	}
	pair.Leaf = leaf
	return &pair, leaf, nil
}

func cleanList(in []string) []string {
	var out []string
	for _, raw := range in {
		for _, part := range strings.Split(raw, ",") {
			s := strings.TrimSpace(part)
			if s != "" && !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
	}
	return out
}

// validateSANs checks the extra names for a self-signed certificate:
// host names (a wildcard is allowed) or IP addresses. A form that
// cannot be right is refused plainly; a form that is nearly right is
// refused with the likely correction named, never silently rewritten.
func validateSANs(in []string) ([]string, error) {
	if len(in) > maxSANs {
		return nil, fmt.Errorf("at most %d extra names", maxSANs)
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		name, err := validateSAN(s)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out, nil
}

func validateSAN(s string) (string, error) {
	if ip := net.ParseIP(s); ip != nil {
		return ip.String(), nil
	}
	if strings.Contains(s, "://") {
		return validateDNSName(s, true)
	}
	if strings.Contains(s, "/") {
		if ip, _, err := net.ParseCIDR(s); err == nil {
			return "", fmt.Errorf("%q is a network; a certificate names one address — did you mean %q?", s, ip.String())
		}
		return "", fmt.Errorf("%q is not a host name or an IP address", s)
	}
	if strings.Contains(s, "%") {
		return "", fmt.Errorf("%q carries an interface zone, which a certificate cannot name — did you mean %q?", s, strings.SplitN(s, "%", 2)[0])
	}
	if looksLikeIPv4(s) {
		return "", fmt.Errorf("%q is not a valid IPv4 address (each part is 0–255)", s)
	}
	return validateDNSName(s, true)
}

// validateACMEDomains checks the names an automatic certificate is
// asked for: public host names the authority can reach. A LAN name is
// refused with the mode that fits it named instead.
func validateACMEDomains(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, errors.New("at least one domain name is required for automatic ACME certificates")
	}
	if len(in) > maxDomains {
		return nil, fmt.Errorf("at most %d domain names", maxDomains)
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		if net.ParseIP(s) != nil || looksLikeIPv4(s) {
			return nil, fmt.Errorf("%q is an IP address; automatic certificates are issued for domain names — use a self-signed or uploaded certificate for an address", s)
		}
		if strings.HasPrefix(s, "*.") {
			return nil, fmt.Errorf("wildcard %q cannot be proved over HTTP or TLS-ALPN — did you mean %q, or use an uploaded certificate for the wildcard?", s, strings.TrimPrefix(s, "*."))
		}
		name, err := validateDNSName(s, false)
		if err != nil {
			return nil, err
		}
		labels := strings.Split(name, ".")
		tld := labels[len(labels)-1]
		if len(labels) < 2 || slices.Contains([]string{"local", "lan", "home", "internal", "intranet", "corp", "localhost"}, tld) {
			return nil, fmt.Errorf("%q is not a public domain name the certificate authority can reach — use a self-signed certificate for LAN names", s)
		}
		if !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	return out, nil
}

// validateEmail checks the optional ACME contact address: one bare
// address, or empty.
func validateEmail(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "", nil
	}
	addr, err := mail.ParseAddress(s)
	if err != nil {
		return "", fmt.Errorf("%q is not an email address — write it like admin@example.com", s)
	}
	if addr.Address != s {
		return "", fmt.Errorf("write the bare address only — did you mean %q?", addr.Address)
	}
	local, domain, ok := strings.Cut(s, "@")
	if !ok || local == "" || strings.Contains(domain, "@") {
		return "", fmt.Errorf("%q is not an email address — write it like admin@example.com", s)
	}
	name, err := validateDNSName(domain, false)
	if err != nil || !strings.Contains(name, ".") {
		return "", fmt.Errorf("%q is not an email address — write it like admin@example.com", s)
	}
	return local + "@" + name, nil
}

// validateDNSName checks one host name and returns it lower-cased,
// without a trailing dot. Near-misses (a scheme, a port, an underscore)
// are refused with the correction named.
func validateDNSName(s string, allowWildcard bool) (string, error) {
	orig := s
	if i := strings.Index(s, "://"); i >= 0 {
		rest := s[i+3:]
		rest = strings.SplitN(rest, "/", 2)[0]
		return "", fmt.Errorf("%q is a URL; a certificate names a host — did you mean %q?", orig, rest)
	}
	if strings.ContainsAny(s, " \t") {
		return "", fmt.Errorf("%q contains a space; host names have none", orig)
	}
	if host, port, err := net.SplitHostPort(s); err == nil {
		return "", fmt.Errorf("%q carries port %s; a certificate names a host — did you mean %q?", orig, port, host)
	}
	if strings.Contains(s, "_") {
		return "", fmt.Errorf("%q contains an underscore, which host names cannot — did you mean %q?", orig, strings.ReplaceAll(s, "_", "-"))
	}
	s = strings.ToLower(strings.TrimSuffix(s, "."))
	wild := strings.HasPrefix(s, "*.")
	if wild {
		if !allowWildcard {
			return "", fmt.Errorf("wildcard %q is not allowed here", orig)
		}
		s = s[2:]
	} else if strings.Contains(s, "*") {
		return "", fmt.Errorf("%q: a wildcard is written *.example.com", orig)
	}
	if s == "" || len(s) > 253 {
		return "", fmt.Errorf("%q is not a host name", orig)
	}
	labels := strings.Split(s, ".")
	for _, l := range labels {
		if l == "" || len(l) > 63 {
			return "", fmt.Errorf("%q is not a host name (empty or over-long part)", orig)
		}
		for _, c := range l {
			if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
				return "", fmt.Errorf("%q is not a host name: %q cannot appear in one", orig, string(c))
			}
		}
		if strings.HasPrefix(l, "-") || strings.HasSuffix(l, "-") {
			return "", fmt.Errorf("%q is not a host name (a part starts or ends with a hyphen)", orig)
		}
	}
	if wild {
		return "*." + s, nil
	}
	return s, nil
}

// looksLikeIPv4 reports a string of digits and dots that was meant as
// an IPv4 address but is not a valid one.
func looksLikeIPv4(s string) bool {
	if !strings.Contains(s, ".") {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c == '.') {
			return false
		}
	}
	return true
}

func certNames(c *x509.Certificate) []string {
	var names []string
	for _, d := range c.DNSNames {
		if !slices.Contains(names, d) {
			names = append(names, d)
		}
	}
	for _, ip := range c.IPAddresses {
		s := ip.String()
		if !slices.Contains(names, s) {
			names = append(names, s)
		}
	}
	return names
}

func certFingerprint(c *x509.Certificate) string {
	sum := sha256.Sum256(c.Raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// SniffListener serves TLS and plain HTTP connections on one port, so
// HTTPS can be switched on and off in the page without a restart or a
// second port: the first byte decides (0x16 opens a TLS handshake).
// Classification is bounded three times over: at most maxSniffing
// connections are being classified at once, at most maxSniffingPerSource
// of them from one source (one IPv4 address, or one IPv6 /64), and each
// classification and each TLS handshake carries a deadline. A connection
// past a bound is refused at once rather than queued, so one source of
// silent or slow connections cannot take the places of everyone else.
func SniffListener(l net.Listener, conf *tls.Config, timeout time.Duration) net.Listener {
	s := &sniffListener{
		Listener:         l,
		conf:             conf,
		timeout:          timeout,
		handshakeTimeout: 10 * time.Second,
		slots:            make(chan struct{}, maxSniffing),
		perSource:        maxSniffingPerSource,
		conns:            make(chan net.Conn),
		errs:             make(chan error),
		done:             make(chan struct{}),
	}
	go s.loop()
	return s
}

// maxSniffing bounds the connections being classified at once, and
// maxSniffingPerSource those of one source. A browser opens a few
// connections at a time and each is classified within milliseconds, so
// even many users behind one address stay far below the second.
const (
	maxSniffing          = 4096
	maxSniffingPerSource = 64
)

type sniffListener struct {
	net.Listener
	conf             *tls.Config
	timeout          time.Duration
	handshakeTimeout time.Duration
	slots            chan struct{}
	perSource        int // 0: no bound per source
	srcMu            sync.Mutex
	sources          map[string]int // connections being classified, by source
	conns            chan net.Conn
	errs             chan error
	done             chan struct{}
	once             sync.Once
}

func (s *sniffListener) loop() {
	var delay time.Duration
	for {
		c, err := s.Listener.Accept()
		if err != nil {
			// Out of file descriptors and the like pass: wait and accept
			// again, as net/http does, rather than stop serving for good.
			if acceptRetryable(err) {
				if delay == 0 {
					delay = 5 * time.Millisecond
				} else if delay *= 2; delay > time.Second {
					delay = time.Second
				}
				select {
				case <-time.After(delay):
					continue
				case <-s.done:
					return
				}
			}
			select {
			case s.errs <- err:
			case <-s.done:
			}
			return
		}
		delay = 0
		src := sourceOf(c.RemoteAddr())
		if !s.take(src) {
			// this source holds all the places it may: refuse it
			// now, and leave the others to everyone else
			_ = c.Close()
			continue
		}
		select {
		case s.slots <- struct{}{}:
			go s.classify(c, src)
		default:
			// Every classification place is taken: refuse this
			// connection now instead of piling up goroutines
			// behind silent senders.
			s.give(src)
			_ = c.Close()
		}
	}
}

// acceptRetryable says whether an Accept error is one that passes: a
// temporary one, or the descriptor limits and an aborted connection.
func acceptRetryable(err error) bool {
	if errors.Is(err, net.ErrClosed) {
		return false
	}
	if errors.Is(err, syscall.EMFILE) || errors.Is(err, syscall.ENFILE) ||
		errors.Is(err, syscall.ECONNABORTED) || errors.Is(err, syscall.ENOBUFS) || errors.Is(err, syscall.ENOMEM) {
		return true
	}
	var ne interface{ Temporary() bool }
	return errors.As(err, &ne) && ne.Temporary()
}

// sourceOf is the source a connection is counted under: its address,
// or the /64 an IPv6 address is in, since one host can hold a whole /64.
func sourceOf(a net.Addr) string {
	ta, ok := a.(*net.TCPAddr)
	if !ok {
		return a.String()
	}
	if ip4 := ta.IP.To4(); ip4 != nil {
		return ip4.String()
	}
	return ta.IP.Mask(net.CIDRMask(64, 128)).String()
}

// take counts one more connection of src being classified, unless src
// already has perSource of them.
func (s *sniffListener) take(src string) bool {
	if s.perSource <= 0 {
		return true
	}
	s.srcMu.Lock()
	defer s.srcMu.Unlock()
	if s.sources == nil {
		s.sources = map[string]int{}
	}
	if s.sources[src] >= s.perSource {
		return false
	}
	s.sources[src]++
	return true
}

func (s *sniffListener) give(src string) {
	if s.perSource <= 0 {
		return
	}
	s.srcMu.Lock()
	defer s.srcMu.Unlock()
	if s.sources[src]--; s.sources[src] <= 0 {
		delete(s.sources, src)
	}
}

func (s *sniffListener) classify(c net.Conn, src string) {
	defer func() { <-s.slots; s.give(src) }()
	if s.timeout > 0 {
		_ = c.SetReadDeadline(time.Now().Add(s.timeout))
	}
	br := bufio.NewReader(c)
	b, err := br.Peek(1)
	if err != nil {
		_ = c.Close()
		return
	}
	pc := &peekConn{Conn: c, r: br}
	var out net.Conn = pc
	if b[0] == 0x16 { // TLS handshake record
		tc := tls.Server(pc, s.conf)
		// The handshake runs here, under its own deadline, not
		// whenever the HTTP server gets to the connection.
		ctx := context.Background()
		cancel := func() {}
		if s.handshakeTimeout > 0 {
			ctx, cancel = context.WithTimeout(ctx, s.handshakeTimeout)
			_ = c.SetDeadline(time.Now().Add(s.handshakeTimeout))
		}
		err := tc.HandshakeContext(ctx)
		cancel()
		if err != nil {
			_ = c.Close()
			return
		}
		out = tc
	}
	_ = c.SetDeadline(time.Time{})
	select {
	case s.conns <- out:
	case <-s.done:
		_ = out.Close()
	}
}

func (s *sniffListener) Accept() (net.Conn, error) {
	select {
	case c := <-s.conns:
		return c, nil
	case err := <-s.errs:
		return nil, err
	case <-s.done:
		return nil, net.ErrClosed
	}
}

func (s *sniffListener) Close() error {
	s.once.Do(func() { close(s.done) })
	return s.Listener.Close()
}

type peekConn struct {
	net.Conn
	r *bufio.Reader
}

func (c *peekConn) Read(p []byte) (int, error) { return c.r.Read(p) }
