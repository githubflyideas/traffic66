package notify

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

func alertFinding(id int64, rule string) store.Finding {
	ev := map[string]any{"auto": true, "base": 4e9, "for": 10.0, "vip_of": "Shop"}
	if rule == "surge" {
		ev["rise"] = 150.0
	} else {
		ev["fall"] = 60.0
	}
	return store.Finding{ID: id, Kind: "volume", Src: "203.0.113.50", Port: rule, First: time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC), Ev: ev}
}

func TestWanted(t *testing.T) {
	if !Wanted(alertFinding(1, "surge")) || !Wanted(alertFinding(1, "drop")) {
		t.Error("the alert rule's rise and fall are not wanted")
	}
	hand := alertFinding(1, "drop")
	delete(hand.Ev, "auto")
	ok := alertFinding(1, "drop")
	ok.Kind = "volume_ok"
	max := alertFinding(1, "max")
	for _, f := range []store.Finding{hand, ok, max, {Kind: "scan"}} {
		if Wanted(f) {
			t.Errorf("%s/%s from an inventory line or a recovery is wanted", f.Kind, f.Port)
		}
	}
}

func TestCheck(t *testing.T) {
	ok := Defaults()
	ok.Enabled, ok.Webhook = true, "https://example.com/hook"
	if err := ok.Check(); err != nil {
		t.Fatal(err)
	}
	bad := []func(c *Config){
		func(c *Config) { c.Webhook = "" },                  // on with nowhere to send
		func(c *Config) { c.Webhook = "ftp://example.com" }, // not http
		func(c *Config) { c.MinBase = 0 },
		func(c *Config) { c.Surge, c.Drop = 0, 0 },
		func(c *Config) { c.Drop = 100 },
		func(c *Config) { c.For = 3 },
		func(c *Config) { c.PerHour = 0 },
		func(c *Config) { c.SMTP = "mail.example.com" }, // no port
		func(c *Config) { c.SMTP, c.From, c.To = "mail.example.com:587", "x", []string{"a@example.com"} },
		func(c *Config) { c.SMTP, c.From, c.To = "mail.example.com:587", "t@example.com", nil },
		func(c *Config) { c.WebhookFormat = "telegram" },
	}
	for i, f := range bad {
		c := ok
		f(&c)
		if c.Check() == nil {
			t.Errorf("case %d: %+v accepted", i, c)
		}
	}
}

func TestSaveLoad(t *testing.T) {
	dir := t.TempDir()
	n, err := Load(dir)
	if err != nil || n.Config().PerHour != 30 {
		t.Fatalf("defaults: %+v %v", n.Config(), err)
	}
	c := Defaults()
	c.Enabled, c.SMTP, c.SMTPPass, c.From, c.To = true, "mail.example.com:465", "secret", "t@example.com", []string{"noc@example.com"}
	if err := n.Save(c); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(dir, "notify.json"))
	if err != nil {
		t.Fatal(err)
	}
	// Windows keeps no Unix permission bits: the mode reads 666 there
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Errorf("settings file mode %v, want 600", fi.Mode().Perm())
	}
	n2, err := Load(dir)
	if err != nil || n2.Config().SMTPPass != "secret" || !n2.Config().Enabled {
		t.Errorf("reloaded %+v %v", n2.Config(), err)
	}
}

