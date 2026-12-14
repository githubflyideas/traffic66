package tlscert

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeCA is a minimal ACME authority: it registers the account, takes
// an order, checks the HTTP-01 token really is served by the manager,
// and signs the CSR it is given.
type fakeCA struct {
	t    *testing.T
	base string // this server
	// challengeBase is where HTTP-01 tokens are fetched from: the
	// manager's own HTTP handler.
	challengeBase string
	caCert        *x509.Certificate
	caKey         *ecdsa.PrivateKey

	mu       sync.Mutex
	domains  []string
	valid    map[string]bool
	certPEM  []byte
	nonceSeq int
}

func newFakeCA(t *testing.T) (*fakeCA, *httptest.Server) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "fake CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	caCert, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeCA{t: t, caCert: caCert, caKey: key, valid: map[string]bool{}}
	srv := httptest.NewServer(http.HandlerFunc(f.handle))
	f.base = srv.URL
	t.Cleanup(srv.Close)
	return f, srv
}

func (f *fakeCA) payload(r *http.Request) map[string]any {
	body, _ := io.ReadAll(r.Body)
	var jws struct {
		Payload string `json:"payload"`
	}
	if err := json.Unmarshal(body, &jws); err != nil || jws.Payload == "" {
		return map[string]any{}
	}
	raw, err := base64.RawURLEncoding.DecodeString(jws.Payload)
	if err != nil {
		return map[string]any{}
	}
	out := map[string]any{}
	_ = json.Unmarshal(raw, &out)
	return out
}

func (f *fakeCA) handle(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.nonceSeq++
	nonce := fmt.Sprintf("nonce-%d", f.nonceSeq)
	f.mu.Unlock()
	w.Header().Set("Replay-Nonce", nonce)
	writeJSON := func(code int, v any) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(code)
		_ = json.NewEncoder(w).Encode(v)
	}
	switch {
	case r.URL.Path == "/directory":
		writeJSON(200, map[string]any{
			"newNonce":   f.base + "/nonce",
			"newAccount": f.base + "/account",
			"newOrder":   f.base + "/order",
		})
	case r.URL.Path == "/nonce":
		w.WriteHeader(200)
	case r.URL.Path == "/account":
		f.payload(r)
		w.Header().Set("Location", f.base+"/account/1")
		writeJSON(201, map[string]any{"status": "valid"})
	case r.URL.Path == "/order":
		p := f.payload(r)
		f.mu.Lock()
		f.domains = nil
		var authzs []string
		var idents []any
		for i, id := range p["identifiers"].([]any) {
			domain := id.(map[string]any)["value"].(string)
			f.domains = append(f.domains, domain)
			authzs = append(authzs, fmt.Sprintf("%s/authz/%d", f.base, i))
			idents = append(idents, map[string]any{"type": "dns", "value": domain})
		}
		f.mu.Unlock()
		w.Header().Set("Location", f.base+"/order/1")
		writeJSON(201, map[string]any{
			"status": "pending", "identifiers": idents,
			"authorizations": authzs, "finalize": f.base + "/finalize/1",
		})
	case strings.HasPrefix(r.URL.Path, "/authz/"):
		f.payload(r)
		var i int
		fmt.Sscanf(r.URL.Path, "/authz/%d", &i)
		f.mu.Lock()
		domain := f.domains[i]
		status := "pending"
		if f.valid[domain] {
			status = "valid"
		}
		f.mu.Unlock()
		writeJSON(200, map[string]any{
			"status":     status,
			"identifier": map[string]any{"type": "dns", "value": domain},
			"challenges": []any{
				map[string]any{"type": "http-01", "url": fmt.Sprintf("%s/chal/%d", f.base, i), "token": fmt.Sprintf("tok%d", i), "status": status},
				map[string]any{"type": "tls-alpn-01", "url": fmt.Sprintf("%s/chal/%d", f.base, i), "token": fmt.Sprintf("tok%d", i), "status": status},
			},
		})
	case strings.HasPrefix(r.URL.Path, "/chal/"):
		f.payload(r)
		var i int
		fmt.Sscanf(r.URL.Path, "/chal/%d", &i)
		token := fmt.Sprintf("tok%d", i)
		// The proof: the token is really served by the manager.
		resp, err := http.Get(f.challengeBase + "/.well-known/acme-challenge/" + token)
		if err != nil {
			f.t.Errorf("fetch challenge: %v", err)
		} else {
			body, _ := io.ReadAll(resp.Body)
			resp.Body.Close()
			if !strings.HasPrefix(string(body), token+".") {
				f.t.Errorf("challenge body = %q, want key authorization for %s", body, token)
			}
		}
		f.mu.Lock()
		f.valid[f.domains[i]] = true
		f.mu.Unlock()
		writeJSON(200, map[string]any{"type": "http-01", "url": f.base + r.URL.Path, "token": token, "status": "valid"})
	case r.URL.Path == "/order/1":
		f.payload(r)
		f.mu.Lock()
		ready := len(f.domains) > 0
		var authzs, idents []any
		for i, d := range f.domains {
			if !f.valid[d] {
				ready = false
			}
			authzs = append(authzs, fmt.Sprintf("%s/authz/%d", f.base, i))
			idents = append(idents, map[string]any{"type": "dns", "value": d})
		}
		issued := f.certPEM != nil
		f.mu.Unlock()
		status := "pending"
		if issued {
			status = "valid"
		} else if ready {
			status = "ready"
		}
		w.Header().Set("Location", f.base+"/order/1")
		writeJSON(200, map[string]any{
			"status": status, "identifiers": idents, "authorizations": authzs,
			"finalize": f.base + "/finalize/1", "certificate": f.base + "/cert/1",
		})
	case r.URL.Path == "/finalize/1":
		p := f.payload(r)
		csrDER, err := base64.RawURLEncoding.DecodeString(p["csr"].(string))
		if err != nil {
			f.t.Errorf("csr decode: %v", err)
		}
		csr, err := x509.ParseCertificateRequest(csrDER)
		if err != nil {
			f.t.Errorf("csr parse: %v", err)
		}
		leaf := &x509.Certificate{
			SerialNumber:          big.NewInt(2),
			Subject:               csr.Subject,
			DNSNames:              csr.DNSNames,
			NotBefore:             time.Now().Add(-time.Hour),
			NotAfter:              time.Now().Add(90 * 24 * time.Hour),
			KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
			ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
			BasicConstraintsValid: true,
		}
		der, err := x509.CreateCertificate(rand.Reader, leaf, f.caCert, csr.PublicKey, f.caKey)
		if err != nil {
			f.t.Errorf("sign leaf: %v", err)
		}
		f.mu.Lock()
		f.certPEM = append(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
			pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: f.caCert.Raw})...)
		f.mu.Unlock()
		w.Header().Set("Location", f.base+"/order/1")
		writeJSON(200, map[string]any{
			"status": "valid", "finalize": f.base + "/finalize/1",
			"certificate": f.base + "/cert/1",
		})
	case r.URL.Path == "/cert/1":
		f.payload(r)
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/pem-certificate-chain")
		_, _ = w.Write(f.certPEM)
	default:
		f.t.Errorf("fake CA: unexpected %s %s", r.Method, r.URL.Path)
		w.WriteHeader(404)
	}
}

