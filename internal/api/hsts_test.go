package api

import (
	"crypto/tls"
	"net/http/httptest"
	"testing"

	"github.com/githubflyideas/traffic66/internal/tlscert"
)

// HSTS is sent only over TLS with a trusted certificate, and for a day:
// HTTPS can be switched off in the page, and a year's pin would keep the
// browsers that saw it out. A self-signed certificate is never pinned.
func TestHSTSOnlyForTrustedCertificates(t *testing.T) {
	get := func(s *Server, tlsOn bool) string {
		r := httptest.NewRequest("GET", "/api/status", nil)
		if tlsOn {
			r.TLS = &tls.ConnectionState{}
		}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		return w.Header().Get("Strict-Transport-Security")
	}
	if h := get(&Server{}, false); h != "" {
		t.Errorf("plain HTTP: %q", h)
	}
	if h := get(&Server{Cert: &tlscert.Info{SelfSigned: true}}, true); h != "" {
		t.Errorf("self-signed: %q", h)
	}
	if h := get(&Server{Cert: &tlscert.Info{}}, true); h != "max-age=86400" {
		t.Errorf("trusted certificate: %q", h)
	}
	m, err := tlscert.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Apply(tlscert.ApplyRequest{Mode: tlscert.ModeSelf}); err != nil {
		t.Fatal(err)
	}
	if h := get(&Server{SSL: m}, true); h != "" {
		t.Errorf("self-signed from the settings page: %q", h)
	}
}
