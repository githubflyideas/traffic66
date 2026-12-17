package api

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/githubflyideas/traffic66/internal/notify"
	"github.com/githubflyideas/traffic66/internal/store"
)

func TestScheduledReport(t *testing.T) {
	st, err := store.Open(store.Options{Dir: t.TempDir(), Threads: 1})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { st.Close() })
	n := notify.New("")
	c := n.Config()
	c.Email = notify.Email{Host: "smtp.example.com", Port: 465, Security: "tls", From: "t66@example.com", To: "noc@example.com"}
	c.Report = notify.Report{Enabled: true, Period: "day", Hour: 7, To: "boss@example.com"}
	if err := n.SetConfig(c); err != nil {
		t.Fatal(err)
	}
	s := &Server{Demo: true, Store: st, Notify: n, DataDir: t.TempDir()}

	type sent struct {
		to string
		m  notify.Message
	}
	var got []sent
	var refuse error
	old := sendReportMail
	sendReportMail = func(_ context.Context, e notify.Email, m notify.Message) error {
		if refuse != nil {
			return refuse
		}
		got = append(got, sent{e.To, m})
		return nil
	}
	t.Cleanup(func() { sendReportMail = old })

	loc := time.Local
	at := func(d, h int) time.Time { return time.Date(2026, 12, d, h, 5, 0, 0, loc) }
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
	m := got[0].m
	if got[0].to != "boss@example.com" || !strings.Contains(m.Subject, "traffic report, 2026-12-16") {
		t.Errorf("to %q subject %q", got[0].to, m.Subject)
	}
	if !strings.Contains(m.Text, "Total:") || !strings.Contains(m.HTML, "<table") || len(m.Files) != 1 ||
		!strings.Contains(string(m.Files[0].Data), "\nsection,rank,name") {
		t.Errorf("message %+v", m)
	}
	s.reportTick(ctx, at(17, 8), &retry)
	if len(got) != 1 {
		t.Fatal("the same day sent twice")
	}

	// a refusal is tried again half an hour later, not every minute
	refuse = errors.New("mailbox full")
	s.reportTick(ctx, at(18, 7), &retry)
	if st := s.loadReportState(); st.LastError != "mailbox full" {
		t.Errorf("state %+v", st)
	}
	refuse = nil
	s.reportTick(ctx, at(18, 7).Add(10*time.Minute), &retry)
	if len(got) != 1 {
		t.Fatal("tried again within half an hour")
	}
	s.reportTick(ctx, at(18, 7).Add(31*time.Minute), &retry)
	if len(got) != 2 || s.loadReportState().LastError != "" {
		t.Fatalf("%d sent, state %+v", len(got), s.loadReportState())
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
