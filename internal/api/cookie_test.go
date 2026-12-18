package api

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// cookieFrom signs in over the given scheme and returns the session cookie.
// The request comes from a proxy on this machine.
func cookieFrom(t *testing.T, tlsOn bool, fwd string) *http.Cookie {
	t.Helper()
	return cookieFromPeer(t, &Server{}, "127.0.0.1:40000", tlsOn, fwd)
}

// cookieFromPeer signs in to s from the direct peer addr.
func cookieFromPeer(t *testing.T, s *Server, addr string, tlsOn bool, fwd string) *http.Cookie {
	t.Helper()
	s.Users = map[string]string{"admin": "right"}
	s.sessions = map[string]session{}
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{"user":"admin","password":"right"}`))
	r.RemoteAddr = addr
	if tlsOn {
		r.TLS = &tls.ConnectionState{}
	}
	if fwd != "" {
		r.Header.Set("X-Forwarded-Proto", fwd)
	}
	w := httptest.NewRecorder()
	s.login(w, r)
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			return c
		}
	}
	t.Fatalf("no session cookie; login returned %d", w.Code)
	return nil
}

// Over TLS the session cookie must be Secure, so it is never sent in clear
// if anything ever downgrades the connection.
func TestSessionCookieSecureOverTLS(t *testing.T) {
	if c := cookieFrom(t, true, ""); !c.Secure {
		t.Error("cookie is not Secure on a TLS connection")
	}
}

// Behind a proxy that terminates TLS the connection here is plain, and the
// header is the only way to know.
func TestSessionCookieSecureBehindProxy(t *testing.T) {
	for _, fwd := range []string{"https", "HTTPS", " https ", "http, https", "https,"} {
		if c := cookieFrom(t, false, fwd); !c.Secure {
			t.Errorf("X-Forwarded-Proto %q: cookie is not Secure", fwd)
		}
	}
}

// X-Forwarded-Proto is believed from a proxy on this machine or one named
// in -trusted-proxies, and from nobody else: any client can write it.
func TestSessionCookieSecureOnlyFromAProxy(t *testing.T) {
	tp, err := ParseTrustedProxies("192.0.2.10, 198.51.100.0/24")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:40000", true},
		{"[::1]:40000", true},
		{"192.0.2.10:40000", true},
		{"198.51.100.7:40000", true},
		{"192.0.2.5:40000", false},
		{"[2001:db8::5]:40000", false},
	} {
		if got := cookieFromPeer(t, &Server{TrustedProxies: tp}, c.addr, false, "https").Secure; got != c.want {
			t.Errorf("peer %s with X-Forwarded-Proto https: Secure = %v, want %v", c.addr, got, c.want)
		}
	}
	// With no -trusted-proxies only a proxy on this machine is believed.
	if cookieFromPeer(t, &Server{}, "192.0.2.10:40000", false, "https").Secure {
		t.Error("X-Forwarded-Proto believed from a peer that is not a proxy")
	}
}

// A proxy that appends writes the scheme it was reached by last, and
// on a line of its own when it adds one: the last value is the one.
func TestForwardedProtoLastValue(t *testing.T) {
	for _, c := range []struct {
		lines []string
		want  bool
	}{
		{[]string{"https"}, true},
		{[]string{"https, http"}, false},
		{[]string{"http, https"}, true},
		{[]string{"https", "http"}, false},
		{[]string{"http", "https"}, true},
		{[]string{"https", " "}, true},
		{nil, false},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.RemoteAddr = "127.0.0.1:40000"
		for _, l := range c.lines {
			r.Header.Add("X-Forwarded-Proto", l)
		}
		if got := (&Server{}).ViaHTTPS(r); got != c.want {
			t.Errorf("%q: ViaHTTPS %v, want %v", c.lines, got, c.want)
		}
	}
}

// On a plain HTTP installation the cookie must NOT be Secure: the browser
// would drop it and nobody could sign in. traffic66 is run both ways.
func TestSessionCookieNotSecureOnPlainHTTP(t *testing.T) {
	for _, fwd := range []string{"", "http", "https, http"} {
		if c := cookieFrom(t, false, fwd); c.Secure {
			t.Errorf("X-Forwarded-Proto %q: cookie is Secure on a plain connection", fwd)
		}
	}
}

// The cookie keeps the attributes it already had.
func TestSessionCookieKeepsHttpOnlyAndSameSite(t *testing.T) {
	c := cookieFrom(t, true, "")
	if !c.HttpOnly {
		t.Error("cookie is not HttpOnly")
	}
	if c.SameSite != http.SameSiteStrictMode {
		t.Errorf("SameSite is %v, want Strict", c.SameSite)
	}
}

// Signing out must actually clear the cookie it set: browsers compare
// Secure and Path when replacing one, so the clearing cookie has to match.
func TestLogoutClearsSecureCookie(t *testing.T) {
	s := &Server{Users: map[string]string{"admin": "right"}, sessions: map[string]session{}}
	r := httptest.NewRequest("POST", "/api/logout", nil)
	r.TLS = &tls.ConnectionState{}
	w := httptest.NewRecorder()
	s.logout(w, r)
	for _, c := range w.Result().Cookies() {
		if c.Name == cookieName {
			if c.Value != "" || c.MaxAge >= 0 {
				t.Errorf("cookie not cleared: %+v", c)
			}
			if !c.Secure {
				t.Error("the clearing cookie is not Secure, so it does not replace the one that is")
			}
			return
		}
	}
	t.Fatal("logout set no cookie")
}
