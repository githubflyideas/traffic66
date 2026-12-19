package api

import (
	"os"
	"strings"
	"testing"
)

const (
	apiMDFile  = "../../docs/API.md"
	apiMDBegin = "<!-- routes: made from the route table; TRAFFIC66_UPDATE_API_MD=1 go test ./internal/api -run TestAPIMarkdown rewrites it -->\n"
	apiMDEnd   = "<!-- end of routes -->"
)

// docs/API.md lists every route the server registers, with the summary
// /api/openapi.json gives it. A route added, removed or reworded without
// the page fails here; TRAFFIC66_UPDATE_API_MD=1 writes the list anew.
func TestAPIMarkdownListsEveryRoute(t *testing.T) {
	b, err := os.ReadFile(apiMDFile)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	i, j := strings.Index(s, apiMDBegin), strings.Index(s, apiMDEnd)
	if i < 0 || j < i {
		t.Fatalf("%s: the route list markers are missing", apiMDFile)
	}
	want := apiMarkdown()
	got := s[i+len(apiMDBegin) : j]
	if got == want {
		return
	}
	if os.Getenv("TRAFFIC66_UPDATE_API_MD") == "1" {
		if err := os.WriteFile(apiMDFile, []byte(s[:i+len(apiMDBegin)]+want+s[j:]), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	t.Errorf("%s: the route list is out of date; run TRAFFIC66_UPDATE_API_MD=1 go test ./internal/api -run TestAPIMarkdown", apiMDFile)
	for _, rt := range apiRouteTable {
		if !strings.Contains(got, "`"+rt.pat+"`") {
			t.Errorf("missing: %s %s", rt.method, rt.pat)
		}
	}
}
