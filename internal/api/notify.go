package api

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/githubflyideas/traffic66/internal/notify"
)

// Notifications: where they go (e-mail, a webhook) and what is sent.
// Only an administrator reads or changes them, since they hold the mail
// password and the webhook address, and neither is ever sent back: the
// page shows that one is set, and leaving the field empty keeps it.
// Sending belongs to the registered pages, as the findings do.

func (s *Server) getNotify(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		writeJSON(w, http.StatusOK, map[string]any{"available": false})
		return
	}
	c := s.Notify.Config()
	pwSet, urlSet := c.Email.Password != "", c.Webhook.URL != ""
	c.Email.Password = ""
	c.Webhook.URL = notify.Redact(c.Webhook.URL)
	writeJSON(w, http.StatusOK, map[string]any{
		"available": true, "registered": s.pagesOpen(), "config": c,
		"password_set": pwSet, "url_set": urlSet, "stats": s.Notify.Stats(),
		"formats": notify.Formats, "securities": notify.Securities,
	})
}

func (s *Server) putNotify(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		fail(w, errors.New("notifications are not available here"))
		return
	}
	var in notify.Config
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		fail(w, errors.New("bad request"))
		return
	}
	if in.Enabled && !s.registeredOnly(w, "notify") {
		return
	}
	old := s.Notify.Config()
	// the secrets are not on the page: empty keeps what is saved
	if in.Email.Password == "" && in.Email.User == old.Email.User {
		in.Email.Password = old.Email.Password
	}
	if in.Webhook.URL == "" || in.Webhook.URL == notify.Redact(old.Webhook.URL) {
		in.Webhook.URL = old.Webhook.URL
	}
	in.BaseURL = clip(in.BaseURL, 255)
	in.Email.Host, in.Email.User, in.Email.From = clip(in.Email.Host, 255), clip(in.Email.User, 255), clip(in.Email.From, 255)
	in.Email.To = clip(in.Email.To, 4000)
	in.Webhook.URL, in.Webhook.ChatID = clip(in.Webhook.URL, 2000), clip(in.Webhook.ChatID, 100)
	if err := s.Notify.SetConfig(in); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) testNotify(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		fail(w, errors.New("notifications are not available here"))
		return
	}
	if !s.registeredOnly(w, "notify") {
		return
	}
	if err := s.Notify.Test(r.Context()); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}
