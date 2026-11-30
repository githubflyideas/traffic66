package api

import (
	"html"
	"io/fs"
	"net/http"
	"strings"
)

// White labelling: the installation shown under the customer's own
// product name rather than as traffic66. It is a part compiled in
// separately (the registered build) and only for a licence that grants
// it; this file is what the rest of the API knows of it.
//
// What changes is what the people using the web UI see: the name in the
// pages, the browser title, the embedded charts and the names of exported
// files. What does not is what the people running it see — the program,
// its flags, its files, its log and the metric names — so that scripts,
// dashboards and upgrades keep working, and the open-source notices stay
// where the administrator can reach them.

// productName is the name of this product when nobody has chosen another.
const productName = "traffic66"

// extBrand returns the name and web address to show instead of
// traffic66, or an empty name for none. It must answer from memory: it
// is asked on every status request.
var extBrand func(s *Server) (name, link string)

// brand is the name the pages use, its address, and whether it is a
// customer's rather than traffic66.
func (s *Server) brand() (name, link string, white bool) {
	if extBrand != nil {
		if n, l := extBrand(s); n != "" {
			return n, l, true
		}
	}
	return productName, "", false
}

// brandJSON is the brand as the pages read it.
func (s *Server) brandJSON() map[string]any {
	n, l, w := s.brand()
	return map[string]any{"name": n, "link": l, "white": w}
}

// fileStem is the brand as the start of a download's file name: ASCII
// letters and digits with hyphens between. A brand with none of them (a
// Chinese name, say) gives "export", never traffic66 in its place.
func (s *Server) fileStem() string {
	n, _, white := s.brand()
	var b strings.Builder
	for _, r := range strings.ToLower(n) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	out := strings.TrimSuffix(b.String(), "-")
	switch {
	case out != "":
		return out
	case white:
		return "export"
	}
	return productName
}

// serveBrandedIndex answers the page itself under the customer's name,
// when white labelled, so the browser tab and the logo's text never show
// traffic66 for the moment before the script has asked for the brand. It
// reports false, leaving the request to the static files, otherwise.
func (s *Server) serveBrandedIndex(w http.ResponseWriter, r *http.Request) bool {
	name, _, white := s.brand()
	if !white || s.Static == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		return false
	}
	b, err := fs.ReadFile(s.Static, "index.html")
	if err != nil {
		return false
	}
	n := html.EscapeString(name)
	page := strings.ReplaceAll(string(b), "<title>"+productName+"</title>", "<title>"+n+"</title>")
	page = strings.ReplaceAll(page, `alt="`+productName+`"`, `alt="`+n+`"`)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if r.Method == http.MethodGet {
		w.Write([]byte(page))
	}
	return true
}
