package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/notify"
	"github.com/githubflyideas/traffic66/internal/store"
)

func TestLastPeriod(t *testing.T) {
	loc := time.FixedZone("x", 8*3600)
	d := func(y int, m time.Month, day, h, min int) time.Time { return time.Date(y, m, day, h, min, 0, 0, loc) }
	day := func(t time.Time) string { return t.Format("2006-01-02") }
	for _, c := range []struct {
		kind     string
		hour     int
		now      time.Time
		from, to string
	}{
		{"day", 7, d(2026, 12, 17, 7, 0), "2026-12-16", "2026-12-17"},
		{"day", 7, d(2026, 12, 17, 6, 59), "2026-12-15", "2026-12-16"},
		{"week", 7, d(2026, 12, 17, 9, 0), "2026-12-07", "2026-12-14"}, // a Thursday
		{"week", 7, d(2026, 12, 14, 6, 0), "2026-11-30", "2026-12-07"}, // Monday, before the hour
		{"month", 7, d(2026, 12, 1, 6, 0), "2026-10-01", "2026-11-01"},
		{"month", 0, d(2026, 12, 1, 0, 0), "2026-11-01", "2026-12-01"},
	} {
		f, to := lastPeriod(c.kind, c.hour, c.now)
		if day(f) != c.from || day(to) != c.to {
			t.Errorf("%s at %s: %s to %s, want %s to %s", c.kind, c.now, day(f), day(to), c.from, c.to)
		}
	}
}

func TestScheduledReport(t *testing.T) {
	st, err := store.Open(store.Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	dir := t.TempDir()
	n, err := notify.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := notify.Defaults()
	c.SMTP, c.From, c.To = "smtp.example.com:465", "t66@example.com", []string{"noc@example.com"}
	if err := n.Save(c); err != nil {
		t.Fatal(err)
	}
	s := &Server{Demo: true, Store: st, Notify: n, DataDir: dir}
	s.repMu.Lock()
	if err := s.saveReportMail(reportMailFile{Config: reportMailConfig{Enabled: true, Period: "day", Hour: 7, To: []string{"boss@example.com"}}}); err != nil {
		t.Fatal(err)
	}
	s.repMu.Unlock()

	type sent struct {
		to            []string
		subject, text string
	}
	var got []sent
	var refuse error
	old := sendReportMail
	sendReportMail = func(_ context.Context, _ notify.Config, to []string, subject, text string) error {
		if refuse != nil {
			return refuse
		}
		got = append(got, sent{to, subject, text})
		return nil
	}
	t.Cleanup(func() { sendReportMail = old })

	at := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 5, 0, 0, time.Local) }
	state := func() reportMailState { s.repMu.Lock(); defer s.repMu.Unlock(); return s.loadReportMail().State }
	var retry time.Time
	ctx := context.Background()

	s.reportTick(ctx, at(16, 10), &retry) // just turned on: nothing sent
	if len(got) != 0 {
		t.Fatalf("sent on turning on: %d", len(got))
	}
	s.reportTick(ctx, at(17, 6), &retry) // before the hour
	if len(got) != 0 {
		t.Fatal("sent before the hour")
	}
	s.reportTick(ctx, at(17, 7), &retry)
	if len(got) != 1 {
		t.Fatalf("%d sent, want the 16th's report", len(got))
	}
	if g := got[0]; strings.Join(g.to, ",") != "boss@example.com" || !strings.Contains(g.subject, "traffic report, 2026-12-16") ||
		!strings.Contains(g.text, "Total:") || !strings.Contains(g.text, "Findings: 0 high") {
		t.Errorf("sent %+v", g)
	}
	s.reportTick(ctx, at(17, 8), &retry)
	if len(got) != 1 {
		t.Fatal("the same day sent twice")
	}

	// a refusal is tried again half an hour later, not every minute
	refuse = errors.New("mailbox full")
	s.reportTick(ctx, at(18, 7), &retry)
	if st := state(); st.LastError != "mailbox full" {
		t.Errorf("state %+v", st)
	}
	refuse = nil
	s.reportTick(ctx, at(18, 7).Add(10*time.Minute), &retry)
	if len(got) != 1 {
		t.Fatal("tried again within half an hour")
	}
	s.reportTick(ctx, at(18, 7).Add(31*time.Minute), &retry)
	if len(got) != 2 || state().LastError != "" {
		t.Fatalf("%d sent, state %+v", len(got), state())
	}

	// days missed while stopped: only the latest is sent
	retry = time.Time{}
	s.reportTick(ctx, at(22, 9), &retry)
	if len(got) != 3 || !strings.Contains(got[2].subject, "2026-12-21") {
		t.Fatalf("%d sent, last %+v", len(got), got[len(got)-1])
	}
	s.reportTick(ctx, at(22, 10), &retry)
	if len(got) != 3 {
		t.Fatal("a backlog was sent")
	}
}

