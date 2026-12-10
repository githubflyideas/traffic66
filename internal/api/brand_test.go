package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
)

func withBrand(t *testing.T, name, link string) {
	old := extBrand
	extBrand = func(*Server) (string, string) { return name, link }
	t.Cleanup(func() { extBrand = old })
}

func TestBrandDefault(t *testing.T) {
	s := &Server{}
	if n, l, w := s.brand(); n != "traffic66" || l != "" || w {
		t.Fatalf("%q %q %v", n, l, w)
	}
	if s.fileStem() != "traffic66" {
		t.Fatal(s.fileStem())
	}
	// no brand: the sign-in hint does not mention one (and so never says
	// "traffic66", which is also the first password)
	w := httptest.NewRecorder()
	s.loginHint(w, httptest.NewRequest("GET", "/api/loginhint", nil))
	if strings.Contains(w.Body.String(), "brand") {
		t.Fatal(w.Body)
	}
}

func TestBrandWhite(t *testing.T) {
	withBrand(t, "NetVision Pro", "https://help.example.com")
	s := &Server{Static: fstest.MapFS{"logo.svg": {Data: []byte(`<svg>traffic66</svg>`)}}}
	if n, l, w := s.brand(); n != "NetVision Pro" || l != "https://help.example.com" || !w {
		t.Fatalf("%q %q %v", n, l, w)
	}
	if s.fileStem() != "netvision-pro" {
		t.Fatal(s.fileStem())
	}
	w := httptest.NewRecorder()
	s.loginHint(w, httptest.NewRequest("GET", "/api/loginhint", nil))
	if !strings.Contains(w.Body.String(), `"name":"NetVision Pro"`) || !strings.Contains(w.Body.String(), `"white":true`) {
		t.Fatal(w.Body)
	}
	// no logo uploaded: the name stands in for the traffic66 wordmark
	w = httptest.NewRecorder()
	s.logo(w, httptest.NewRequest("GET", "/logo", nil))
	if body := w.Body.String(); strings.Contains(body, "traffic66") || !strings.Contains(body, "NetVision Pro") || !strings.Contains(body, "#1b2432") {
		t.Fatal(body)
	}
	w = httptest.NewRecorder()
	s.logo(w, httptest.NewRequest("GET", "/logo?dark=1", nil))
	if !strings.Contains(w.Body.String(), "#f2f2f7") {
		t.Fatal("dark logo", w.Body)
	}
}

func TestFileStem(t *testing.T) {
	for name, want := range map[string]string{
		"云眼流量分析":        "export",
		"云眼 Flow 2":     "flow-2",
		"  A&B -- Ops!": "a-b-ops",
	} {
		withBrand(t, name, "")
		if got := (&Server{}).fileStem(); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestNameLogoEscapes(t *testing.T) {
	b := string(nameLogo(`a<b>&"c`, false))
	if strings.Contains(b, "<b>") || !strings.Contains(b, "a&lt;b&gt;&amp;") {
		t.Fatal(b)
	}
}

// The page itself carries the name, so nothing shows traffic66 before the
// script has run; without a brand the static file is served untouched.
func TestBrandedIndex(t *testing.T) {
	page := `<title>traffic66</title><img class="logo" alt="traffic66"><img alt="traffic66">`
	fsys := fstest.MapFS{"index.html": {Data: []byte(page)}}
	get := func() *httptest.ResponseRecorder {
		s := &Server{Static: fsys, sessions: map[string]session{}}
		w := httptest.NewRecorder()
		s.Handler().ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
		return w
	}
	if w := get(); w.Body.String() != page {
		t.Fatalf("unbranded: %q", w.Body)
	}
	withBrand(t, `A&B "Flows"`, "")
	w := get()
	if b := w.Body.String(); strings.Contains(b, "traffic66") || !strings.Contains(b, "<title>A&amp;B &#34;Flows&#34;</title>") || strings.Count(b, `alt="A&amp;B &#34;Flows&#34;"`) != 2 {
		t.Fatalf("branded: %q", b)
	}
	if w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("headers lost: %v", w.Header())
	}
}

// A logo of one's own is for registered installations: unregistered it
// cannot be uploaded, and one uploaded earlier is kept but not shown.
func TestLogoNeedsRegistration(t *testing.T) {
	dir := t.TempDir()
	png := []byte("\x89PNG\r\n\x1a\n0000")
	if err := os.WriteFile(filepath.Join(dir, "logo.png"), png, 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Server{DataDir: dir, Static: fstest.MapFS{"logo.svg": {Data: []byte(`<svg>built-in</svg>`)}}}
	w := httptest.NewRecorder()
	s.putLogo(w, httptest.NewRequest("POST", "/api/logo", strings.NewReader(string(png))))
	if w.Code != 403 || !strings.Contains(w.Body.String(), "not_registered") {
		t.Fatalf("unregistered upload: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	s.logo(w, httptest.NewRequest("GET", "/logo", nil))
	if !strings.Contains(w.Body.String(), "built-in") {
		t.Fatalf("unregistered: the uploaded logo was shown: %q", w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "logo.png")); err != nil {
		t.Fatal("the uploaded logo was deleted")
	}
	s.Demo = true // the demo counts as registered: it shows every page
	w = httptest.NewRecorder()
	s.logo(w, httptest.NewRequest("GET", "/logo", nil))
	if !strings.HasPrefix(w.Body.String(), "\x89PNG") {
		t.Fatalf("registered: %q", w.Body)
	}
}
