// Package notify sends the traffic alerts out of traffic66, by email and
// to a webhook: a sudden rise or fall of the traffic of a busy VIP, as the
// detector's alert rule finds it (detect/auto.go), and nothing else.
//
// It is meant to be quiet. The detector already makes one finding per
// rise or fall however long it lasts; here the findings of one detection
// run go out as one message, at most PerHour messages go out in any hour,
// and what is held back over that is told in one summary once the hour
// allows it. Recoveries are not sent.
package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Config is what is saved in <data>/notify.json.
type Config struct {
	Enabled bool    `json:"enabled"`
	MinBase float64 `json:"min_base_bps"` // usual traffic an address must reach, bits per second
	Surge   float64 `json:"surge_pct"`    // rise over the usual, percent; 0: not watched
	Drop    float64 `json:"drop_pct"`     // fall under the usual, percent; 0: not watched
	For     int     `json:"for_min"`      // minutes a rise or a fall must hold, 5 to 60
	PerHour int     `json:"per_hour"`     // messages at most in any hour

	SMTP     string   `json:"smtp"`      // host:port; empty: no email
	SMTPTLS  string   `json:"smtp_tls"`  // starttls, tls or none
	SMTPUser string   `json:"smtp_user"` // empty: no sign-in
	SMTPPass string   `json:"smtp_pass,omitempty"`
	From     string   `json:"from"`
	To       []string `json:"to"`

	Webhook       string `json:"webhook"`        // URL; empty: no webhook
	WebhookFormat string `json:"webhook_format"` // json, wecom, dingtalk, feishu or slack
}

// Defaults are the starting values on the page; every one can be changed.
func Defaults() Config {
	return Config{MinBase: 3e9, Surge: 100, Drop: 50, For: 10, PerHour: 30, SMTPTLS: "starttls", WebhookFormat: "json"}
}

// Formats are the webhook bodies sendable.
var Formats = []string{"json", "wecom", "dingtalk", "feishu", "slack"}

// Check says what is wrong with c, if anything.
func (c Config) Check() error {
	switch {
	case c.MinBase < 1e6 || c.MinBase > 1e13:
		return errors.New("the usual traffic is from 1 Mbit/s to 10 Tbit/s")
	case c.Surge < 0 || c.Surge > 10000 || c.Drop < 0 || c.Drop >= 100:
		return errors.New("a rise is 1 to 10000 %, a fall 1 to 99 %")
	case c.Surge == 0 && c.Drop == 0:
		return errors.New("watch a rise, a fall or both")
	case c.For < 5 || c.For > 60:
		return errors.New("a rise or a fall holds for 5 to 60 minutes")
	case c.PerHour < 1 || c.PerHour > 1000:
		return errors.New("1 to 1000 messages an hour")
	}
	switch c.SMTPTLS {
	case "starttls", "tls", "none":
	default:
		return errors.New("encryption is starttls, tls or none")
	}
	if c.SMTP != "" {
		host, port, err := net.SplitHostPort(c.SMTP)
		if p, perr := strconv.Atoi(port); err != nil || host == "" || perr != nil || p < 1 || p > 65535 {
			return errors.New("the mail server is written host:port")
		}
		if metadataHost(host) {
			return errMetadata
		}
		if _, err := mail.ParseAddress(c.From); err != nil {
			return errors.New("the sender is not an email address")
		}
		if len(c.To) == 0 {
			return errors.New("name at least one recipient")
		}
		for _, a := range c.To {
			if _, err := mail.ParseAddress(a); err != nil {
				return fmt.Errorf("%q is not an email address", a)
			}
		}
	}
	if c.Webhook != "" {
		u, err := url.Parse(c.Webhook)
		if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
			return errors.New("the webhook is an http or https URL")
		}
		if metadataHost(u.Hostname()) {
			return errMetadata
		}
		known := false
		for _, f := range Formats {
			known = known || f == c.WebhookFormat
		}
		if !known {
			return errors.New("unknown webhook format")
		}
	}
	if c.Enabled && c.SMTP == "" && c.Webhook == "" {
		return errors.New("give a mail server or a webhook to send to")
	}
	return nil
}

// Stats is what the page shows of the sending.
type Stats struct {
	Sent        int       `json:"sent"`      // messages sent since start
	Failed      int       `json:"failed"`    // messages that could not be sent
	Held        int       `json:"held"`      // alerts held back by the hourly limit since start
	LastSent    time.Time `json:"last_sent"` // zero: none yet
	LastError   string    `json:"last_error,omitempty"`
	LastErrorAt time.Time `json:"last_error_at"`
}

