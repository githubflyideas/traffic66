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
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"
)

// SendMail sends one plain-text message through the server in e.
func SendMail(ctx context.Context, e Email, subject, body string) error {
	return SendMessage(ctx, e, Message{Subject: subject, Text: body})
}

// Message is what SendMessage sends: a plain text, the same as HTML when
// HTML is set (mail programs show the one they can), and files.
type Message struct {
	Subject, Text, HTML string
	Files               []Attachment
}

// Attachment is a file sent with a message.
type Attachment struct {
	Name, Type string
	Data       []byte
}

// SendMessage sends m through the server in e.
func SendMessage(ctx context.Context, e Email, m Message) error {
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
	msg := buildMessage(from, to, m, time.Now())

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

// buildMessage writes the message: the headers, then the text (with
// its HTML version beside it), then the files, with CRLF line ends.
func buildMessage(from *mail.Address, to []string, m Message, now time.Time) []byte {
	var b bytes.Buffer
	h := func(k, v string) { b.WriteString(k + ": " + v + "\r\n") }
	h("From", from.String())
	h("To", strings.Join(to, ", "))
	h("Subject", mime.QEncoding.Encode("utf-8", oneLine(m.Subject)))
	h("Date", now.Format(time.RFC1123Z))
	h("Message-ID", "<"+randHex(12)+"@"+domainOf(from.Address)+">")
	h("MIME-Version", "1.0")
	h("Auto-Submitted", "auto-generated")

	// writeBody writes the text, or the text and the HTML as
	// alternatives, through w (nil: straight into the message).
	writeBody := func(w *multipart.Writer) {
		if m.HTML == "" {
			if w == nil {
				h("Content-Type", "text/plain; charset=utf-8")
				h("Content-Transfer-Encoding", "quoted-printable")
				b.WriteString("\r\n")
				writeQP(&b, m.Text)
				return
			}
			textPart(w, "text/plain", m.Text)
			return
		}
		var alt *multipart.Writer
		if w == nil {
			alt = multipart.NewWriter(&b)
			h("Content-Type", `multipart/alternative; boundary="`+alt.Boundary()+`"`)
			b.WriteString("\r\n")
		} else {
			var ab bytes.Buffer
			alt = multipart.NewWriter(&ab)
			defer func() {
				pw, _ := w.CreatePart(textproto.MIMEHeader{"Content-Type": {`multipart/alternative; boundary="` + alt.Boundary() + `"`}})
				_, _ = pw.Write(ab.Bytes())
			}()
		}
		textPart(alt, "text/plain", m.Text)
		textPart(alt, "text/html", m.HTML)
		_ = alt.Close()
	}
	if len(m.Files) == 0 {
		writeBody(nil)
		return b.Bytes()
	}
	mw := multipart.NewWriter(&b)
	h("Content-Type", `multipart/mixed; boundary="`+mw.Boundary()+`"`)
	b.WriteString("\r\n")
	writeBody(mw)
	for _, f := range m.Files {
		typ := f.Type
		if typ == "" {
			typ = "application/octet-stream"
		}
		name := mime.QEncoding.Encode("utf-8", oneLine(f.Name))
		pw, _ := mw.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {typ + `; name="` + name + `"`},
			"Content-Disposition":       {`attachment; filename="` + name + `"`},
			"Content-Transfer-Encoding": {"base64"},
		})
		var fb bytes.Buffer
		writeBase64(&fb, f.Data)
		_, _ = pw.Write(fb.Bytes())
	}
	_ = mw.Close()
	return b.Bytes()
}

func textPart(w *multipart.Writer, typ, s string) {
	pw, _ := w.CreatePart(textproto.MIMEHeader{
		"Content-Type":              {typ + "; charset=utf-8"},
		"Content-Transfer-Encoding": {"quoted-printable"},
	})
	var b bytes.Buffer
	writeQP(&b, s)
	_, _ = pw.Write(b.Bytes())
}

func writeQP(b *bytes.Buffer, s string) {
	q := quotedprintable.NewWriter(b)
	_, _ = q.Write([]byte(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n")))
	_ = q.Close()
	b.WriteString("\r\n")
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
