package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/githubflyideas/traffic66/internal/tlscert"
)

// HTTPS itself is open to every installation: a self-signed certificate
// and an uploaded one are free, and the -tls command-line flags always
// were. Automatic certificates (ACME) are the registered feature, so
// only asking for that mode is gated.
func (s *Server) acmeAllowed() bool {
	return s.Demo || (s.License != nil && s.License.State().Registered())
}

func (s *Server) ensureSSL() (*tlscert.Manager, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.SSL == nil {
		if s.DataDir == "" {
			return nil, errors.New("no data directory")
		}
		m, err := tlscert.NewManager(s.DataDir)
		if err != nil {
			return nil, err
		}
		s.SSL = m
	}
	// The licence may have been installed since the manager was made.
	s.SSL.SetACMEAllowed(s.acmeAllowed())
	return s.SSL, nil
}

func (s *Server) getSSL(w http.ResponseWriter, r *http.Request) {
	m, err := s.ensureSSL()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ssl_unavailable", map[string]any{"detail": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, m.Status())
}

func (s *Server) postSSL(w http.ResponseWriter, r *http.Request) {
	m, err := s.ensureSSL()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ssl_unavailable", map[string]any{"detail": err.Error()})
		return
	}
	var req tlscert.ApplyRequest
	if err := decodeJSON(w, r, 256<<10, &req, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	if strings.TrimSpace(req.Mode) == tlscert.ModeACME && !s.acmeAllowed() {
		writeErr(w, http.StatusForbidden, "not_registered", map[string]any{"feature": "ssl_acme"})
		return
	}
	st, err := m.Apply(req)
	if errors.Is(err, tlscert.ErrACMERegistered) {
		writeErr(w, http.StatusForbidden, "not_registered", map[string]any{"feature": "ssl_acme"})
		return
	}
	if err != nil {
		writeErr(w, http.StatusBadRequest, "bad_ssl", map[string]any{"detail": err.Error()})
		return
	}
	s.audit("ssl updated mode=%s redirect=%v user=%s from=%s", st.Mode, st.Redirect, userOf(r), s.clientIP(r))
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) getSSLCert(w http.ResponseWriter, r *http.Request) {
	m, err := s.ensureSSL()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "ssl_unavailable", map[string]any{"detail": err.Error()})
		return
	}
	b, err := m.CertPEM()
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", nil)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"pem":      string(b),
		"filename": "traffic66.crt",
	})
}
