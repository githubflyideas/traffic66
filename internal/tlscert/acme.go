package tlscert

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"golang.org/x/crypto/acme"
)

// acmeDirectoryURL is the certificate authority. A variable so tests
// can point the manager at a local authority.
var acmeDirectoryURL = acme.LetsEncryptURL

// acmeManager obtains and renews an automatic certificate for a fixed
// set of domain names, speaking ACME (RFC 8555) through
// golang.org/x/crypto/acme. The account key and the issued pair are
// kept in the ssl/acme directory, so a restart serves the stored
// certificate at once and only talks to the authority when renewal is
// due. Challenges are answered on the web port itself: HTTP-01 on the
// plain-HTTP side, TLS-ALPN-01 on the TLS side, so ports 80 and 443
// of the domain both have to reach this port.
type acmeManager struct {
	dir     string
	domains []string
	email   string

	mu         sync.Mutex
	cert       *tls.Certificate
	leaf       *x509.Certificate
	httpTokens map[string]string           // challenge token -> key authorization
	tlsCerts   map[string]*tls.Certificate // domain -> TLS-ALPN-01 challenge certificate
	issuing    bool
	preferTLS  bool // alternate the challenge kind after a failure
	failures   int
	nextTry    time.Time
	lastErr    string

	ctx      context.Context
	cancel   context.CancelFunc
	stop     chan struct{}
	stopOnce sync.Once
}

func newACMEManager(dir string, cfg Config) (*acmeManager, error) {
	cacheDir := filepath.Join(dir, acmeDir)
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	a := &acmeManager{
		ctx: ctx, cancel: cancel,
		dir:        cacheDir,
		domains:    slices.Clone(cfg.Domains),
		email:      cfg.Email,
		httpTokens: map[string]string{},
		tlsCerts:   map[string]*tls.Certificate{},
		stop:       make(chan struct{}),
	}
	// A stored pair for these names serves immediately.
	if pair, err := tls.LoadX509KeyPair(filepath.Join(cacheDir, CertFile), filepath.Join(cacheDir, KeyFile)); err == nil {
		if leaf, err := leafOf(pair); err == nil && coversAll(leaf, a.domains) && time.Now().Before(leaf.NotAfter) {
			pair.Leaf = leaf
			a.cert, a.leaf = &pair, leaf
		}
	}
	go a.loop()
	return a, nil
}

func coversAll(leaf *x509.Certificate, domains []string) bool {
	for _, d := range domains {
		if !slices.Contains(leaf.DNSNames, d) {
			return false
		}
	}
	return true
}

func (a *acmeManager) close() {
	a.stopOnce.Do(func() {
		close(a.stop)
		a.cancel()
	})
}

// loop keeps the certificate current: an attempt now, then a check
// every few hours (renewal starts Renew before the end).
func (a *acmeManager) loop() {
	// A short wait first: switching straight back off (or a refused
	// commit) then never talks to the authority at all.
	select {
	case <-a.stop:
		return
	case <-time.After(2 * time.Second):
	}
	a.ensure()
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		select {
		case <-a.stop:
			return
		case <-t.C:
			a.ensure()
		}
	}
}

func (a *acmeManager) state() (cert *tls.Certificate, leaf *x509.Certificate, lastErr string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cert, a.leaf, a.lastErr
}

// certificate serves a TLS handshake: a TLS-ALPN-01 challenge
// certificate when the authority is checking, otherwise the issued
// pair. Without a pair yet it kicks off issuance and refuses, so the
// plain-HTTP side stays reachable while the first certificate is made.
func (a *acmeManager) certificate(h *tls.ClientHelloInfo) (*tls.Certificate, error) {
	name := strings.ToLower(h.ServerName)
	a.mu.Lock()
	if slices.Contains(h.SupportedProtos, "acme-tls/1") {
		if c, ok := a.tlsCerts[name]; ok {
			a.mu.Unlock()
			return c, nil
		}
	}
	cert, leaf := a.cert, a.leaf
	a.mu.Unlock()
	if cert == nil || leaf == nil || time.Until(leaf.NotAfter) < Renew {
		go a.ensure()
	}
	if cert == nil {
		return nil, errors.New("automatic certificate not issued yet")
	}
	return cert, nil
}

// serveChallenge answers an HTTP-01 challenge request, reporting
// whether the path was one.
func (a *acmeManager) serveChallenge(w http.ResponseWriter, r *http.Request) bool {
	const prefix = "/.well-known/acme-challenge/"
	if !strings.HasPrefix(r.URL.Path, prefix) {
		return false
	}
	token := strings.TrimPrefix(r.URL.Path, prefix)
	a.mu.Lock()
	keyAuth, ok := a.httpTokens[token]
	a.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return true
	}
	w.Header().Set("Content-Type", "text/plain")
	_, _ = w.Write([]byte(keyAuth))
	return true
}

