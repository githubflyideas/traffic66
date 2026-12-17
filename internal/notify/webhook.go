package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

var webClient = &http.Client{
	Timeout: 20 * time.Second,
	// a redirect could carry the body somewhere else; the address saved
	// is the one that is used
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// webhookBody is the body for a format.
func webhookBody(h Webhook, subject, body string, evs []Event) any {
	text := body
	switch h.Format {
	case "slack":
		return map[string]any{"text": text}
	case "telegram":
		return map[string]any{"chat_id": strings.TrimSpace(h.ChatID), "text": clipText(text, 4000), "disable_web_page_preview": true}
	case "wecom":
		return map[string]any{"msgtype": "text", "text": map[string]any{"content": clipText(text, 2000)}}
	case "feishu":
		return map[string]any{"msg_type": "text", "content": map[string]any{"text": text}}
	}
	return map[string]any{"source": "traffic66", "subject": subject, "text": text, "events": evs}
}

func postWebhook(ctx context.Context, h Webhook, subject, body string, evs []Event) error {
	b, err := json.Marshal(webhookBody(h, subject, body, evs))
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, h.URL, bytes.NewReader(b))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "traffic66")
	resp, err := webClient.Do(req)
	if err != nil {
		// the address can hold a token (Slack, Telegram): say where,
		// not the whole address
		if ue, ok := err.(*url.Error); ok {
			return fmt.Errorf("%s: %v", Redact(h.URL), ue.Err)
		}
		return err
	}
	defer resp.Body.Close()
	reply, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<10))
	if resp.StatusCode/100 != 2 {
		return fmt.Errorf("%s answered %s%s", Redact(h.URL), resp.Status, replyText(reply))
	}
	// the chat robots answer 200 and put the refusal in the body
	var r struct {
		OK      *bool  `json:"ok"`
		ErrCode *int   `json:"errcode"`
		Code    *int   `json:"code"`
		Msg     string `json:"errmsg"`
		Msg2    string `json:"msg"`
		Desc    string `json:"description"`
	}
	if json.Unmarshal(reply, &r) == nil {
		why := r.Msg + r.Msg2 + r.Desc
		switch {
		case r.OK != nil && !*r.OK,
			r.ErrCode != nil && *r.ErrCode != 0,
			h.Format == "feishu" && r.Code != nil && *r.Code != 0:
			return fmt.Errorf("%s refused the message: %s", Redact(h.URL), why)
		}
	}
	return nil
}

func replyText(b []byte) string {
	s := strings.TrimSpace(string(b))
	if s == "" {
		return ""
	}
	return ": " + clipText(s, 200)
}

func clipText(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

// Redact shows where an address goes without what it carries: the scheme
// and the host, the path and query cut off.
func Redact(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	return u.Scheme + "://" + u.Host + "/…"
}