// The alerts of one run go as one message; at most PerHour messages go in
// an hour, and what was held back over that is told once the hour allows.
func TestFlushLimit(t *testing.T) {
	n, _ := Load("")
	c := Defaults()
	c.Enabled, c.Webhook, c.PerHour = true, "https://example.com/hook", 2
	n.cfg = c
	var sent []Message
	n.send = func(_ context.Context, _ Config, m Message) error { sent = append(sent, m); return nil }
	t0 := time.Date(2026, 12, 17, 8, 0, 0, 0, time.UTC)
	ctx := context.Background()
	n.flush(ctx, []store.Finding{alertFinding(1, "surge"), alertFinding(2, "drop")}, t0)
	n.flush(ctx, []store.Finding{alertFinding(3, "drop")}, t0.Add(time.Minute))
	n.flush(ctx, []store.Finding{alertFinding(4, "drop"), alertFinding(5, "surge")}, t0.Add(2*time.Minute)) // over the limit
	n.flush(ctx, nil, t0.Add(30*time.Minute))                                                               // still within the hour
	if len(sent) != 2 || len(sent[0].Alerts) != 2 || sent[0].Subject != "traffic66: 2 traffic alerts" {
		t.Fatalf("sent %+v", sent)
	}
	if st := n.Stats(); st.Sent != 2 || st.Held != 2 {
		t.Errorf("stats %+v", st)
	}
	n.flush(ctx, nil, t0.Add(61*time.Minute)) // the hour allows one more: the summary
	if len(sent) != 3 || sent[2].Held != 2 || !strings.Contains(sent[2].Text, "2 more alerts were not sent") {
		t.Fatalf("summary %+v", sent)
	}
	n.flush(ctx, nil, t0.Add(62*time.Minute)) // nothing left to tell
	if len(sent) != 3 {
		t.Errorf("an empty message went: %+v", sent[3:])
	}
	// off: nothing goes, and nothing waits
	n.cfg.Enabled = false
	n.flush(ctx, []store.Finding{alertFinding(6, "drop")}, t0.Add(3*time.Hour))
	if len(sent) != 3 {
		t.Errorf("sent while off")
	}
}

func TestCompose(t *testing.T) {
	m := Compose([]store.Finding{alertFinding(1, "drop")}, 0)
	if m.Subject != "traffic66: traffic drop on 203.0.113.50" {
		t.Errorf("subject %q", m.Subject)
	}
	want := "203.0.113.50 (Shop): traffic fell to 1.60 Gbit/s, -60 % against the usual 4.00 Gbit/s, for 10 minutes since 2026-12-17 08:00 UTC.\n"
	if m.Text != want {
		t.Errorf("text\n%q\nwant\n%q", m.Text, want)
	}
}