// Alert is one rise or fall, as a message carries it.
type Alert struct {
	ID      int64     `json:"id"`
	Addr    string    `json:"addr"`
	Product string    `json:"product,omitempty"`
	Rule    string    `json:"rule"` // surge or drop
	Cur     float64   `json:"cur_bps"`
	Base    float64   `json:"base_bps"`
	Change  float64   `json:"change_pct"` // + for a rise, − for a fall
	Since   time.Time `json:"since"`
	Mins    float64   `json:"for_min"`
}

// Message is what one sending carries.
type Message struct {
	Subject string
	Text    string
	Alerts  []Alert
	Held    int // alerts held back by the hourly limit, told in this one
}

// Notifier holds the settings and sends.
type Notifier struct {
	path string
	in   chan store.Finding

	// Wait is how long after an alert the others of the same detection
	// run are waited for before one message goes out.
	Wait time.Duration
	// send delivers a message with c; tests replace it.
	send func(ctx context.Context, c Config, m Message) error

	mu    sync.Mutex
	cfg   Config
	stats Stats
	times []time.Time // when the messages of the last hour went
	held  int         // alerts held back since the last message
}

func path(dataDir string) string { return filepath.Join(dataDir, "notify.json") }

// Load reads the settings kept in dataDir, the defaults when there are
// none. dataDir "" keeps them in memory only.
func Load(dataDir string) (*Notifier, error) {
	n := &Notifier{in: make(chan store.Finding, 256), Wait: 10 * time.Second, cfg: Defaults()}
	n.send = n.deliver
	if dataDir == "" {
		return n, nil
	}
	n.path = path(dataDir)
	b, err := os.ReadFile(n.path)
	if os.IsNotExist(err) {
		return n, nil
	}
	if err != nil {
		return n, err
	}
	c := Defaults()
	if err := json.Unmarshal(b, &c); err != nil {
		return n, fmt.Errorf("%s: %w", n.path, err)
	}
	if err := c.Check(); err != nil {
		return n, fmt.Errorf("%s: %w", n.path, err)
	}
	n.cfg = c
	return n, nil
}

// Config is the settings now, the password included.
func (n *Notifier) Config() Config {
	n.mu.Lock()
	defer n.mu.Unlock()
	c := n.cfg
	c.To = append([]string{}, c.To...)
	return c
}

// Stats is the sending so far.
func (n *Notifier) Stats() Stats {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.stats
}

// Save checks c, writes it (readable by the owner alone: it holds the mail
// password) and applies it.
func (n *Notifier) Save(c Config) error {
	if err := c.Check(); err != nil {
		return err
	}
	if n.path != "" {
		b, err := json.MarshalIndent(c, "", "  ")
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(n.path), 0o755); err != nil {
			return err
		}
		if err := atomicfile.WriteFile(n.path, append(b, '\n'), 0o600); err != nil {
			return err
		}
	}
	n.mu.Lock()
	n.cfg = c
	n.mu.Unlock()
	return nil
}

// Wanted reports whether f is an alert this sends: a rise or a fall the
// alert rule found. Everything else, recoveries included, stays on the
// Findings page and in the syslog feed.
func Wanted(f store.Finding) bool {
	auto, _ := f.Ev["auto"].(bool)
	return f.Kind == "volume" && auto && (f.Port == "surge" || f.Port == "drop")
}

// Handle takes a new finding from the detector. It does not block: an
// alert that finds the queue full is counted as held back.
func (n *Notifier) Handle(f store.Finding) {
	if !Wanted(f) {
		return
	}
	select {
	case n.in <- f:
	default:
		n.mu.Lock()
		n.held++
		n.stats.Held++
		n.mu.Unlock()
	}
}

// Run sends until ctx ends.
func (n *Notifier) Run(ctx context.Context) {
	var batch []store.Finding
	var wait <-chan time.Time
	tick := time.NewTicker(time.Minute) // a summary of what was held back, once the hour allows
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case f := <-n.in:
			if len(batch) == 0 {
				wait = time.After(n.Wait)
			}
			batch = append(batch, f)
		case <-wait:
			n.flush(ctx, batch, time.Now())
			batch, wait = nil, nil
		case <-tick.C:
			if len(batch) == 0 {
				n.flush(ctx, nil, time.Now())
			}
		}
	}
}

