package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/notify"
	"github.com/githubflyideas/traffic66/internal/store"
)

// The scheduled report: the figures of the report page for the day, week
// or month before, sent by email once that period is over and the hour
// set for it has come, through the mail server of the traffic alerts. A
// report that could not be sent is tried again half an hour later, and
// one that fell due while the program was stopped goes out when it starts
// again; only the latest period is sent, never a backlog. Kept in
// <data>/report-mail.json with what was sent.

// reportMailConfig is what an administrator sets.
type reportMailConfig struct {
	Enabled bool     `json:"enabled"`
	Period  string   `json:"period"` // day, week (Monday to Sunday) or month
	Hour    int      `json:"hour"`   // 0 to 23, on the server's clock
	To      []string `json:"to"`     // empty: the recipients of the traffic alerts
}

// reportMailState is what was sent, so that a restart does not send a
// period twice.
type reportMailState struct {
	Sent        string    `json:"sent_period,omitempty"` // the period of the last one sent
	SentFrom    string    `json:"sent_from,omitempty"`   // and the day it began
	LastSent    time.Time `json:"last_sent"`
	LastError   string    `json:"last_error,omitempty"`
	LastErrorAt time.Time `json:"last_error_at"`
}

type reportMailFile struct {
	Config reportMailConfig `json:"config"`
	State  reportMailState  `json:"state"`
}

var reportPeriods = []string{"day", "week", "month"}

func (c reportMailConfig) check() error {
	ok := false
	for _, p := range reportPeriods {
		ok = ok || c.Period == p
	}
	if !ok {
		return fmt.Errorf("the period must be one of %s", strings.Join(reportPeriods, ", "))
	}
	if c.Hour < 0 || c.Hour > 23 {
		return errors.New("the hour must be 0 to 23")
	}
	if len(c.To) > 50 {
		return errors.New("at most 50 recipients")
	}
	for _, a := range c.To {
		if _, err := mail.ParseAddress(a); err != nil {
			return fmt.Errorf("recipient %q: %v", a, err)
		}
	}
	return nil
}

// sendReportMail is how the report leaves; a test replaces it.
var sendReportMail = notify.SendMail

func (s *Server) reportMailPath() string { return filepath.Join(s.DataDir, "report-mail.json") }

// loadReportMail reads the settings; the caller holds repMu.
func (s *Server) loadReportMail() reportMailFile {
	f := reportMailFile{Config: reportMailConfig{Period: "week", Hour: 7}}
	if s.DataDir == "" {
		if s.repMem != nil {
			f = *s.repMem
		}
		return f
	}
	if b, err := os.ReadFile(s.reportMailPath()); err == nil {
		if err := json.Unmarshal(b, &f); err != nil {
			log.Printf("report mail: %s: %v", s.reportMailPath(), err)
		}
	}
	return f
}

// saveReportMail writes the settings; the caller holds repMu.
func (s *Server) saveReportMail(f reportMailFile) error {
	if s.DataDir == "" {
		s.repMem = &f
		return nil
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(s.reportMailPath(), b, 0o600)
}

// lastPeriod is the latest whole period of the kind whose report is due
// at now: it ended at a midnight on now's clock and the hour it is sent
// at has come. Days run from midnight, weeks from Monday, months from the
// first.
func lastPeriod(kind string, hour int, now time.Time) (from, to time.Time) {
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	back := func(t time.Time) time.Time {
		switch kind {
		case "week":
			return t.AddDate(0, 0, -7)
		case "month":
			return t.AddDate(0, -1, 0)
		}
		return t.AddDate(0, 0, -1)
	}
	switch kind {
	case "week":
		to = day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
	case "month":
		to = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location())
	default:
		to = day
	}
	if now.Before(time.Date(to.Year(), to.Month(), to.Day(), hour, 0, 0, 0, to.Location())) {
		to = back(to)
	}
	return back(to), to
}

// periodName names a period in a subject line: the day, the Monday the
// week starts on, or the month.
func periodName(kind string, from time.Time) string {
	switch kind {
	case "week":
		return "week of " + from.Format("2006-01-02")
	case "month":
		return from.Format("2006-01")
	}
	return from.Format("2006-01-02")
}

// RunReports sends the scheduled report when one is due, until ctx ends.
func (s *Server) RunReports(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	var retry time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-t.C:
			s.reportTick(ctx, now, &retry)
		}
	}
}