// ensure issues or renews the certificate when it is missing or close
// to running out. One attempt runs at a time, and failures back off
// instead of hammering the authority.
func (a *acmeManager) ensure() {
	a.mu.Lock()
	if a.issuing || time.Now().Before(a.nextTry) {
		a.mu.Unlock()
		return
	}
	if a.cert != nil && a.leaf != nil && time.Until(a.leaf.NotAfter) >= Renew {
		a.mu.Unlock()
		return
	}
	a.issuing = true
	preferTLS := a.preferTLS
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(a.ctx, 3*time.Minute)
	err := a.issue(ctx, preferTLS)
	cancel()

	a.mu.Lock()
	a.issuing = false
	a.httpTokens = map[string]string{}
	a.tlsCerts = map[string]*tls.Certificate{}
	if err != nil {
		a.failures++
		a.preferTLS = !preferTLS
		a.lastErr = err.Error()
		backoff := time.Duration(1<<min(a.failures, 6)) * time.Minute
		a.nextTry = time.Now().Add(backoff)
	} else {
		a.failures = 0
		a.lastErr = ""
		a.nextTry = time.Time{}
	}
	a.mu.Unlock()
}

func (a *acmeManager) issue(ctx context.Context, preferTLS bool) error {
	client, err := a.client()
	if err != nil {
		return err
	}
	acct := &acme.Account{}
	if a.email != "" {
		acct.Contact = []string{"mailto:" + a.email}
	}
	if _, err := client.Register(ctx, acct, acme.AcceptTOS); err != nil && !errors.Is(err, acme.ErrAccountAlreadyExists) {
		// The account key is kept, so on later runs the account
		// already exists; that is not a failure.
		return fmt.Errorf("register with the certificate authority: %w", err)
	}
	order, err := client.AuthorizeOrder(ctx, acme.DomainIDs(a.domains...))
	if err != nil {
		return fmt.Errorf("order a certificate: %w", err)
	}
	for _, authzURL := range order.AuthzURLs {
		authz, err := client.GetAuthorization(ctx, authzURL)
		if err != nil {
			return err
		}
		if authz.Status == acme.StatusValid {
			continue
		}
		if err := a.answerChallenge(ctx, client, authz, preferTLS); err != nil {
			return err
		}
		if _, err := client.WaitAuthorization(ctx, authzURL); err != nil {
			return fmt.Errorf("prove %s: %w", authz.Identifier.Value, err)
		}
	}
	order, err = client.WaitOrder(ctx, order.URI)
	if err != nil {
		return err
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return err
	}
	csr, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{DNSNames: a.domains}, key)
	if err != nil {
		return err
	}
	der, _, err := client.CreateOrderCert(ctx, order.FinalizeURL, csr, true)
	if err != nil {
		return fmt.Errorf("finalise the certificate: %w", err)
	}
	var certPEM []byte
	for _, d := range der {
		certPEM = append(certPEM, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: d})...)
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return err
	}
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})
	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return err
	}
	leaf, err := leafOf(pair)
	if err != nil {
		return err
	}
	pair.Leaf = leaf
	if err := a.ctx.Err(); err != nil {
		return err
	}
	if err := atomicfile.WriteFile(filepath.Join(a.dir, KeyFile), keyPEM, 0o600); err != nil {
		return err
	}
	if err := atomicfile.WriteFile(filepath.Join(a.dir, CertFile), certPEM, 0o644); err != nil {
		return err
	}
	a.mu.Lock()
	a.cert, a.leaf = &pair, leaf
	a.mu.Unlock()
	return nil
}

// answerChallenge puts the proof for one authorization in place — the
// HTTP-01 token on the plain side or the TLS-ALPN-01 certificate on
// the TLS side — and tells the authority to check.
func (a *acmeManager) answerChallenge(ctx context.Context, client *acme.Client, authz *acme.Authorization, preferTLS bool) error {
	var httpChal, tlsChal *acme.Challenge
	for _, c := range authz.Challenges {
		switch c.Type {
		case "http-01":
			httpChal = c
		case "tls-alpn-01":
			tlsChal = c
		}
	}
	chosen := httpChal
	if preferTLS && tlsChal != nil {
		chosen = tlsChal
	}
	if chosen == nil {
		chosen = tlsChal
	}
	if chosen == nil {
		return fmt.Errorf("the authority offers no HTTP or TLS challenge for %s", authz.Identifier.Value)
	}
	if chosen.Type == "http-01" {
		keyAuth, err := client.HTTP01ChallengeResponse(chosen.Token)
		if err != nil {
			return err
		}
		a.mu.Lock()
		a.httpTokens[chosen.Token] = keyAuth
		a.mu.Unlock()
	} else {
		cert, err := client.TLSALPN01ChallengeCert(chosen.Token, authz.Identifier.Value)
		if err != nil {
			return err
		}
		a.mu.Lock()
		a.tlsCerts[strings.ToLower(authz.Identifier.Value)] = &cert
		a.mu.Unlock()
	}
	if _, err := client.Accept(ctx, chosen); err != nil {
		return fmt.Errorf("accept the %s challenge: %w", chosen.Type, err)
	}
	return nil
}

// client builds the ACME client around the kept account key, making
// the key on first use.
func (a *acmeManager) client() (*acme.Client, error) {
	path := filepath.Join(a.dir, "account.key")
	b, err := os.ReadFile(path)
	if err == nil {
		block, _ := pem.Decode(b)
		if block != nil {
			if key, err := x509.ParseECPrivateKey(block.Bytes); err == nil {
				return &acme.Client{Key: key, DirectoryURL: acmeDirectoryURL, UserAgent: "traffic66"}, nil
			}
		}
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, err
	}
	if err := atomicfile.WriteFile(path, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}), 0o600); err != nil {
		return nil, err
	}
	return &acme.Client{Key: key, DirectoryURL: acmeDirectoryURL, UserAgent: "traffic66"}, nil
}