func TestReportMailSettings(t *testing.T) {
	for _, c := range []reportMailConfig{
		{Period: "year"}, {Period: "day", Hour: 24}, {Period: "day", To: []string{"not an address"}},
	} {
		if c.check() == nil {
			t.Errorf("%+v accepted", c)
		}
	}
	if err := (reportMailConfig{Period: "week", Hour: 7, To: []string{"a@example.com"}}).check(); err != nil {
		t.Error(err)
	}
}

func TestReportTextUnits(t *testing.T) {
	if grouped(1234567) != "1,234,567" || grouped(999) != "999" || grouped(1000) != "1,000" {
		t.Error(grouped(1234567), grouped(999), grouped(1000))
	}
	if bytesText(1_234_000_000) != "1.23 GB" || bpsText(999) != "999 bit/s" || bpsText(2.5e9) != "2.50 Gbit/s" {
		t.Error(bytesText(1_234_000_000), bpsText(999), bpsText(2.5e9))
	}
}

// Read with an API token, the alert settings show the webhook's host
// only; the page, signed in, gets the address to edit.
func TestNotifyWebhookHiddenFromTokens(t *testing.T) {
	dir := t.TempDir()
	n, err := notify.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := notify.Defaults()
	c.Webhook = "https://hooks.example.com/services/T/B/SECRET"
	if err := n.Save(c); err != nil {
		t.Fatal(err)
	}
	s := &Server{Demo: true, Notify: n, DataDir: dir}
	for _, tok := range []bool{false, true} {
		r := httptest.NewRequest("GET", "/api/notify", nil)
		if tok {
			r = r.WithContext(context.WithValue(r.Context(), tokenKey{}, true))
		}
		w := httptest.NewRecorder()
		s.getNotify(w, r)
		if has := strings.Contains(w.Body.String(), "SECRET"); has == tok {
			t.Errorf("token %v: %s", tok, w.Body.String())
		}
	}
}
func TestReportMailCRLFAndTabRecipients(t *testing.T) {
	dir := t.TempDir()
	n, err := notify.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Demo: true, Notify: n, DataDir: dir}
	body := `{"enabled":true,"period":"week","hour":7,"to":["ops@example.org\r\nnoc@example.org\tsec@example.org"]}`
	req := httptest.NewRequest(http.MethodPost, "/api/report/mail", strings.NewReader(body))
	w := httptest.NewRecorder()
	s.putReportMail(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("expected 200 for CRLF/tab-separated recipients, got %d: %s", w.Code, w.Body.String())
	}
	var out struct {
		Config reportMailConfig `json:"config"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	want := []string{"ops@example.org", "noc@example.org", "sec@example.org"}
	if len(out.Config.To) != len(want) {
		t.Fatalf("got recipients %v, want %v", out.Config.To, want)
	}
	for i := range want {
		if out.Config.To[i] != want[i] {
			t.Fatalf("recipient[%d] = %q, want %q", i, out.Config.To[i], want[i])
		}
	}
}

func TestReportTickDoesNotHoldLockDuringSend(t *testing.T) {
	st, err := store.Open(store.Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	dir := t.TempDir()
	n, err := notify.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := notify.Defaults()
	c.SMTP, c.From, c.To = "smtp.example.com:465", "t66@example.com", []string{"noc@example.com"}
	if err := n.Save(c); err != nil {
		t.Fatal(err)
	}
	s := &Server{Demo: true, Store: st, Notify: n, DataDir: dir}
	s.repMu.Lock()
	if err := s.saveReportMail(reportMailFile{
		Config: reportMailConfig{Enabled: true, Period: "day", Hour: 7, To: []string{"boss@example.com"}},
		State:  reportMailState{Sent: "day", SentFrom: "2026-12-15"},
	}); err != nil {
		t.Fatal(err)
	}
	s.repMu.Unlock()

	sending := make(chan struct{})
	release := make(chan struct{})
	old := sendReportMail
	sendReportMail = func(_ context.Context, _ notify.Config, _ []string, _, _ string) error {
		close(sending)
		<-release
		return nil
	}
	t.Cleanup(func() { sendReportMail = old })

	done := make(chan struct{})
	go func() {
		var retry time.Time
		s.reportTick(context.Background(), time.Date(2026, 12, 17, 7, 5, 0, 0, time.Local), &retry)
		close(done)
	}()

	<-sending
	// GET /api/report/mail must not block while sendReportMail is in flight.
	gotCh := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		s.getReportMail(w, httptest.NewRequest(http.MethodGet, "/api/report/mail", nil))
		gotCh <- w.Code
	}()
	select {
	case code := <-gotCh:
		if code != http.StatusOK {
			t.Fatalf("getReportMail returned %d", code)
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("getReportMail blocked while reportTick was sending email")
	}
	close(release)
	<-done
}

// Settings saved while the scheduled report is being sent are kept, and
// the period sent is still recorded.
func TestReportTickKeepsSettingsSavedDuringSend(t *testing.T) {
	st, err := store.Open(store.Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	dir := t.TempDir()
	n, err := notify.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	c := notify.Defaults()
	c.SMTP, c.From, c.To = "smtp.example.com:587", "t66@example.com", []string{"noc@example.com"}
	if err := n.Save(c); err != nil {
		t.Fatal(err)
	}
	s := &Server{Demo: true, Store: st, Notify: n, DataDir: dir}
	s.repMu.Lock()
	if err := s.saveReportMail(reportMailFile{
		Config: reportMailConfig{Enabled: true, Period: "day", Hour: 7, To: []string{"boss@example.com"}},
		State:  reportMailState{Sent: "day", SentFrom: "2026-12-10"},
	}); err != nil {
		t.Fatal(err)
	}
	s.repMu.Unlock()

	sending := make(chan struct{})
	release := make(chan struct{})
	old := sendReportMail
	sendReportMail = func(_ context.Context, _ notify.Config, _ []string, _, _ string) error {
		close(sending)
		<-release
		return nil
	}
	t.Cleanup(func() { sendReportMail = old })

	done := make(chan struct{})
	go func() {
		var retry time.Time
		s.reportTick(context.Background(), time.Date(2026, 12, 12, 8, 0, 0, 0, time.Local), &retry)
		close(done)
	}()
	<-sending

	saved := make(chan int, 1)
	go func() {
		w := httptest.NewRecorder()
		s.putReportMail(w, httptest.NewRequest(http.MethodPost, "/api/report/mail",
			strings.NewReader(`{"enabled":true,"period":"day","hour":9,"to":["boss@example.com"]}`)))
		saved <- w.Code
	}()
	select {
	case code := <-saved:
		if code != http.StatusOK {
			close(release)
			t.Fatalf("saving the settings during a send: %d", code)
		}
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("saving the settings waited for the send")
	}
	close(release)
	<-done

	s.repMu.Lock()
	got := s.loadReportMail()
	s.repMu.Unlock()
	if got.Config.Hour != 9 {
		t.Errorf("hour = %d after the send, want the 9 saved during it", got.Config.Hour)
	}
	if got.State.SentFrom != "2026-12-11" || got.State.LastSent.IsZero() {
		t.Errorf("state after the send: %+v", got.State)
	}
}
