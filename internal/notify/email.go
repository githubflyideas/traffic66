package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"time"
)

// SendMail sends one plain-text message through the server in e.
func SendMail(ctx context.Context, e Email, subject, body string) error {
	return SendMailParts(ctx, e, subject, body, nil)
}

// Attachment is a file sent with a message.
type Attachment struct {
	Name, Type string
	Data       []byte
}

// SendMailParts sends a plain-text message with files attached.
func SendMailParts(ctx context.Context, e Email, subject, body string, files []Attachment) error {
	from, err := mail.ParseAddress(e.From)
	if err != nil {
		return fmt.Errorf("sender address: %v", err)
	}
	to, err := Recipients(e.To)
	if err != nil {
		return err
	}
	if len(to) == 0 {
		return errors.New("no recipient address")
	}
	msg := buildMessage(from, to, subject, body, files, time.Now())

	addr := net.JoinHostPort(e.Host, strconv.Itoa(e.Port))
	d := net.Dialer{Timeout: 20 * time.Second}
	tc := &tls.Config{ServerName: e.Host, MinVersion: tls.VersionTLS12}
	var conn net.Conn
	if e.Security == "tls" {
		conn, err = (&tls.Dialer{NetDialer: &d, Config: tc}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = d.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	deadline := time.Now().Add(time.Minute)
	if dl, ok := ctx.Deadline(); ok && dl.Before(deadline) {
		deadline = dl
	}
	_ = conn.SetDeadline(deadline)
	c, err := smtp.NewClient(conn, e.Host)
	if err != nil {
		conn.Close()
		return err
	}
	defer c.Close()
	if e.Security == "starttls" {
		if ok, _ := c.Extension("STARTTLS"); !ok {
			return errors.New("the mail server does not offer STARTTLS; choose another connection security")
		}
		if err := c.StartTLS(tc); err != nil {
			return err
		}
	}
	if e.User != "" {
		ok, mechs := c.Extension("AUTH")
		if !ok {
			return errors.New("the mail server does not ask for a sign-in; leave the user name empty")
		}
		var a smtp.Auth
		if strings.Contains(" "+strings.ToUpper(mechs)+" ", " PLAIN ") {
			a = smtp.PlainAuth("", e.User, e.Password, e.Host)
		} else {
			a = &loginAuth{user: e.User, pass: e.Password, host: e.Host}
		}
		if err := c.Auth(a); err != nil {
			return fmt.Errorf("sign-in: %v", err)
		}
	}
	if err := c.Mail(from.Address); err != nil {
		return err
	}
	for _, r := range to {
		if err := c.Rcpt(r); err != nil {
			return fmt.Errorf("%s: %v", r, err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return c.Quit()
}

// buildMessage writes the message: headers, then the text, then the
// files, each part with CRLF line ends.
func buildMessage(from *mail.Address, to []string, subject, body string, files []Attachment, now time.Time) []byte {
	var b bytes.Buffer
	h := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	h("From", from.String())
	h("To", strings.Join(to, ", "))
	h("Subject", mime.QEncoding.Encode("utf-8", oneLine(subject)))
	h("Date", now.Format(time.RFC1123Z))
	h("Message-ID", "<"+randHex(12)+"@"+domainOf(from.Address)+">")
	h("MIME-Version", "1.0")
	h("Auto-Submitted", "auto-generated")
	text := func() {
		h("Content-Type", "text/plain; charset=utf-8")
		h("Content-Transfer-Encoding", "quoted-printable")
		b.WriteString("\r\n")
		q := quotedprintable.NewWriter(&b)
		_, _ = q.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(body, "\r\n", "\n"), "\n", "\r\n")))
		_ = q.Close()
		b.WriteString("\r\n")
	}
	if len(files) == 0 {
		text()
		return b.Bytes()
	}
	bound := "t66-" + randHex(12)
	h("Content-Type", `multipart/mixed; boundary="`+bound+`"`)
	b.WriteString("\r\n--" + bound + "\r\n")
	text()
	for _, f := range files {
		b.WriteString("--" + bound + "\r\n")
		typ := f.Type
		if typ == "" {
			typ = "application/octet-stream"
		}
		name := mime.QEncoding.Encode("utf-8", oneLine(f.Name))
		h("Content-Type", typ+`; name="`+name+`"`)
		h("Content-Disposition", `attachment; filename="`+name+`"`)
		h("Content-Transfer-Encoding", "base64")
		b.WriteString("\r\n")
		writeBase64(&b, f.Data)
	}
	b.WriteString("--" + bound + "--\r\n")
	return b.Bytes()
}

func oneLine(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' || r == '"' {
			return ' '
		}
		return r
	}, s)
}

func domainOf(addr string) string {
	if _, d, ok := strings.Cut(addr, "@"); ok && d != "" {
		return d
	}
	return "traffic66.invalid"
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// loginAuth is the LOGIN mechanism, for servers that do not offer PLAIN.
// Like smtp.PlainAuth it sends the password only over TLS or to the
// machine itself.
type loginAuth struct {
	user, pass, host string
	step             int
}

func (a *loginAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	if !s.TLS && !isLocal(s.Name) {
		return "", nil, errors.New("unencrypted connection")
	}
	if s.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}
	return "LOGIN", nil, nil
}

func (a *loginAuth) Next(_ []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	a.step++
	switch a.step {
	case 1:
		return []byte(a.user), nil
	case 2:
		return []byte(a.pass), nil
	}
	return nil, errors.New("unexpected server challenge")
}

func isLocal(name string) bool {
	return name == "localhost" || name == "127.0.0.1" || name == "::1"
}

// writeBase64 writes data in base64, 76 characters a line.
func writeBase64(b *bytes.Buffer, data []byte) {
	s := base64.StdEncoding.EncodeToString(data)
	for len(s) > 76 {
		b.WriteString(s[:76] + "\r\n")
		s = s[76:]
	}
	b.WriteString(s + "\r\n")
}
