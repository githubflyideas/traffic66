package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"time"

	"github.com/githubflyideas/traffic66/internal/enrich"
	"github.com/githubflyideas/traffic66/internal/store"
)

// A retro search runs one threat list over the flow records already
// stored, the last 30 days or as far back as the records reach, so a list
// uploaded today also shows the contacts that happened before it.

const (
	retroDays     = 30
	retroMaxAddrs = 5000
	retroRows     = 200
)

func (s *Server) retroSearch(w http.ResponseWriter, r *http.Request) {
	if s.Thr == nil || s.DataDir == "" || s.Store == nil {
		fail(w, errors.New("retro search is not available on this installation"))
		return
	}
	var in struct {
		Name string `json:"name"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil || !threatName.MatchString(in.Name) {
		fail(w, errors.New("bad list name"))
		return
	}
	if _, ok := s.Thr.Lists()[in.Name]; !ok {
		fail(w, fmt.Errorf("no list called %s", in.Name))
		return
	}
	f, err := os.Open(filepath.Join(s.threatDir(), in.Name+".txt"))
	if err != nil {
		fail(w, fmt.Errorf("the list %s has no file to search with", in.Name))
		return
	}
	e, err := enrich.ParseList(f)
	f.Close()
	if err != nil {
		fail(w, err)
		return
	}
	one := enrich.NewThreats()
	one.Set(in.Name, e)
	one.SetASN(s.ASN)

	to := time.Now()
	from := to.AddDate(0, 0, -retroDays)
	if ds := s.Store.DetailStart(); !ds.IsZero() && ds.After(from) {
		from = ds
	}
	scanned := 0
	var hits []string
	truncated := false
	err = s.Store.Addresses(from, to, func(v string) {
		scanned++
		a, err := netip.ParseAddr(v)
		if err != nil || s.Thr.Trusted(a) || one.Match(a) == "" {
			return
		}
		if len(hits) >= retroMaxAddrs {
			truncated = true
			return
		}
		hits = append(hits, v)
	})
	if err != nil {
		fail(w, err)
		return
	}
	contacts, err := s.Store.Contacts(from, to, hits, retroRows)
	if err != nil {
		fail(w, err)
		return
	}
	type row struct {
		store.Contact
		Remote string `json:"remote"`
		ASN    uint32 `json:"asn,omitempty"`
		Org    string `json:"org,omitempty"`
	}
	listed := map[string]bool{}
	for _, h := range hits {
		listed[h] = true
	}
	rows := make([]row, 0, len(contacts))
	for _, c := range contacts {
		rw := row{Contact: c, Remote: c.Server}
		if !listed[c.Server] {
			rw.Remote = c.Client
		}
		if a, err := netip.ParseAddr(rw.Remote); err == nil && s.ASN != nil {
			rw.ASN, _, rw.Org = s.ASN.Lookup(a)
		}
		rows = append(rows, rw)
	}
	writeJSON(w, http.StatusOK, map[string]any{"name": in.Name, "from": from.UTC(), "to": to.UTC(),
		"scanned": scanned, "listed": len(hits), "truncated": truncated, "rows": rows})
}