// flush sends the batch as one message, with what was held back before,
// when the hour allows another message and the alerts are on; otherwise
// the batch is held back too.
func (n *Notifier) flush(ctx context.Context, batch []store.Finding, now time.Time) {
	n.mu.Lock()
	c := n.cfg
	keep := n.times[:0]
	for _, t := range n.times {
		if now.Sub(t) < time.Hour {
			keep = append(keep, t)
		}
	}
	n.times = keep
	if len(batch) == 0 && n.held == 0 {
		n.mu.Unlock()
		return
	}
	if !c.Enabled {
		n.held = 0 // nothing waits for a channel that is off
		n.mu.Unlock()
		return
	}
	if len(n.times) >= c.PerHour {
		n.held += len(batch)
		n.stats.Held += len(batch)
		n.mu.Unlock()
		return
	}
	held := n.held
	n.held = 0
	n.times = append(n.times, now)
	n.mu.Unlock()

	m := Compose(batch, held)
	err := n.send(ctx, c, m)
	n.mu.Lock()
	defer n.mu.Unlock()
	if err != nil {
		n.stats.Failed++
		n.stats.LastError, n.stats.LastErrorAt = err.Error(), now
		log.Printf("notify: %v", err)
		return
	}
	n.stats.Sent++
	n.stats.LastSent = now
}

// Test sends a test message with the settings saved, whether the alerts
// are on or not, outside the hourly limit.
func (n *Notifier) Test(ctx context.Context) error {
	c := n.Config()
	if c.SMTP == "" && c.Webhook == "" {
		return errors.New("give a mail server or a webhook to send to")
	}
	m := Message{Subject: "traffic66: test alert", Text: "This is a test message from traffic66. Traffic alerts will be sent here."}
	err := n.send(ctx, c, m)
	n.mu.Lock()
	defer n.mu.Unlock()
	if err != nil {
		n.stats.LastError, n.stats.LastErrorAt = err.Error(), time.Now()
	}
	return err
}

// alertOf reads an alert out of a volume finding.
func alertOf(f store.Finding) Alert {
	num := func(k string) float64 { v, _ := f.Ev[k].(float64); return v }
	a := Alert{ID: f.ID, Addr: f.Src, Rule: f.Port, Base: num("base"), Since: f.First, Mins: num("for")}
	a.Product, _ = f.Ev["vip_of"].(string)
	if a.Rule == "surge" {
		a.Change = num("rise")
	} else {
		a.Change = -num("fall")
	}
	a.Cur = a.Base * (1 + a.Change/100)
	return a
}

// Compose writes the message for the alerts, and the count held back.
func Compose(batch []store.Finding, held int) Message {
	m := Message{Held: held}
	for _, f := range batch {
		m.Alerts = append(m.Alerts, alertOf(f))
	}
	sort.Slice(m.Alerts, func(i, j int) bool { return m.Alerts[i].Since.Before(m.Alerts[j].Since) })
	var b strings.Builder
	for _, a := range m.Alerts {
		verb := "rose"
		if a.Rule == "drop" {
			verb = "fell"
		}
		name := a.Addr
		if a.Product != "" {
			name += " (" + a.Product + ")"
		}
		fmt.Fprintf(&b, "%s: traffic %s to %s, %+.0f %% against the usual %s, for %.0f minutes since %s UTC.\n",
			name, verb, Rate(a.Cur), a.Change, Rate(a.Base), a.Mins, a.Since.UTC().Format("2006-01-02 15:04"))
	}
	if held > 0 {
		fmt.Fprintf(&b, "%d more alerts were not sent: the hourly limit was reached. They are on the Findings page.\n", held)
	}
	switch {
	case len(m.Alerts) == 1:
		a := m.Alerts[0]
		what := "traffic surge"
		if a.Rule == "drop" {
			what = "traffic drop"
		}
		m.Subject = fmt.Sprintf("traffic66: %s on %s", what, a.Addr)
	case len(m.Alerts) > 1:
		m.Subject = fmt.Sprintf("traffic66: %d traffic alerts", len(m.Alerts))
	default:
		m.Subject = fmt.Sprintf("traffic66: %d alerts held back by the hourly limit", held)
	}
	m.Text = b.String()
	return m
}

// Rate writes bits per second as people read them.
func Rate(v float64) string {
	switch {
	case v >= 1e9:
		return fmt.Sprintf("%.2f Gbit/s", v/1e9)
	case v >= 1e6:
		return fmt.Sprintf("%.1f Mbit/s", v/1e6)
	}
	return fmt.Sprintf("%.0f kbit/s", v/1e3)
}

// deliver sends m by email and to the webhook, whichever are set, and
// reports the failures of both.
func (n *Notifier) deliver(ctx context.Context, c Config, m Message) error {
	var errs []error
	if c.SMTP != "" {
		if err := sendMail(ctx, c, m); err != nil {
			errs = append(errs, fmt.Errorf("email: %w", err))
		}
	}
	if c.Webhook != "" {
		if err := sendWebhook(ctx, c, m); err != nil {
			errs = append(errs, fmt.Errorf("webhook: %w", err))
		}
	}
	return errors.Join(errs...)
}
