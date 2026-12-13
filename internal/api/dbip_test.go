package api

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/enrich"
)

func lookup(s *Server, ip string) (uint32, string, string) {
	return s.ASN.Lookup(netip.MustParseAddr(ip))
}

// The built-in DB-IP Lite answers only what the operator's databases do not;
// removing an operator database falls back to it.
func TestGeoFallback(t *testing.T) {
	dir := t.TempDir()
	s := &Server{ASN: enrich.NewASNDB(), DataDir: dir}
	if err := s.ASN.LoadDBIP(dir); err != nil {
		t.Fatal(err)
	}
	if asn, cc, _ := lookup(s, "1.1.1.1"); asn != 13335 || cc == "" {
		t.Fatalf("built-in: %d %q", asn, cc)
	}
	b, _ := os.ReadFile(filepath.Join("..", "geo", "testdata", "ipinfo.mmdb"))
	w := httptest.NewRecorder()
	s.putGeo(w, httptest.NewRequest("POST", "/api/geo", bytes.NewReader(b)))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"installed":"both.mmdb"`) {
		t.Fatalf("upload: %d %s", w.Code, w.Body)
	}
	if asn, cc, org := lookup(s, "1.1.1.1"); asn != 13335 || cc != "AU" || org != "Cloudflare, Inc." {
		t.Errorf("uploaded: %d %s %s", asn, cc, org)
	}
	if asn, cc, _ := lookup(s, "9.9.9.9"); asn == 0 || cc == "" { // not in the upload
		t.Errorf("fallback: %d %q", asn, cc)
	}
	kinds := ""
	for _, src := range s.ASN.Sources() {
		kinds += src.Kind + ":" + src.File + " "
	}
	if kinds != "both:both.mmdb country:built-in asn:built-in " {
		t.Errorf("sources %q", kinds)
	}
	w = httptest.NewRecorder()
	s.deleteGeo(w, httptest.NewRequest("DELETE", "/api/geo?file=both.mmdb", nil))
	if w.Code != 200 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if _, err := os.Stat(filepath.Join(dir, "both.mmdb")); err == nil {
		t.Error("file kept")
	}
	if n := len(s.ASN.Sources()); n != 2 {
		t.Errorf("%d sources after delete", n)
	}
	w = httptest.NewRecorder()
	s.deleteGeo(w, httptest.NewRequest("DELETE", "/api/geo?file=../inventory.txt", nil))
	if w.Code != 400 {
		t.Errorf("unknown file: %d", w.Code)
	}
}

// Update downloads this month's or last month's DB-IP Lite files.
func TestDBIPUpdate(t *testing.T) {
	gz := func(name string) []byte {
		b, err := os.ReadFile(filepath.Join("..", "geo", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		zw.Write(b)
		zw.Close()
		return buf.Bytes()
	}
	files := map[string][]byte{}
	var asked []string
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = append(asked, r.URL.Path)
		for k, b := range files {
			if strings.HasPrefix(r.URL.Path, "/free/"+k) {
				w.Write(b)
				return
			}
		}
		http.NotFound(w, r)
	}))
	defer ts.Close()
	old := dbipBase
	dbipBase = ts.URL + "/free/"
	defer func() { dbipBase = old }()

	dir := t.TempDir()
	s := &Server{ASN: enrich.NewASNDB(), DataDir: dir}
	s.ASN.LoadDBIP(dir)
	post := func() *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		s.updateDBIP(w, httptest.NewRequest("POST", "/api/geo/dbip", nil))
		return w
	}
	if w := post(); w.Code != 502 {
		t.Fatalf("nothing to download: %d", w.Code)
	}
	files["dbip-country-lite-"] = gz("country.mmdb")
	files["dbip-asn-lite-"] = gz("asn.mmdb")
	w := post()
	if w.Code != 200 {
		t.Fatalf("update: %d %s", w.Code, w.Body)
	}
	var out struct{ Sources []enrich.GeoSource }
	json.Unmarshal(w.Body.Bytes(), &out)
	if len(out.Sources) != 2 || out.Sources[0].File != enrich.DBIPCountryFile || out.Sources[1].File != enrich.DBIPASNFile || !out.Sources[0].Fallback {
		t.Errorf("sources %+v", out.Sources)
	}
	for _, f := range []string{enrich.DBIPCountryFile, enrich.DBIPASNFile} {
		if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
			t.Error(err)
		}
	}
	if asn, cc, _ := lookup(s, "8.8.8.8"); asn != 15169 || cc != "US" {
		t.Errorf("after update: %d %s", asn, cc)
	}
	// both months were tried before the files existed
	if len(asked) < 2 || asked[0] == asked[1] {
		t.Errorf("asked %v", asked)
	}
}

// A download over the size limit, compressed or decompressed, and one
// with a damaged checksum are errors, never shortened databases.
func TestDBIPDownloadLimits(t *testing.T) {
	old := maxGeoUpload
	maxGeoUpload = 1024
	defer func() { maxGeoUpload = old }()
	gz := func(plain []byte) []byte {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		zw.Write(plain)
		zw.Close()
		return buf.Bytes()
	}
	var body []byte
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(body)
	}))
	defer ts.Close()
	// decompresses past the limit
	body = gz(bytes.Repeat([]byte("x"), 4096))
	if _, err := download(t.Context(), ts.URL); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Errorf("decompressed oversize: %v", err)
	}
	// compressed past the limit (incompressible bytes)
	raw := make([]byte, 4096)
	x := uint32(1)
	for i := range raw {
		x = x*1664525 + 1013904223
		raw[i] = byte(x >> 24)
	}
	body = gz(raw)
	if int64(len(body)) <= maxGeoUpload {
		t.Fatalf("fixture compresses to %d, want over %d", len(body), maxGeoUpload)
	}
	if _, err := download(t.Context(), ts.URL); err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Errorf("compressed oversize: %v", err)
	}
	// damaged checksum
	body = gz([]byte("hello"))
	body[len(body)-8] ^= 0xff
	if _, err := download(t.Context(), ts.URL); err == nil {
		t.Error("damaged checksum accepted")
	}
	// sound download
	body = gz([]byte("hello"))
	if b, err := download(t.Context(), ts.URL); err != nil || string(b) != "hello" {
		t.Errorf("sound download: %q %v", b, err)
	}
}
