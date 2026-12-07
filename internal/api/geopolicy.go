package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/detect"
)

// The country/region policy: the countries and regions traffic is not
// expected to reach, one ISO 3166 code per line in <data>/geo-policy.txt.
// Traffic with them is reported on the findings page.

func geoPolicyPath(dataDir string) string { return filepath.Join(dataDir, "geo-policy.txt") }

// LoadGeoPolicy reads the policy saved in the data directory into det.
func LoadGeoPolicy(dataDir string, det *detect.Detector) error {
	if dataDir == "" || det == nil {
		return nil
	}
	b, err := os.ReadFile(geoPolicyPath(dataDir))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	det.Geo.Set(splitCodes(string(b)))
	return nil
}

func splitCodes(s string) []string {
	var out []string
	for _, line := range strings.Split(s, "\n") {
		if i := strings.IndexByte(line, '#'); i >= 0 {
			line = line[:i]
		}
		out = append(out, strings.FieldsFunc(line, func(c rune) bool { return c == ',' || c == ' ' || c == '\t' || c == ';' || c == '\r' })...)
	}
	return out
}

func (s *Server) getGeoPolicy(w http.ResponseWriter, r *http.Request) {
	codes := []string{}
	if s.Det != nil {
		codes = append(codes, s.Det.Geo.Codes()...)
	}
	writeJSON(w, http.StatusOK, map[string]any{"countries": codes, "editable": s.Det != nil && s.DataDir != ""})
}

func (s *Server) putGeoPolicy(w http.ResponseWriter, r *http.Request) {
	if s.Det == nil || s.DataDir == "" {
		fail(w, errors.New("the country/region policy cannot be saved on this installation"))
		return
	}
	var in struct {
		Countries []string `json:"countries"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		fail(w, errors.New("the policy is not readable"))
		return
	}
	var codes []string
	for _, c := range in.Countries {
		codes = append(codes, splitCodes(c)...)
	}
	var p detect.GeoPolicy
	p.Set(codes)
	if len(p.Codes()) != len(codes) {
		fail(w, errors.New("a country/region is given as a two-letter ISO 3166 code, once"))
		return
	}
	if err := os.MkdirAll(s.DataDir, 0o755); err != nil {
		fail(w, err)
		return
	}
	text := strings.Join(p.Codes(), "\n")
	if text != "" {
		text += "\n"
	}
	if err := atomicfile.WriteFile(geoPolicyPath(s.DataDir), []byte(text), 0o644); err != nil {
		fail(w, err)
		return
	}
	s.Det.Geo.Set(p.Codes())
	writeJSON(w, http.StatusOK, map[string]any{"countries": append([]string{}, s.Det.Geo.Codes()...)})
}