func (s *Server) reportTick(ctx context.Context, now time.Time, retry *time.Time) {
	if s.Notify == nil || !s.pagesOpen() || now.Before(*retry) {
		return
	}
	s.repMu.Lock()
	f := s.loadReportMail()
	c := f.Config
	if !c.Enabled {
		s.repMu.Unlock()
		return
	}
	from, to := lastPeriod(c.Period, c.Hour, now)
	day := from.Format("2006-01-02")
	if f.State.Sent != c.Period || f.State.SentFrom == "" {
		// just turned on, or another period chosen: the first report is
		// the next one, not one that ended before anybody asked for it
		f.State.Sent, f.State.SentFrom = c.Period, day
		if err := s.saveReportMail(f); err != nil {
			log.Printf("report mail: %v", err)
		}
		s.repMu.Unlock()
		return
	}
	if day <= f.State.SentFrom {
		s.repMu.Unlock()
		return
	}
	c.To = append([]string(nil), c.To...)
	s.repMu.Unlock()

	err := s.mailReport(ctx, c, from, to)

	s.repMu.Lock()
	f = s.loadReportMail()
	if err != nil {
		*retry = now.Add(30 * time.Minute)
		f.State.LastError, f.State.LastErrorAt = err.Error(), now
		log.Printf("report mail: %s not sent: %v", periodName(c.Period, from), err)
	} else {
		if f.Config.Enabled && f.Config.Period == c.Period {
			f.State.Sent, f.State.SentFrom = c.Period, day
		}
		f.State.LastSent, f.State.LastError = now, ""
	}
	if err := s.saveReportMail(f); err != nil {
		log.Printf("report mail: %v", err)
	}
	s.repMu.Unlock()
}

// mailReport builds the report over [from, to) and sends it.
func (s *Server) mailReport(ctx context.Context, c reportMailConfig, from, to time.Time) error {
	_, off := from.Zone()
	q := store.Query{From: from.UTC(), To: to.UTC(), ZoneOffset: time.Duration(off) * time.Second}
	out, err := s.buildReport(q, "")
	if err != nil {
		return err
	}
	brand, _, _ := s.brand()
	name := periodName(c.Period, from)
	return sendReportMail(ctx, s.Notify.Config(), c.To, brand+" traffic report, "+name, reportText(out, brand, name, from, to))
}

// GET /api/report/mail: the settings and how the sending has gone.
func (s *Server) getReportMail(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		fail(w, unavailable("reports by email are not available on this installation"))
		return
	}
	s.repMu.Lock()
	f := s.loadReportMail()
	s.repMu.Unlock()
	if f.Config.To == nil {
		f.Config.To = []string{}
	}
	n := s.Notify.Config()
	writeJSON(w, http.StatusOK, map[string]any{"config": f.Config, "state": f.State, "periods": reportPeriods,
		"mail_set": n.SMTP != "" && n.From != "", "alert_to": append([]string{}, n.To...)})
}

// POST /api/report/mail replaces the settings.
func (s *Server) putReportMail(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		fail(w, unavailable("reports by email are not available on this installation"))
		return
	}
	var c reportMailConfig
	if err := decodeJSON(w, r, 16<<10, &c, "the settings are not readable JSON"); err != nil {
		fail(w, err)
		return
	}
	var to []string
	for _, a := range c.To {
		to = append(to, strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ';' || unicode.IsSpace(r) })...)
	}
	c.To = to
	if err := c.check(); err != nil {
		fail(w, bad(err.Error()))
		return
	}
	s.repMu.Lock()
	f := s.loadReportMail()
	if !c.Enabled {
		// turned off: when it is turned on again, the next period is the
		// first one sent
		f.State.Sent, f.State.SentFrom = "", ""
	}
	f.Config = c
	err := s.saveReportMail(f)
	s.repMu.Unlock()
	if err != nil {
		fail(w, err)
		return
	}
	s.getReportMail(w, r)
}

