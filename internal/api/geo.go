package api

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/geo"
)

// maxGeoUpload bounds an uploaded database (GeoLite2-City is about 70 MB).
// A var so tests can shrink it.
var maxGeoUpload int64 = 512 << 20

// gunzipLimited decompresses a gzip stream of at most limit bytes. One
// extra byte is read to tell "exactly at the limit" from "over it": over
// the limit is an error, never a silently shortened database. Reading to
// the end also verifies the gzip checksum.
func gunzipLimited(r io.Reader, limit int64) ([]byte, error) {
	zr, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	b, err := io.ReadAll(io.LimitReader(zr, limit+1))
	if err != nil {
		zr.Close()
		return nil, err
	}
	if int64(len(b)) > limit {
		zr.Close()
		return nil, &http.MaxBytesError{Limit: limit}
	}
	if err := zr.Close(); err != nil {
		return nil, err
	}
	return b, nil
}

func (s *Server) getGeo(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"sources": s.ASN.Sources()})
}

// putGeo installs an uploaded country/ASN database: a MaxMind DB file
// (.mmdb, country or ASN) or a tab-separated IP-to-ASN table (plain or
// gzip). It is checked, saved in the data directory, and used for new flows
// at once; flows already stored keep the country and network they got.
func (s *Server) putGeo(w http.ResponseWriter, r *http.Request) {
	b, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxGeoUpload))
	if err != nil {
		fail(w, err) // over the limit: 413 too_big; a broken upload: 500
		return
	}
	if len(b) == 0 {
		fail(w, bad("empty file"))
		return
	}
	var name string
	switch {
	case geo.IsMMDB(b):
		rd, err := geo.FromBytes(b)
		if err != nil {
			failInput(w, err)
			return
		}
		name = rd.Kind() + ".mmdb"
		if err := atomicfile.WriteFile(filepath.Join(s.DataDir, name), b, 0o644); err != nil {
			fail(w, err)
			return
		}
		if name == "both.mmdb" { // replaces the separate ones
			os.Remove(filepath.Join(s.DataDir, "country.mmdb"))
			os.Remove(filepath.Join(s.DataDir, "asn.mmdb"))
		}
		for _, err := range s.ASN.LoadMMDBs(s.DataDir) {
			log.Printf("geo: %v", err)
		}
	default:
		plain := b
		if len(b) > 2 && b[0] == 0x1f && b[1] == 0x8b {
			var err error
			if plain, err = gunzipLimited(bytes.NewReader(b), 4*maxGeoUpload); err != nil {
				var mbe *http.MaxBytesError
				if errors.As(err, &mbe) {
					fail(w, err) // 413 too_big; nothing is installed
				} else {
					fail(w, badf("gzip: %v", err))
				}
				return
			}
		}
		tbl, err := enrich.LoadTable(bytes.NewReader(plain))
		if err != nil {
			fail(w, badf("not a MaxMind DB (.mmdb) and not an IP-to-ASN table: %v", err))
			return
		}
		gz := b
		if &plain[0] == &b[0] { // uploaded uncompressed: store compressed
			var buf bytes.Buffer
			zw := gzip.NewWriter(&buf)
			zw.Write(plain)
			zw.Close()
			gz = buf.Bytes()
		}
		name = "asn.tsv.gz"
		if err := atomicfile.WriteFile(filepath.Join(s.DataDir, name), gz, 0o644); err != nil {
			fail(w, err)
			return
		}
		// older tables would be preferred at the next start; keep them aside
		for _, old := range []string{"asn.tsv", "ip2asn-combined.tsv.gz"} {
			p := filepath.Join(s.DataDir, old)
			if _, err := os.Stat(p); err == nil {
				os.Rename(p, p+".replaced")
			}
		}
		s.ASN.TakeTable(tbl, name)
	}
	log.Printf("geo: installed %s (%d bytes) from upload", name, len(b))
	writeJSON(w, http.StatusOK, map[string]any{"installed": name, "sources": s.ASN.Sources()})
}