// The whole issuance against a local authority: order, HTTP-01 proof
// served by the manager, finalize, stored pair serving handshakes,
// and a fresh manager serving the stored pair at once.
func TestACMEIssuanceAgainstFakeCA(t *testing.T) {
	ca, caSrv := newFakeCA(t)
	old := acmeDirectoryURL
	acmeDirectoryURL = caSrv.URL + "/directory"
	defer func() { acmeDirectoryURL = old }()

	dir := t.TempDir()
	m, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	m.SetACMEAllowed(true)
	web := httptest.NewServer(m.HTTPHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "ok")
	})))
	defer web.Close()
	ca.challengeBase = web.URL

	st, err := m.Apply(ApplyRequest{Mode: ModeACME, Domains: []string{"flow.example.com"}, Email: "ops@example.com"})
	if err != nil || st.Mode != ModeACME {
		t.Fatalf("apply acme = %+v, err=%v", st, err)
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		st = m.Status()
		if st.Active {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("certificate never issued: %+v", st)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if len(st.Names) != 1 || st.Names[0] != "flow.example.com" || st.Fingerprint == "" {
		t.Fatalf("issued status = %+v", st)
	}
	if c, err := m.GetCertificate(&tls.ClientHelloInfo{ServerName: "flow.example.com"}); err != nil || c == nil {
		t.Fatalf("GetCertificate = %v, %v", c, err)
	}
	for _, name := range []string{CertFile, KeyFile, "account.key"} {
		if _, err := os.Stat(filepath.Join(dir, sslDirName, acmeDir, name)); err != nil {
			t.Fatalf("stored %s: %v", name, err)
		}
	}

	// A fresh manager serves the stored pair without the authority.
	acmeDirectoryURL = "http://127.0.0.1:1/directory"
	m2, err := NewManager(dir)
	if err != nil {
		t.Fatal(err)
	}
	m2.SetACMEAllowed(true)
	if st := m2.Status(); !st.Active {
		t.Fatalf("stored acme pair not active on reload: %+v", st)
	}
	if _, err := m2.Apply(ApplyRequest{Mode: ModeOff}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, sslDirName, acmeDir)); !os.IsNotExist(err) {
		t.Fatalf("acme cache still present after off: %v", err)
	}
}
