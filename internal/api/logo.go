package api

import (
	"bytes"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
)

// maxLogo bounds an uploaded logo.
const maxLogo = 1 << 20

var logoTypes = map[string]string{"svg": "image/svg+xml", "png": "image/png", "jpg": "image/jpeg", "webp": "image/webp", "gif": "image/gif"}

// logoKind tells an image's type from its first bytes.
func logoKind(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "png"
	case bytes.HasPrefix(b, []byte{0xff, 0xd8, 0xff}):
		return "jpg"
	case len(b) > 12 && bytes.HasPrefix(b, []byte("RIFF")) && string(b[8:12]) == "WEBP":
		return "webp"
	case bytes.HasPrefix(b, []byte("GIF8")):
		return "gif"
	}
	head := bytes.ToLower(b[:min(len(b), 1024)])
	if bytes.Contains(head, []byte("<svg")) {
		return "svg"
	}
	return ""
}

// customLogo returns the path and type of the uploaded logo, if any. A
// logo of one's own is for registered installations: unregistered, the
// file is kept but the built-in logo is shown, and it comes back when a
// licence is installed.
func (s *Server) customLogo() (string, string) {
	if s.DataDir == "" || !s.pagesOpen() {
		return "", ""
	}
	for ext := range logoTypes {
		p := filepath.Join(s.DataDir, "logo."+ext)
		if _, err := os.Stat(p); err == nil {
			return p, ext
		}
	}
	return "", ""
}

// logo serves the uploaded logo, or the built-in one. It needs no sign-in:
// the sign-in page shows it. An uploaded SVG is served so that a browser
// opening it directly runs no script in it.
func (s *Server) logo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; img-src data:; sandbox")
	if p, ext := s.customLogo(); p != "" {
		b, err := os.ReadFile(p)
		if err == nil {
			w.Header().Set("Content-Type", logoTypes[ext])
			w.Write(b)
			return
		}
	}
	if name, _, white := s.brand(); white {
		// white labelled and no logo of the customer's: their name, set in
		// type, rather than the traffic66 wordmark
		w.Header().Set("Content-Type", "image/svg+xml")
		w.Write(nameLogo(name, r.URL.Query().Get("dark") == "1"))
		return
	}
	b, err := fs.ReadFile(s.Static, "logo.svg")
	if err != nil {
		utilHeaders(w)
		writeErr(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if r.URL.Query().Get("dark") == "1" {
		// the dark themes: light lettering
		b = bytes.Replace(b, []byte(`fill="#1b2432"`), []byte(`fill="#f2f2f7"`), 1)
	}
	w.Header().Set("Content-Type", "image/svg+xml")
	w.Write(b)
}

// putLogo replaces the logo with an uploaded image.
func (s *Server) putLogo(w http.ResponseWriter, r *http.Request) {
	if !s.registeredOnly(w, "logo") {
		return
	}
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxLogo))
	if err != nil {
		fail(w, fmt.Errorf("the logo must be at most 1 MB: %w", err))
		return
	}
	ext := logoKind(b)
	if ext == "" {
		fail(w, errors.New("not an image: use PNG, SVG, JPEG, WebP or GIF"))
		return
	}
	if err := atomicfile.WriteFile(filepath.Join(s.DataDir, "logo."+ext), b, 0o644); err != nil {
		fail(w, err)
		return
	}
	for e := range logoTypes {
		if e != ext {
			os.Remove(filepath.Join(s.DataDir, "logo."+e))
		}
	}
	log.Printf("logo: replaced (%s, %d bytes)", ext, len(b))
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "type": ext})
}

// deleteLogo goes back to the built-in logo.
func (s *Server) deleteLogo(w http.ResponseWriter, r *http.Request) {
	for e := range logoTypes {
		os.Remove(filepath.Join(s.DataDir, "logo."+e))
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// nameLogo is a product name as a logo: the text alone, in the size and
// colours the default logo uses, so the sidebar and the sign-in page keep
// their shape.
func nameLogo(name string, dark bool) []byte {
	ink := "#1b2432"
	if dark {
		ink = "#f2f2f7"
	}
	// wide enough for the name: CJK glyphs take about a full em, Latin about half
	wide := 0
	for _, r := range name {
		if r >= 0x1100 {
			wide += 2
		} else {
			wide++
		}
	}
	width := 40 + wide*22
	if width < 160 {
		width = 160
	}
	var b bytes.Buffer
	fmt.Fprintf(&b, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 %d 92" width="%d" height="92">`, width, width)
	b.WriteString(`<text x="50%" y="60" text-anchor="middle" font-family="system-ui,-apple-system,'Segoe UI',sans-serif" font-size="44" font-weight="700" fill="` + ink + `">`)
	xml.EscapeText(&b, []byte(name))
	b.WriteString(`</text></svg>`)
	return b.Bytes()
}
