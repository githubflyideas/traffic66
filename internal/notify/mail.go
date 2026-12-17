package notify

import (
	"context"
	"errors"
)

// SendMail sends a plain text message through the mail server of c, to
// the addresses given, or to c.To when none are.
func SendMail(ctx context.Context, c Config, to []string, subject, text string) error {
	if c.SMTP == "" || c.From == "" {
		return errors.New("no mail server is set on the Traffic alerts tab")
	}
	if len(to) > 0 {
		c.To = to
	}
	if len(c.To) == 0 {
		return errors.New("no recipient is set")
	}
	return sendMail(ctx, c, Message{Subject: subject, Text: text})
}