func TestWebhook(t *testing.T) {
	var got map[string]any
	answer := `{"errcode":0,"errmsg":"ok"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &got)
		io.WriteString(w, answer)
	}))
	defer srv.Close()
	c := Defaults()
	c.Webhook, c.WebhookFormat = srv.URL, "wecom"
	m := Compose([]store.Finding{alertFinding(1, "surge")}, 0)
	if err := sendWebhook(context.Background(), c, m); err != nil {
		t.Fatal(err)
	}
	if got["msgtype"] != "text" || !strings.Contains(got["text"].(map[string]any)["content"].(string), "traffic rose") {
		t.Errorf("wecom body %v", got)
	}
	answer = `{"errcode":93000,"errmsg":"invalid webhook url"}`
	if err := sendWebhook(context.Background(), c, m); err == nil || !strings.Contains(err.Error(), "93000") {
		t.Errorf("a refusal in the body was not read: %v", err)
	}
	c.WebhookFormat = "feishu"
	answer = `{"code":0}`
	if err := sendWebhook(context.Background(), c, m); err != nil || got["msg_type"] != "text" {
		t.Errorf("feishu: %v %v", got, err)
	}
	c.WebhookFormat = "json"
	if err := sendWebhook(context.Background(), c, m); err != nil || got["source"] != "traffic66" || len(got["alerts"].([]any)) != 1 {
		t.Errorf("json: %v %v", got, err)
	}
}

// A mail server on the local network without encryption or sign-in.
func TestMail(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	data := make(chan string, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		r := bufio.NewReader(conn)
		say := func(s string) { io.WriteString(conn, s+"\r\n") }
		say("220 test")
		var body strings.Builder
		inData := false
		for {
			line, err := r.ReadString('\n')
			if err != nil {
				return
			}
			if inData {
				if line == ".\r\n" {
					inData = false
					data <- body.String()
					say("250 ok")
					continue
				}
				body.WriteString(line)
				continue
			}
			switch cmd := strings.ToUpper(strings.TrimSpace(line)); {
			case strings.HasPrefix(cmd, "EHLO"):
				say("250 test")
			case cmd == "DATA":
				inData = true
				say("354 go")
			case cmd == "QUIT":
				say("221 bye")
				return
			default:
				say("250 ok")
			}
		}
	}()
	c := Defaults()
	c.SMTP, c.SMTPTLS, c.From, c.To = ln.Addr().String(), "none", "traffic66@example.com", []string{"noc@example.com"}
	if err := sendMail(context.Background(), c, Compose([]store.Finding{alertFinding(1, "drop")}, 0)); err != nil {
		t.Fatal(err)
	}
	msg := <-data
	if !strings.Contains(msg, "Subject: traffic66: traffic drop on 203.0.113.50") || !strings.Contains(msg, "To: <noc@example.com>") {
		t.Fatalf("message\n%s", msg)
	}
	_, b64, _ := strings.Cut(msg, "\r\n\r\n")
	text, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(b64, "\r\n", ""))
	if err != nil || !strings.Contains(string(text), "traffic fell to 1.60 Gbit/s") {
		t.Errorf("body %q %v", text, err)
	}
	// STARTTLS asked of a server that does not offer it is refused
	c.SMTPTLS = "starttls"
	go func() {
		conn, err := ln.Accept()
		if err == nil {
			io.WriteString(conn, "220 test\r\n")
			bufio.NewReader(conn).ReadString('\n')
			io.WriteString(conn, "250 test\r\n")
			time.Sleep(100 * time.Millisecond)
			conn.Close()
		}
	}()
	if err := sendMail(context.Background(), c, Message{Subject: "x"}); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Errorf("no STARTTLS: %v", err)
	}
}

// The key in a webhook's address is not in the errors, which are shown
// and logged, and a refusal's body is not passed on.
func TestWebhookErrorsKeepTheKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, "inner page text")
	}))
	defer srv.Close()
	m := Compose([]store.Finding{alertFinding(1, "surge")}, 0)
	c := Defaults()
	c.Webhook = srv.URL + "/send?key=SECRET-1"
	err := sendWebhook(context.Background(), c, m)
	if err == nil || strings.Contains(err.Error(), "SECRET-1") || strings.Contains(err.Error(), "inner page") || !strings.Contains(err.Error(), "403") {
		t.Errorf("refused: %v", err)
	}
	c.Webhook = "http://127.0.0.1:1/send?key=SECRET-2"
	err = sendWebhook(context.Background(), c, m)
	if err == nil || strings.Contains(err.Error(), "SECRET-2") || !strings.Contains(err.Error(), "127.0.0.1:1") {
		t.Errorf("unreachable: %v", err)
	}
	if got := RedactURL("https://hooks.example.com/services/T/B/X?y=1"); got != "https://hooks.example.com/…" {
		t.Errorf("redacted %q", got)
	}
}
func TestConfigValidateIPv6SMTP(t *testing.T) {
	c := Defaults()
	c.Enabled = true
	c.SMTP = "[::1]:587"
	c.From = "alerts@example.org"
	c.To = []string{"noc@example.org"}
	if err := c.Check(); err != nil {
		t.Fatalf("expected IPv6 SMTP address to validate, got: %v", err)
	}
	c.SMTP = "[2001:db8::1]:465"
	c.SMTPTLS = "tls"
	if err := c.Check(); err != nil {
		t.Fatalf("expected IPv6 TLS SMTP address to validate, got: %v", err)
	}
	c.SMTP = "::1:587"
	if err := c.Check(); err == nil {
		t.Fatal("expected unbracketed IPv6 SMTP address to fail validation")
	}
}