// POST /api/report/mail/send sends the latest whole period now, with the
// settings saved, whether or not the schedule is on.
func (s *Server) sendReportNow(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		fail(w, unavailable("reports by email are not available on this installation"))
		return
	}
	s.repMu.Lock()
	c := s.loadReportMail().Config
	s.repMu.Unlock()
	from, to := lastPeriod(c.Period, 0, time.Now())
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	err := s.mailReport(ctx, c, from, to)
	s.repMu.Lock()
	f := s.loadReportMail()
	if err != nil {
		f.State.LastError, f.State.LastErrorAt = err.Error(), time.Now()
	} else {
		f.State.LastSent, f.State.LastError = time.Now(), ""
	}
	if err := s.saveReportMail(f); err != nil {
		log.Printf("report mail: %v", err)
	}
	s.repMu.Unlock()
	if err != nil {
		writeErrMsg(w, http.StatusBadGateway, "send_failed", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sent": true, "period": periodName(c.Period, from)})
}

// reportText writes the report as plain text.
func reportText(out reportOut, brand, name string, from, to time.Time) string {
	var t strings.Builder
	fmt.Fprintf(&t, "%s traffic report, %s\n%s to %s\n", brand, name, from.Format("2006-01-02 15:04"), to.Format("2006-01-02 15:04 MST"))
	if out.Notice != "" {
		fmt.Fprintf(&t, "\n%s\n", out.Notice)
	}
	peak := bpsText(out.PeakBps)
	if out.PeakAt != 0 {
		peak += " at " + time.UnixMilli(out.PeakAt).In(from.Location()).Format("2006-01-02 15:04")
	}
	t.WriteString("\nTraffic\n")
	for _, r := range [][2]string{
		{"Total", bytesText(out.Totals.Wire)},
		{"Average", bpsText(out.AvgBps)},
		{"Peak", peak},
		{"95th percentile", bpsText(out.P95Bps)},
		{"Flows", grouped(out.Totals.Flows)},
		{"Internal hosts", grouped(out.Totals.Hosts)},
	} {
		fmt.Fprintf(&t, "  %-17s %s\n", r[0]+":", r[1])
	}

	if len(out.Ifaces) > 0 {
		t.WriteString("\nInterfaces (in / out, 95th percentile)\n")
		for i, f := range out.Ifaces {
			if i == 20 {
				fmt.Fprintf(&t, "  and %d more\n", len(out.Ifaces)-20)
				break
			}
			line := fmt.Sprintf("  %s: %s / %s", ifaceName(f), bpsText(f.In95), bpsText(f.Out95))
			if f.Speed > 0 {
				line += fmt.Sprintf(", %.1f%% used", f.Util95)
			}
			if f.Source == srcFlows {
				line += " (from sampled flows)"
			}
			t.WriteString(line + "\n")
		}
	}

	for _, tp := range []struct {
		title string
		rows  []store.TopRow
	}{{"Top hosts", out.TopHosts}, {"Top applications", out.TopApps}, {"Top countries/regions", out.TopCountries}} {
		if len(tp.rows) == 0 {
			continue
		}
		fmt.Fprintf(&t, "\n%s\n", tp.title)
		for i, r := range tp.rows {
			k := r.Key
			if k == "__internal__" {
				k = "internal"
			}
			if r.Extra != "" && r.Extra != r.Key {
				k += " (" + r.Extra + ")"
			}
			share := ""
			if out.Totals.Wire > 0 {
				share = fmt.Sprintf("  %.1f%%", float64(r.Wire)/float64(out.Totals.Wire)*100)
			}
			fmt.Fprintf(&t, "  %2d. %s  %s%s\n", i+1, k, bytesText(r.Wire), share)
		}
	}
	fmt.Fprintf(&t, "\nFindings: %d high, %d medium, %d low\n", out.Findings["high"], out.Findings["medium"], out.Findings["low"])
	return t.String()
}

func ifaceName(f reportIface) string {
	dev := f.Device
	if dev == "" {
		dev = f.Exporter
	}
	nm := f.Name
	if nm == "" {
		nm = "#" + strconv.FormatUint(uint64(f.IfIndex), 10)
	}
	return dev + " " + nm
}

// grouped writes n with its thousands set apart: 1,234,567.
func grouped(n uint64) string {
	s := strconv.FormatUint(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// bytesText and bpsText count in thousands, as carriers bill.
func bytesText(n uint64) string { return scaled(float64(n), "B") }
func bpsText(v float64) string  { return scaled(v, "bit/s") }

func scaled(v float64, unit string) string {
	for _, p := range []struct {
		f float64
		s string
	}{{1e15, "P"}, {1e12, "T"}, {1e9, "G"}, {1e6, "M"}, {1e3, "k"}} {
		if v >= p.f {
			return fmt.Sprintf("%.2f %s%s", v/p.f, p.s, unit)
		}
	}
	return fmt.Sprintf("%.0f %s", v, unit)
}
