// Package notify tells people when something needs them: a new finding, a
// device that stopped sending flow records and one that started again. It
// sends by e-mail and to a webhook (a chat channel or any program that
// takes JSON).
//
// A message is never sent per event as it happens. Events wait a short
// while and go out together, and the number of messages an hour is capped:
// a busy night becomes a few messages that each list what happened, not a
// hundred that teach people to ignore them. Nothing is lost to the cap;
// what waits goes out with the next message.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/mail"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/detect"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Config is what the settings page sets. It is kept in the data
// directory; the password and the webhook address are secrets and are
// never sent back to the page in full.
type Config struct {
	Enabled bool `json:"enabled"`
	// MinSev is the least severity of a finding that is sent: 1 low,
	// 2 medium, 3 high; 0 sends no findings.
	MinSev int `json:"min_sev"`
	// QuietMin is how many minutes a device must have sent nothing before
	// it is reported; 0 reports no devices.
	QuietMin int `json:"quiet_min"`
	// BaseURL is the address the web UI is reached at, used for the link
	// to each finding; empty leaves the links out.
	BaseURL string  `json:"base_url"`
	Email   Email   `json:"email"`
	Webhook Webhook `json:"webhook"`
	// Report is the traffic report sent by e-mail after each day, week
	// or month, through the mail server above.
	Report Report `json:"report"`
}

// Report is when the scheduled report goes out and to whom.
type Report struct {
	Enabled bool   `json:"enabled"`
	Period  string `json:"period"` // see Periods
	Hour    int    `json:"hour"`   // the hour of the day it is sent, 0 to 23, the server's clock
	To      string `json:"to"`     // empty: the notification recipients
}

// Periods are what a report can cover: the day before, the week before
// (Monday to Sunday) or the month before.
var Periods = []string{"day", "week", "month"}

