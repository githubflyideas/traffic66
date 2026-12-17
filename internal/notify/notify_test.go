package notify

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"net/mail"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

func TestCheck(t *testing.T) {
	ok := Defaults()
	ok.Enabled = true
	ok.Email = Email{Enabled: true, Host: "mail.example.com", Security: "starttls", From: "t66@example.com", To: "a@example.com; b@example.com"}
	if err := ok.Check(); err != nil {
		t.Fatal(err)
	}
	if ok.Email.Port != 587 {
		t.Errorf("port %d, want 587 filled in", ok.Email.Port)
	}
	bad := map[string]func(c *Config){
		"no channel":  func(c *Config) { c.Email.Enabled = false },
		"severity":    func(c *Config) { c.MinSev = 4 },
		"quiet":       func(c *Config) { c.QuietMin = -1 },
		"host":        func(c *Config) { c.Email.Host = "" },
		"from":        func(c *Config) { c.Email.From = "nobody" },
		"to":          func(c *Config) { c.Email.To = "" },
		"to garbage":  func(c *Config) { c.Email.To = "x@" },
		"security":    func(c *Config) { c.Email.Security = "ssl" },
		"base url":    func(c *Config) { c.BaseURL = "flows.example.com" },
		"webhook url": func(c *Config) { c.Webhook = Webhook{Enabled: true, Format: "json", URL: "ftp://x"} },
		"format":      func(c *Config) { c.Webhook.Format = "xml" },
		"telegram chat": func(c *Config) {
			c.Webhook = Webhook{Enabled: true, Format: "telegram", URL: "https://api.telegram.org/botX/sendMessage"}
		},
	}
	for name, f := range bad {
		c := ok
		f(&c)
		if err := c.Check(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestConfigKeptAndSecret(t *testing.T) {
	file := filepath.Join(t.TempDir(), "notify.json")
	n := New(file)
	c := n.Config()
	c.Webhook = Webhook{Enabled: true, Format: "slack", URL: "https://hooks.slack.com/services/T0/B0/secret"}
	c.Enabled = true
	if err := n.SetConfig(c); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm()&0o077 != 0 {
		t.Errorf("settings file mode %v: others can read the webhook token", fi.Mode().Perm())
	}
	if got := New(file).Config(); got.Webhook.URL != c.Webhook.URL || !got.Enabled {
		t.Errorf("read back %+v", got)
	}
	if r := Redact(c.Webhook.URL); r != "https://hooks.slack.com/…" {
		t.Errorf("redacted %q", r)
	}
}

func TestFindingFilteredBySeverity(t *testing.T) {
	n := New("")
	c := n.Config()
	c.Enabled, c.MinSev = true, 3
	c.Webhook = Webhook{Enabled: true, Format: "json", URL: "http://127.0.0.1:1/"}
	if err := n.SetConfig(c); err != nil {
		t.Fatal(err)
	}
	n.Finding(store.Finding{ID: 1, Kind: "scan", Sev: 2, Src: "10.0.0.1", Port: "22/tcp"})
	n.Finding(store.Finding{ID: 2, Kind: "scan", Sev: 3, Src: "10.0.0.2", Port: "22/tcp"})
	if len(n.in) != 1 {
		t.Fatalf("%d queued, want only the high one", len(n.in))
	}
	e := <-n.in
	if !strings.Contains(e.Text, "10.0.0.2 scanned the network on port 22") {
		t.Errorf("text %q", e.Text)
	}
	n.Allowed = func() bool { return false }
	n.Finding(store.Finding{ID: 3, Kind: "scan", Sev: 3, Src: "10.0.0.3"})
	if len(n.in) != 0 {
		t.Error("queued while not allowed")
	}
}

func TestBatchAndHourlyCap(t *testing.T) {
	n := New("")
	c := n.Config()
	c.Enabled = true
	c.Webhook = Webhook{Enabled: true, Format: "json", URL: "http://127.0.0.1:1/"}
	if err := n.SetConfig(c); err != nil {
		t.Fatal(err)
	}
	n.Wait, n.PerHour = 20*time.Millisecond, 1
	var mu sync.Mutex
	var got [][]Event
	n.send = func(_ context.Context, _ Config, _, _ string, evs []Event) error {
		mu.Lock()
		got = append(got, evs)
		mu.Unlock()
		return nil
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go n.Run(ctx)
	for i := 0; i < 5; i++ {
		n.Push(Event{Kind: "quiet", Text: "e" + strconv.Itoa(i)})
	}
	waitFor(t, func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 1 })
	mu.Lock()
	if len(got[0]) != 5 {
		t.Errorf("first message carried %d events, want 5 together", len(got[0]))
	}
	mu.Unlock()
	// the cap is reached: this one waits, and is counted as waiting
	n.Push(Event{Kind: "quiet", Text: "late"})
	waitFor(t, func() bool { return n.Stats().Waiting == 1 })
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	if len(got) != 1 {
		t.Errorf("%d messages, want 1 within the hour", len(got))
	}
	mu.Unlock()
	if s := n.Stats(); s.Sent != 1 {
		t.Errorf("stats %+v", s)
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for i := 0; i < 200; i++ {
		if ok() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("timed out")
}

func TestCompose(t *testing.T) {
	at := time.Date(2026, 1, 2, 3, 4, 0, 0, time.Local)
	s, b := Compose([]Event{{Kind: "finding", Sev: 3, At: at, Text: "x scanned", Link: "https://f/#v=findings&finding=1"}}, 0, "https://f/")
	if s != "traffic66: [high] x scanned" {
		t.Errorf("subject %q", s)
	}
	if !strings.Contains(b, "2026-01-02 03:04") || !strings.Contains(b, "https://f/#v=findings&finding=1") {
		t.Errorf("body %q", b)
	}
	s, b = Compose([]Event{{Kind: "quiet", Text: "a"}, {Kind: "back", Text: "b"}}, 3, "")
	if !strings.HasPrefix(s, "traffic66: 5 events") || !strings.Contains(b, "3 more events") {
		t.Errorf("subject %q body %q", s, b)
	}
}

func TestExportersQuietAndBack(t *testing.T) {
	n := New("")
	c := n.Config()
	c.Enabled, c.QuietMin = true, 10
	c.Webhook = Webhook{Enabled: true, Format: "json", URL: "http://127.0.0.1:1/"}
	if err := n.SetConfig(c); err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	seen := map[string]time.Time{"192.0.2.1": t0}
	x := &Exporters{N: n, Seen: func() map[string]time.Time { return seen }, Name: func(string) string { return "edge-1" }}
	x.Check(t0.Add(5 * time.Minute))
	if len(n.in) != 0 {
		t.Fatal("reported before the minutes passed")
	}
	delete(seen, "192.0.2.1") // the collector forgot it
	x.Check(t0.Add(11 * time.Minute))
	x.Check(t0.Add(12 * time.Minute))
	if len(n.in) != 1 {
		t.Fatalf("%d events, want one quiet", len(n.in))
	}
	if e := <-n.in; e.Kind != "quiet" || !strings.Contains(e.Text, "edge-1 (192.0.2.1) has sent no flow records for 11 minutes") {
		t.Errorf("%+v", e)
	}
	seen["192.0.2.1"] = t0.Add(20 * time.Minute)
	x.Check(t0.Add(20 * time.Minute))
	if e := <-n.in; e.Kind != "back" {
		t.Errorf("%+v", e)
	}
}

func TestWebhookFormats(t *testing.T) {
	var body map[string]any
	reply := `{"ok":true}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body = nil
		_ = json.Unmarshal(b, &body)
		io.WriteString(w, reply)
	}))
	defer srv.Close()
	evs := []Event{{Kind: "test", Text: "hello"}}
	for format, key := range map[string]string{"json": "events", "slack": "text", "telegram": "chat_id", "wecom": "msgtype", "feishu": "msg_type"} {
		if err := postWebhook(context.Background(), Webhook{URL: srv.URL + "/hook?token=s", Format: format, ChatID: "42"}, "s", "hello", evs); err != nil {
			t.Fatalf("%s: %v", format, err)
		}
		if _, ok := body[key]; !ok {
			t.Errorf("%s: body %v has no %q", format, body, key)
		}
	}
	reply = `{"errcode":310000,"errmsg":"keywords not in content"}`
	err := postWebhook(context.Background(), Webhook{URL: srv.URL + "/robot/send?access_token=secret", Format: "wecom"}, "s", "x", evs)
	if err == nil || !strings.Contains(err.Error(), "keywords not in content") {
		t.Errorf("refusal not reported: %v", err)
	}
	if strings.Contains(err.Error(), "secret") {
		t.Errorf("token in the error: %v", err)
	}
}

// fakeSMTP is enough of a mail server to receive one message.
func fakeSMTP(t *testing.T, ext string) (port int, got chan string) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	got = make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		tp := textproto.NewConn(c)
		tp.PrintfLine("220 fake")
		for {
			line, err := tp.ReadLine()
			if err != nil {
				return
			}
			switch cmd := strings.ToUpper(strings.Fields(line + " x")[0]); cmd {
			case "EHLO", "HELO":
				tp.PrintfLine("250-fake%s\r\n250 8BITMIME", ext)
			case "DATA":
				tp.PrintfLine("354 go")
				b, _ := tp.ReadDotBytes()
				got <- string(b)
				tp.PrintfLine("250 ok")
			case "QUIT":
				tp.PrintfLine("221 bye")
				return
			default:
				tp.PrintfLine("250 ok")
			}
		}
	}()
	return l.Addr().(*net.TCPAddr).Port, got
}

func TestSendMail(t *testing.T) {
	port, got := fakeSMTP(t, "")
	e := Email{Host: "127.0.0.1", Port: port, Security: "none", From: "traffic66 <t66@example.com>", To: "noc@example.com"}
	body := "line one\n.starts with a dot\n中文"
	if err := SendMail(context.Background(), e, "流量 alert", body); err != nil {
		t.Fatal(err)
	}
	msg := <-got
	r := textproto.NewReader(bufio.NewReader(strings.NewReader(msg)))
	h, err := r.ReadMIMEHeader()
	if err != nil {
		t.Fatal(err)
	}
	if h.Get("Subject") != "=?utf-8?q?=E6=B5=81=E9=87=8F_alert?=" || h.Get("To") != "noc@example.com" {
		t.Errorf("headers %v", h)
	}
	if !strings.Contains(msg, ".starts with a dot") || !strings.Contains(msg, "=E4=B8=AD=E6=96=87") {
		t.Errorf("message %q", msg)
	}
}

func TestSendMailNeedsStartTLS(t *testing.T) {
	port, _ := fakeSMTP(t, "")
	e := Email{Host: "127.0.0.1", Port: port, Security: "starttls", From: "t66@example.com", To: "noc@example.com"}
	if err := SendMail(context.Background(), e, "s", "b"); err == nil || !strings.Contains(err.Error(), "STARTTLS") {
		t.Errorf("err %v", err)
	}
}

func TestLastPeriod(t *testing.T) {
	loc := time.FixedZone("X", 9*3600)
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	for _, c := range []struct {
		kind, now, from, to string
	}{
		{"day", "2026-12-17 07:00", "2026-12-16", "2026-12-17"},
		{"day", "2026-12-17 06:59", "2026-12-15", "2026-12-16"},
		{"week", "2026-12-17 12:00", "2026-12-07", "2026-12-14"}, // Thursday
		{"week", "2026-12-14 06:00", "2026-11-30", "2026-12-07"}, // Monday before the hour
		{"week", "2026-12-14 07:00", "2026-12-07", "2026-12-14"},
		{"month", "2026-12-01 07:00", "2026-11-01", "2026-12-01"},
		{"month", "2026-12-01 06:00", "2026-10-01", "2026-11-01"},
		{"month", "2026-01-20 07:00", "2025-12-01", "2026-01-01"},
	} {
		f, to := LastPeriod(c.kind, 7, at(c.now))
		if f.Format("2006-01-02") != c.from || to.Format("2006-01-02") != c.to || f.Hour() != 0 {
			t.Errorf("%s at %s: %v – %v, want %s – %s", c.kind, c.now, f, to, c.from, c.to)
		}
	}
}

func TestCheckReport(t *testing.T) {
	c := Defaults()
	c.Report.Enabled = true
	if err := c.Check(); err == nil {
		t.Fatal("report on without a mail server accepted")
	}
	c.Email = Email{Host: "smtp.example.com", Security: "tls", From: "t66@example.com"}
	if err := c.Check(); err == nil {
		t.Fatal("report on without recipients accepted")
	}
	c.Report.To = "boss@example.com"
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	c.Report.Hour = 24
	if err := c.Check(); err == nil {
		t.Fatal("hour 24 accepted")
	}
}

func TestMessageWithHTMLAndFile(t *testing.T) {
	from := &mail.Address{Name: "t66", Address: "t66@example.com"}
	raw := buildMessage(from, []string{"a@example.com"}, Message{Subject: "s", Text: "plain", HTML: "<b>rich</b>",
		Files: []Attachment{{Name: "r.csv", Type: "text/csv", Data: []byte("a,b\n1,2\n")}}}, time.Now())
	msg, err := mail.ReadMessage(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	typ, params, _ := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if typ != "multipart/mixed" {
		t.Fatal(typ)
	}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	var kinds []string
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		pt, pp, _ := mime.ParseMediaType(p.Header.Get("Content-Type"))
		kinds = append(kinds, pt)
		if pt == "multipart/alternative" {
			ar := multipart.NewReader(p, pp["boundary"])
			for {
				q, err := ar.NextPart()
				if err != nil {
					break
				}
				qt, _, _ := mime.ParseMediaType(q.Header.Get("Content-Type"))
				b, _ := io.ReadAll(q) // multipart decodes quoted-printable
				kinds = append(kinds, qt+"="+strings.TrimSpace(string(b)))
			}
		}
		if pt == "text/csv" {
			b, _ := io.ReadAll(base64.NewDecoder(base64.StdEncoding, p))
			kinds = append(kinds, "csv="+string(b))
		}
	}
	want := "multipart/alternative text/plain=plain text/html=<b>rich</b> text/csv csv=a,b\n1,2\n"
	if got := strings.Join(kinds, " "); got != want {
		t.Errorf("parts %q, want %q", got, want)
	}
}
