package api

import (
	"encoding/json"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/notify"
)

func TestNotifySecretsStayOnTheServer(t *testing.T) {
	n := notify.New(filepath.Join(t.TempDir(), "notify.json"))
	s := &Server{Demo: true, Notify: n}
	post := func(body string) int {
		w := httptest.NewRecorder()
		s.putNotify(w, httptest.NewRequest("POST", "/api/notify", strings.NewReader(body)))
		return w.Code
	}
	if c := post(`{"enabled":true,"min_sev":2,"quiet_min":15,
		"email":{"enabled":true,"host":"smtp.example.com","security":"starttls","user":"u","password":"pw-1","from":"t66@example.com","to":"noc@example.com"},
		"webhook":{"enabled":true,"format":"slack","url":"https://hooks.slack.com/services/T/B/token-1"}}`); c != 200 {
		t.Fatalf("save: %d", c)
	}
	w := httptest.NewRecorder()
	s.getNotify(w, httptest.NewRequest("GET", "/api/notify", nil))
	if b := w.Body.String(); strings.Contains(b, "pw-1") || strings.Contains(b, "token-1") {
		t.Fatalf("a secret went to the page: %s", b)
	}
	var got struct {
		PasswordSet bool          `json:"password_set"`
		URLSet      bool          `json:"url_set"`
		Config      notify.Config `json:"config"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || !got.PasswordSet || !got.URLSet {
		t.Fatalf("%v %+v", err, got)
	}
	// the page sends back what it showed: the secrets are kept
	got.Config.MinSev = 3
	b, _ := json.Marshal(got.Config)
	if c := post(string(b)); c != 200 {
		t.Fatalf("resave: %d", c)
	}
	c := n.Config()
	if c.Email.Password != "pw-1" || c.Webhook.URL != "https://hooks.slack.com/services/T/B/token-1" || c.MinSev != 3 {
		t.Fatalf("after resave: %+v", c)
	}
	// another user name drops the old password
	got.Config.Email.User = "v"
	b, _ = json.Marshal(got.Config)
	post(string(b))
	if n.Config().Email.Password != "" {
		t.Error("the password of another user was kept")
	}
}

func TestNotifyNeedsRegistration(t *testing.T) {
	s := &Server{Notify: notify.New("")}
	w := httptest.NewRecorder()
	s.putNotify(w, httptest.NewRequest("POST", "/api/notify", strings.NewReader(`{"enabled":true,"webhook":{"enabled":true,"format":"json","url":"https://example.com/h"},"email":{"security":"starttls"}}`)))
	if w.Code != 403 || !strings.Contains(w.Body.String(), "not_registered") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	s.testNotify(w, httptest.NewRequest("POST", "/api/notify/test", nil))
	if w.Code != 403 {
		t.Fatalf("test: %d", w.Code)
	}
	// turned off, the settings can still be kept
	w = httptest.NewRecorder()
	s.putNotify(w, httptest.NewRequest("POST", "/api/notify", strings.NewReader(`{"enabled":false,"email":{"security":"starttls"},"webhook":{"format":"json"}}`)))
	if w.Code != 200 {
		t.Fatalf("off: %d %s", w.Code, w.Body)
	}
}
