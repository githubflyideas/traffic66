package api

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/license"
	"github.com/githubflyideas/traffic66/internal/tlscert"
)

func sslCall(t *testing.T, s *Server) func(method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	h := s.Handler()
	return func(method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.SetBasicAuth("admin", "pw")
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
}

func uploadPair(t *testing.T) (certPEM, keyPEM string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "flow.example.com"},
		DNSNames:              []string{"flow.example.com"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(90 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})),
		string(pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb}))
}

// The gate, exactly: self-signed and uploaded certificates are free on
// an unregistered installation; only automatic (ACME) certificates
// answer 403 not_registered.
func TestSSLGateUnregistered(t *testing.T) {
	s, _ := billingServer(t)
	wire(s)
	s.License = nil
	s.Demo = false
	call := sslCall(t, s)

	if w := call("GET", "/api/ssl", ""); w.Code != 200 {
		t.Fatalf("GET /api/ssl unregistered: %d %s", w.Code, w.Body.String())
	}
	if w := call("POST", "/api/ssl", `{"mode":"self","sans":["flow.lan"]}`); w.Code != 200 {
		t.Fatalf("POST self unregistered: %d %s", w.Code, w.Body.String())
	}
	if w := call("GET", "/api/ssl/cert", ""); w.Code != 200 {
		t.Fatalf("GET cert unregistered: %d %s", w.Code, w.Body.String())
	}
	certPEM, keyPEM := uploadPair(t)
	body, _ := json.Marshal(map[string]string{"mode": "upload", "cert_pem": certPEM, "key_pem": keyPEM})
	if w := call("POST", "/api/ssl", string(body)); w.Code != 200 {
		t.Fatalf("POST upload unregistered: %d %s", w.Code, w.Body.String())
	}
	w := call("POST", "/api/ssl", `{"mode":"acme","domains":["flow.example.com"]}`)
	if w.Code != 403 || !strings.Contains(w.Body.String(), `"not_registered"`) {
		t.Fatalf("POST acme unregistered: %d %s", w.Code, w.Body.String())
	}
	// The refused ACME switch left the uploaded certificate serving.
	if w := call("GET", "/api/ssl", ""); !strings.Contains(w.Body.String(), `"mode":"upload"`) {
		t.Fatalf("state after refused acme: %s", w.Body.String())
	}
	if w := call("POST", "/api/ssl", `{"mode":"off"}`); w.Code != 200 {
		t.Fatalf("POST off unregistered: %d %s", w.Code, w.Body.String())
	}
}

func TestSSLLifecycle(t *testing.T) {
	s, _ := billingServer(t)
	wire(s)
	s.License = registeredAs(t, license.TierStandard).License
	call := sslCall(t, s)

	// Default is off
	w := call("GET", "/api/ssl", "")
	if w.Code != 200 {
		t.Fatalf("GET /api/ssl: %d %s", w.Code, w.Body.String())
	}
	var st tlscert.Status
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Mode != tlscert.ModeOff || st.Active {
		t.Fatalf("expected off/inactive, got %+v", st)
	}

	// Enable self-signed
	w = call("POST", "/api/ssl", `{"mode":"self","redirect":true,"sans":["mon.local"]}`)
	if w.Code != 200 {
		t.Fatalf("POST /api/ssl self: %d %s", w.Code, w.Body.String())
	}
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil {
		t.Fatal(err)
	}
	if st.Mode != tlscert.ModeSelf || !st.Active || !st.SelfSigned || !st.Redirect {
		t.Fatalf("unexpected status after self: %+v", st)
	}

	// Download cert PEM
	w = call("GET", "/api/ssl/cert", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "BEGIN CERTIFICATE") {
		t.Fatalf("GET /api/ssl/cert: %d %s", w.Code, w.Body.String())
	}

	// Invalid upload returns 400
	w = call("POST", "/api/ssl", `{"mode":"upload","cert_pem":"bad","key_pem":"bad"}`)
	if w.Code != 400 {
		t.Fatalf("expected 400 on invalid upload, got %d %s", w.Code, w.Body.String())
	}

	// Automatic certificates open once registered.
	w = call("POST", "/api/ssl", `{"mode":"acme","domains":["flow.example.com"],"email":"ops@example.com"}`)
	if w.Code != 200 {
		t.Fatalf("POST /api/ssl acme registered: %d %s", w.Code, w.Body.String())
	}

	// Turn off again
	w = call("POST", "/api/ssl", `{"mode":"off"}`)
	if w.Code != 200 {
		t.Fatalf("POST /api/ssl off: %d %s", w.Code, w.Body.String())
	}
}
