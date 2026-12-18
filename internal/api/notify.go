package api

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode"

	"github.com/githubflyideas/traffic66/internal/detect"
	"github.com/githubflyideas/traffic66/internal/notify"
)

// The traffic alerts: a sudden rise or fall of a busy VIP, sent by email
// and to a webhook (internal/notify), with the rule that finds them
// (detect/auto.go). Set on the Alerts tab of the Integrations page, by an
// administrator, with the licence that opens the findings.

// NotifyRule is the detector's alert rule for c: nil while the alerts are
// off, so that nothing is watched for them.
func NotifyRule(c notify.Config) *detect.AutoRule {
	if !c.Enabled {
		return nil
	}
	return &detect.AutoRule{MinBase: c.MinBase, Surge: c.Surge / 100, Drop: c.Drop / 100, For: time.Duration(c.For) * time.Minute}
}

type notifyIn struct {
	notify.Config
	ClearPass bool `json:"clear_pass"`
}

// GET /api/notify: the settings (the mail password left out), how the
// sending has gone, and the addresses the rule watches now.
func (s *Server) getNotify(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		fail(w, unavailable("alerts are not available on this installation"))
		return
	}
	c := s.Notify.Config()
	hasPass := c.SMTPPass != ""
	c.SMTPPass = ""
	if viaToken(r) && c.Webhook != "" {
		// the address of a chat webhook carries its key; the page,
		// where it is edited, shows it whole
		c.Webhook = notify.RedactURL(c.Webhook)
	}
	if c.To == nil {
		c.To = []string{}
	}
	picked, at := []detect.AutoPick{}, time.Time{}
	if s.Det != nil {
		picked, at = s.Det.AutoPicked()
	}
	writeJSON(w, http.StatusOK, map[string]any{"config": c, "has_pass": hasPass, "stats": s.Notify.Stats(),
		"watching": picked, "picked_at": at, "formats": notify.Formats})
}

// POST /api/notify replaces the settings. An empty password keeps the one
// saved; clear_pass removes it.
func (s *Server) putNotify(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		fail(w, unavailable("alerts are not available on this installation"))
		return
	}
	var in notifyIn
	if err := decodeJSON(w, r, 16<<10, &in, "the settings are not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	c := in.Config
	c.SMTP, c.From, c.Webhook, c.SMTPUser = strings.TrimSpace(c.SMTP), strings.TrimSpace(c.From), strings.TrimSpace(c.Webhook), strings.TrimSpace(c.SMTPUser)
	var to []string
	for _, a := range c.To {
		to = append(to, strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) })...)
	}
	c.To = to
	if c.SMTPPass == "" && !in.ClearPass {
		c.SMTPPass = s.Notify.Config().SMTPPass
	}
	if err := s.Notify.Save(c); err != nil {
		fail(w, bad(err.Error()))
		return
	}
	if s.Det != nil {
		s.Det.SetAuto(NotifyRule(c))
	}
	s.getNotify(w, r)
}

// POST /api/notify/test sends a test message with the settings saved.
func (s *Server) testNotify(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		fail(w, unavailable("alerts are not available on this installation"))
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 45*time.Second)
	defer cancel()
	if err := s.Notify.Test(ctx); err != nil {
		writeErrMsg(w, http.StatusBadGateway, "send_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": true})
}
