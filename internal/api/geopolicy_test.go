package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/detect"
)

func TestGeoPolicySettings(t *testing.T) {
	s := registered(t)
	s.DataDir, s.Det = t.TempDir(), &detect.Detector{}
	post := func(srv *Server, body string) int {
		w := httptest.NewRecorder()
		srv.paidOnly("geopolicy", srv.putGeoPolicy)(w, httptest.NewRequest("POST", "/api/geopolicy", strings.NewReader(body)))
		return w.Code
	}
	if c := post(s, `{"countries":["kp","IR, sy"]}`); c != 200 {
		t.Fatal(c)
	}
	if got := strings.Join(s.Det.Geo.Codes(), ","); got != "IR,KP,SY" {
		t.Fatal(got)
	}
	if b, _ := os.ReadFile(filepath.Join(s.DataDir, "geo-policy.txt")); string(b) != "IR\nKP\nSY\n" {
		t.Fatalf("%q", b)
	}
	for _, bad := range []string{`{"countries":["Korea"]}`, `{"countries":["KP","KP"]}`} {
		if c := post(s, bad); c != 400 {
			t.Errorf("%s: %d", bad, c)
		}
	}
	d := &detect.Detector{}
	if err := LoadGeoPolicy(s.DataDir, d); err != nil || len(d.Geo.Codes()) != 3 {
		t.Fatalf("not read back: %v %v", d.Geo.Codes(), err)
	}
	std := registeredAs(t, "standard")
	std.DataDir, std.Det = s.DataDir, s.Det
	if c := post(std, `{"countries":[]}`); c == 200 {
		t.Error("a standard licence changed the policy")
	}
	if c := post(s, `{"countries":[]}`); c != 200 || len(s.Det.Geo.Codes()) != 0 {
		t.Error("the policy was not cleared")
	}
}
