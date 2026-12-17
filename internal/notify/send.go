package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net"
	"net/http"
	"net/mail"
	"net/smtp"
	"net/url"
	"strings"
	"time"
)

const sendTimeout = 20 * time.Second

// sendMail sends m to c.To through c.SMTP: TLS from the first byte
// ("tls", usually port 465), STARTTLS that must succeed ("starttls",
// usually 587 or 25), or neither ("none", a relay on the local network).
func sendMail(ctx context.Context, c Config, m Message) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	host, _, err := net.SplitHostPort(c.SMTP)
	if err != nil {
		return err
	}
	d := &net.Dialer{}
	var conn net.Conn
	if c.SMTPTLS == "tls" {
		conn, err = (&tls.Dialer{NetDialer: d, Config: &tls.Config{ServerName: host}}).DialContext(ctx, "tcp", c.SMTP)
	} else {
		conn, err = d.DialContext(ctx, "tcp", c.SMTP)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	cl, err := smtp.NewClient(conn, host)
	if err != nil {
		return err
	}
	defer cl.Close()
	if c.SMTPTLS == "starttls" {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS")
		}
		if err := cl.StartTLS(&tls.Config{ServerName: host}); err != nil {
			return err
		}
	}
	if c.SMTPUser != "" {
		if ok, _ := cl.Extension("AUTH"); !ok {
			return errors.New("the mail server does not offer a sign-in")
		}
		if err := cl.Auth(smtp.PlainAuth("", c.SMTPUser, c.SMTPPass, host)); err != nil {
			return err
		}
	}
	from, err := mail.ParseAddress(c.From)
	if err != nil {
		return err
	}
	if err := cl.Mail(from.Address); err != nil {
		return err
	}
	var to []string
	for _, a := range c.To {
		p, err := mail.ParseAddress(a)
		if err != nil {
			return err
		}
		if err := cl.Rcpt(p.Address); err != nil {
			return err
		}
		to = append(to, p.String())
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(mailBytes(from.String(), to, m, time.Now())); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

// mailBytes is the message as sent: plain text in UTF-8, the body in
// base64 so that no line is too long for a relay.
func mailBytes(from string, to []string, m Message, now time.Time) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "From: %s\r\nTo: %s\r\nSubject: %s\r\nDate: %s\r\n", from, strings.Join(to, ", "),
		mime.QEncoding.Encode("utf-8", m.Subject), now.Format(time.RFC1123Z))
	b.WriteString("MIME-Version: 1.0\r\nContent-Type: text/plain; charset=utf-8\r\nContent-Transfer-Encoding: base64\r\n\r\n")
	enc := base64.StdEncoding.EncodeToString([]byte(strings.ReplaceAll(m.Text, "\n", "\r\n")))
	for len(enc) > 76 {
		b.WriteString(enc[:76] + "\r\n")
		enc = enc[76:]
	}
	b.WriteString(enc + "\r\n")
	return b.Bytes()
}

// webhookBody is m in the shape the chosen service reads.
func webhookBody(format string, m Message) ([]byte, error) {
	text := m.Subject + "\n" + m.Text
	switch format {
	case "wecom", "dingtalk": // WeCom and DingTalk group robots
		return json.Marshal(map[string]any{"msgtype": "text", "text": map[string]string{"content": text}})
	case "feishu": // Feishu / Lark custom bot
		return json.Marshal(map[string]any{"msg_type": "text", "content": map[string]string{"text": text}})
	case "slack":
		return json.Marshal(map[string]string{"text": text})
	}
	alerts := m.Alerts
	if alerts == nil {
		alerts = []Alert{}
	}
	return json.Marshal(map[string]any{"source": "traffic66", "title": m.Subject, "text": m.Text, "alerts": alerts, "held": m.Held})
}

// RedactURL is a URL as it may be shown or logged: its scheme and host,
// without the path and query that carry a chat webhook's key.
func RedactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return "the webhook"
	}
	return u.Scheme + "://" + u.Host + "/…"
}

// sendWebhook posts m to c.Webhook. The robots of WeCom, DingTalk and
// Feishu answer 200 to a refusal too, with the reason in the body: that
// is read as well.
func sendWebhook(ctx context.Context, c Config, m Message) error {
	body, err := webhookBody(c.WebhookFormat, m)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Webhook, bytes.NewReader(body))
	if err != nil {
		return errors.New("the webhook is not a valid URL")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "traffic66")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		// the address of a chat webhook carries its key: the error
		// names the host only
		var ue *url.Error
		if errors.As(err, &ue) {
			return fmt.Errorf("%s %s: %w", ue.Op, RedactURL(ue.URL), ue.Err)
		}
		return err
	}
	defer res.Body.Close()
	rb, _ := io.ReadAll(io.LimitReader(res.Body, 4096))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("%s answered %s", RedactURL(c.Webhook), res.Status)
	}
	var r struct {
		ErrCode *int   `json:"errcode"` // WeCom, DingTalk
		ErrMsg  string `json:"errmsg"`
		Code    *int   `json:"code"` // Feishu
		Msg     string `json:"msg"`
	}
	if c.WebhookFormat != "json" && c.WebhookFormat != "slack" && json.Unmarshal(rb, &r) == nil {
		if r.ErrCode != nil && *r.ErrCode != 0 {
			return fmt.Errorf("refused (%d): %s", *r.ErrCode, r.ErrMsg)
		}
		if r.Code != nil && *r.Code != 0 {
			return fmt.Errorf("refused (%d): %s", *r.Code, r.Msg)
		}
	}
	return nil
}
