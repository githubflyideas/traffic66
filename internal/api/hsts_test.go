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

// Through a proxy the forwarded scheme counts, but only from a proxy: a
// client cannot have its own HSTS header made from a header it wrote.
func TestHSTSFollowsForwardedProtoOnlyFromAProxy(t *testing.T) {
	tp, err := ParseTrustedProxies("192.0.2.10")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Cert: &tlscert.Info{}, TrustedProxies: tp}
	for _, c := range []struct {
		addr string
		want string
	}{
		{"127.0.0.1:40000", "max-age=86400"},
		{"192.0.2.10:40000", "max-age=86400"},
		{"192.0.2.5:40000", ""},
	} {
		r := httptest.NewRequest("GET", "/api/status", nil)
		r.RemoteAddr = c.addr
		r.Header.Set("X-Forwarded-Proto", "https")
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, r)
		if h := w.Header().Get("Strict-Transport-Security"); h != c.want {
			t.Errorf("peer %s: HSTS %q, want %q", c.addr, h, c.want)
		}
	}
}