// Email is an SMTP server and who the messages go to.
type Email struct {
	Enabled  bool   `json:"enabled"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Security string `json:"security"` // starttls, tls or none
	User     string `json:"user"`
	Password string `json:"password,omitempty"`
	From     string `json:"from"`
	To       string `json:"to"` // addresses separated by commas
}

// Webhook is an address that takes a POST with a JSON body.
type Webhook struct {
	Enabled bool   `json:"enabled"`
	URL     string `json:"url,omitempty"`
	Format  string `json:"format"`            // see Formats
	ChatID  string `json:"chat_id,omitempty"` // Telegram only
}

// Securities are the ways to reach an SMTP server.
var Securities = []string{"starttls", "tls", "none"}

// Formats are the webhook bodies: json is this package's own; slack is
// {"text": …}, which Slack, Mattermost, Rocket.Chat and Google Chat take;
// telegram is the Bot API's sendMessage; wecom is WeCom's and DingTalk's
// group robot; feishu is Feishu's and Lark's.
var Formats = []string{"json", "slack", "telegram", "wecom", "feishu"}

// Defaults is a configuration nobody has saved yet.
func Defaults() Config {
	return Config{MinSev: 2, QuietMin: 15, Email: Email{Security: "starttls", Port: 587}, Webhook: Webhook{Format: "json"},
		Report: Report{Period: "week", Hour: 7}}
}

// Check says what is wrong with a configuration, filling in the ports
// left at zero.
func (c *Config) Check() error {
	if c.MinSev < 0 || c.MinSev > 3 {
		return errors.New("least severity must be 0 to 3")
	}
	if c.QuietMin < 0 || c.QuietMin > 7*24*60 {
		return errors.New("minutes before a device is reported must be 0 to 10080")
	}
	if c.BaseURL != "" {
		if u, err := url.Parse(c.BaseURL); err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("the web address must start with http:// or https://")
		}
	}
	e := &c.Email
	if !contains(Securities, e.Security) {
		return errors.New("unknown connection security " + strconv.Quote(e.Security))
	}
	if e.Port == 0 {
		e.Port = map[string]int{"starttls": 587, "tls": 465, "none": 25}[e.Security]
	}
	if e.Enabled {
		if err := e.CheckServer(); err != nil {
			return err
		}
		if err := someRecipient(e.To); err != nil {
			return err
		}
	}
	r := &c.Report
	if !contains(Periods, r.Period) {
		return errors.New("unknown report period " + strconv.Quote(r.Period))
	}
	if r.Hour < 0 || r.Hour > 23 {
		return errors.New("the report hour must be 0 to 23")
	}
	if r.Enabled {
		if err := e.CheckServer(); err != nil {
			return fmt.Errorf("the report is sent by e-mail: %w", err)
		}
		to := r.To
		if strings.TrimSpace(to) == "" {
			to = e.To
		}
		if err := someRecipient(to); err != nil {
			return fmt.Errorf("report: %w", err)
		}
	}
	h := &c.Webhook
	if !contains(Formats, h.Format) {
		return errors.New("unknown webhook format " + strconv.Quote(h.Format))
	}
	if h.Enabled {
		u, err := url.Parse(h.URL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return errors.New("the webhook address must start with http:// or https://")
		}
		if h.Format == "telegram" && strings.TrimSpace(h.ChatID) == "" {
			return errors.New("the Telegram format needs the chat id")
		}
	}
	if c.Enabled && !e.Enabled && !h.Enabled {
		return errors.New("turn on e-mail or the webhook")
	}
	return nil
}

// CheckServer says what is wrong with the mail server settings.
func (e Email) CheckServer() error {
	if e.Host == "" || strings.ContainsAny(e.Host, " /\r\n") {
		return errors.New("the mail server is missing or not a host name")
	}
	if e.Port < 1 || e.Port > 65535 {
		return errors.New("the mail server port must be 1 to 65535")
	}
	if _, err := mail.ParseAddress(e.From); err != nil {
		return fmt.Errorf("sender address: %v", err)
	}
	return nil
}

func someRecipient(s string) error {
	to, err := Recipients(s)
	if err != nil {
		return err
	}
	if len(to) == 0 {
		return errors.New("no recipient address")
	}
	return nil
}

// Recipients reads a list of addresses separated by commas or semicolons.
func Recipients(s string) ([]string, error) {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == '\n' }) {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		a, err := mail.ParseAddress(p)
		if err != nil {
			return nil, fmt.Errorf("recipient %q: %v", p, err)
		}
		out = append(out, a.Address)
	}
	if len(out) > 50 {
		return nil, errors.New("at most 50 recipients")
	}
	return out, nil
}

// Event is one thing to tell people.
type Event struct {
	Kind string    `json:"kind"` // finding, quiet, back, test
	At   time.Time `json:"at"`
	Sev  int       `json:"severity,omitempty"` // findings: 1 low, 2 medium, 3 high
	Text string    `json:"text"`
	Link string    `json:"link,omitempty"`
}

// FromFinding words a finding as an event.
func FromFinding(f store.Finding, base string) Event {
	s := detect.Summary{Kind: f.Kind, Src: f.Src, Dst: f.Dst, Port: f.Port}
	if p, _, ok := strings.Cut(f.Port, "/"); ok {
		s.Port = p
	}
	if v, ok := f.Ev["up"].(float64); ok && v > 0 {
		s.Bytes = uint64(v)
	}
	s.Country, _ = f.Ev["cc"].(string)
	s.Org, _ = f.Ev["org"].(string)
	e := Event{Kind: "finding", At: f.First, Sev: f.Sev, Text: detect.Describe(s)}
	if base != "" && f.ID != 0 {
		e.Link = strings.TrimRight(base, "/") + "/#v=findings&finding=" + strconv.FormatInt(f.ID, 10)
	}
	return e
}

// Stats is how sending has gone since the start.
type Stats struct {
	Sent        uint64    `json:"sent"`    // messages
	Failed      uint64    `json:"failed"`  // messages a channel refused
	Dropped     uint64    `json:"dropped"` // events lost to a full queue
	Waiting     int       `json:"waiting"` // events not sent yet
	LastSent    time.Time `json:"last_sent"`
	LastError   string    `json:"last_error,omitempty"`
	LastErrorAt time.Time `json:"last_error_at"`
}

// Notifier collects events and sends them.
type Notifier struct {
	// Allowed, when set, says whether sending is open to this
	// installation; asked at each event, so a licence added or run out
	// takes effect without a restart. Unset, it is.
	Allowed func() bool
	// Wait is how long the first event waits for others to go with it
	// (30 s); PerHour is the most messages sent in an hour (12).
	Wait    time.Duration
	PerHour int

	file string
	in   chan Event

	mu    sync.Mutex
	cfg   Config
	stats Stats

	// send delivers one message to the enabled channels; a test replaces
	// it.
	send func(ctx context.Context, cfg Config, subject, body string, evs []Event) error
}

// New reads the settings kept at file (an empty name keeps them in
// memory only). A file that cannot be read leaves the defaults and is
// reported.
func New(file string) *Notifier {
	n := &Notifier{file: file, in: make(chan Event, 256), cfg: Defaults(), Wait: 30 * time.Second, PerHour: 12}
	n.send = deliver
	if file == "" {
		return n
	}
	b, err := os.ReadFile(file)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		log.Printf("notifications: %v", err)
	default:
		c := Defaults()
		if err := json.Unmarshal(b, &c); err != nil {
			log.Printf("notifications: %s: %v", file, err)
		} else {
			n.cfg = c
		}
	}
	return n
}

// Config is the current configuration, secrets included.
func (n *Notifier) Config() Config {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.cfg
}

// SetConfig checks, saves and uses a configuration.
func (n *Notifier) SetConfig(c Config) error {
	if err := c.Check(); err != nil {
		return err
	}
	if n.file != "" {
		b, _ := json.MarshalIndent(c, "", "  ")
		if err := atomicfile.WriteFile(n.file, append(b, '\n'), 0o600); err != nil {
			return err
		}
	}
	n.mu.Lock()
	n.cfg = c
	n.mu.Unlock()
	return nil
}

// Stats reports how sending has gone.
func (n *Notifier) Stats() Stats {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.stats
}

func (n *Notifier) open() bool {
	n.mu.Lock()
	on := n.cfg.Enabled
	n.mu.Unlock()
	return on && (n.Allowed == nil || n.Allowed())
}

// Finding queues a finding when its severity is one that is sent. It
// never blocks: it runs inside the detection pass.
func (n *Notifier) Finding(f store.Finding) {
	c := n.Config()
	if c.MinSev == 0 || f.Sev < c.MinSev {
		return
	}
	n.Push(FromFinding(f, c.BaseURL))
}

// Push queues an event. It never blocks; an event that finds the queue
// full is counted and dropped.
func (n *Notifier) Push(e Event) {
	if !n.open() {
		return
	}
	if e.At.IsZero() {
		e.At = time.Now()
	}
	select {
	case n.in <- e:
	default:
		n.mu.Lock()
		n.stats.Dropped++
		n.mu.Unlock()
	}
}

// maxWaiting bounds the events kept for the next message; past it they
// are counted, and the message says how many more there were.
const maxWaiting = 200

// Run sends what is queued until ctx ends.
func (n *Notifier) Run(ctx context.Context) {
	var (
		waiting []Event
		more    int
		sent    []time.Time // messages in the last hour
		timer   = time.NewTimer(time.Hour)
		armed   bool
	)
	timer.Stop()
	arm := func(d time.Duration) {
		if armed {
			return
		}
		timer.Reset(d)
		armed = true
	}
	for {
		select {
		case <-ctx.Done():
			return
		case e := <-n.in:
			if len(waiting) < maxWaiting {
				waiting = append(waiting, e)
			} else {
				more++
			}
			arm(n.Wait)
		case now := <-timer.C:
			armed = false
			if len(waiting) == 0 {
				continue
			}
			for len(sent) > 0 && now.Sub(sent[0]) >= time.Hour {
				sent = sent[1:]
			}
			if n.PerHour > 0 && len(sent) >= n.PerHour {
				arm(sent[0].Add(time.Hour).Sub(now))
				break
			}
			c := n.Config()
			if !c.Enabled {
				waiting, more = nil, 0
				break
			}
			subject, body := Compose(waiting, more, c.BaseURL)
			sctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
			err := n.send(sctx, c, subject, body, waiting)
			cancel()
			sent = append(sent, now)
			n.record(err)
			waiting, more = nil, 0
		}
		n.mu.Lock()
		n.stats.Waiting = len(waiting) + more
		n.mu.Unlock()
	}
}

func (n *Notifier) record(err error) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if err != nil {
		n.stats.Failed++
		n.stats.LastError, n.stats.LastErrorAt = err.Error(), time.Now()
		log.Printf("notifications: %v", err)
		return
	}
	n.stats.Sent++
	n.stats.LastSent = time.Now()
}

// Test sends a test message now to every enabled channel, with the
// configuration saved.
func (n *Notifier) Test(ctx context.Context) error {
	c := n.Config()
	if !c.Email.Enabled && !c.Webhook.Enabled {
		return errors.New("turn on e-mail or the webhook")
	}
	ev := []Event{{Kind: "test", At: time.Now(), Text: "test message from traffic66: notifications reach you here"}}
	subject, body := Compose(ev, 0, c.BaseURL)
	err := n.send(ctx, c, subject, body, ev)
	n.record(err)
	return err
}

// Compose writes the subject and the plain-text body of a message.
func Compose(evs []Event, more int, base string) (subject, body string) {
	total := len(evs) + more
	if total == 1 {
		subject = "traffic66: " + label(evs[0]) + evs[0].Text
	} else {
		subject = fmt.Sprintf("traffic66: %d events, the first: %s", total, evs[0].Text)
	}
	if len(subject) > 200 {
		subject = subject[:197] + "..."
	}
	var b strings.Builder
	for i, e := range evs {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "%s  %s%s\n", e.At.Local().Format("2006-01-02 15:04 MST"), label(e), e.Text)
		if e.Link != "" {
			fmt.Fprintf(&b, "  %s\n", e.Link)
		}
	}
	if more > 0 {
		fmt.Fprintf(&b, "\n%d more events are not listed.\n", more)
	}
	if base != "" {
		fmt.Fprintf(&b, "\n%s\n", strings.TrimRight(base, "/"))
	}
	return subject, b.String()
}

func label(e Event) string {
	switch e.Kind {
	case "finding":
		return "[" + map[int]string{1: "low", 2: "medium", 3: "high"}[e.Sev] + "] "
	case "quiet":
		return "[device] "
	case "back":
		return "[device] "
	}
	return ""
}

// deliver sends one message to each enabled channel and reports the
// channels that refused it.
func deliver(ctx context.Context, c Config, subject, body string, evs []Event) error {
	var errs []error
	if c.Email.Enabled {
		if err := SendMail(ctx, c.Email, subject, body); err != nil {
			errs = append(errs, fmt.Errorf("e-mail: %w", err))
		}
	}
	if c.Webhook.Enabled {
		if err := postWebhook(ctx, c.Webhook, subject, body, evs); err != nil {
			errs = append(errs, fmt.Errorf("webhook: %w", err))
		}
	}
	return errors.Join(errs...)
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
