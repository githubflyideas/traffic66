package api

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/notify"
	"github.com/githubflyideas/traffic66/internal/store"
)

// The scheduled report: the figures of the report page for the day, week
// or month before, sent by e-mail once that period is over and the hour
// set for it has come. The text says what happened in a few lines; a CSV
// file carries the same figures for a spreadsheet. A report that could
// not be sent is tried again half an hour later, and one that was due
// while the program was stopped goes out when it starts again; only the
// latest period is sent, never a backlog.

// sendReportMail is how the report leaves; a test replaces it.
var sendReportMail = notify.SendMessage

// reportState is what was sent, kept in the data directory so a restart
// does not send a period twice.
type reportState struct {
	Last        string    `json:"last"` // the period last sent: kind and first day
	LastSent    time.Time `json:"last_sent"`
	LastError   string    `json:"last_error,omitempty"`
	LastErrorAt time.Time `json:"last_error_at"`
}

func (s *Server) reportStateFile() string { return filepath.Join(s.DataDir, "report-state.json") }

func (s *Server) loadReportState() reportState {
	var st reportState
	if s.DataDir == "" {
		return s.repMem
	}
	if b, err := os.ReadFile(s.reportStateFile()); err == nil {
		_ = json.Unmarshal(b, &st)
	}
	return st
}

func (s *Server) saveReportState(st reportState) {
	if s.DataDir == "" {
		s.repMem = st
		return
	}
	b, _ := json.Marshal(st)
	if err := atomicfile.WriteFile(s.reportStateFile(), b, 0o600); err != nil {
		log.Printf("report: %v", err)
	}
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
	if s.Notify == nil || !s.pagesOpen() {
		return
	}
	c := s.Notify.Config()
	if !c.Report.Enabled {
		return
	}
	from, to := notify.LastPeriod(c.Report.Period, c.Report.Hour, now)
	key := c.Report.Period + " " + from.Format("2006-01-02")
	s.repMu.Lock()
	defer s.repMu.Unlock()
	st := s.loadReportState()
	if st.Last == "" {
		// just turned on: the first report is the next period's, not
		// one that ended before anybody asked for it
		st.Last = key
		s.saveReportState(st)
		return
	}
	if st.Last == key || now.Before(*retry) {
		return
	}
	if err := s.mailReport(ctx, c, from, to); err != nil {
		*retry = now.Add(30 * time.Minute)
		st.LastError, st.LastErrorAt = err.Error(), now
		s.saveReportState(st)
		log.Printf("report: %s not sent: %v", notify.PeriodName(c.Report.Period, from), err)
		return
	}
	st.Last, st.LastSent, st.LastError = key, now, ""
	s.saveReportState(st)
}

// sendReportNow answers POST /api/notify/report: the latest whole period,
// sent now with the saved settings, whether or not the schedule is on.
func (s *Server) sendReportNow(w http.ResponseWriter, r *http.Request) {
	if s.Notify == nil {
		fail(w, errors.New("reports are not available here"))
		return
	}
	if !s.registeredOnly(w, "notify") {
		return
	}
	c := s.Notify.Config()
	from, to := notify.LastPeriod(c.Report.Period, 0, time.Now())
	if err := s.mailReport(r.Context(), c, from, to); err != nil {
		s.repMu.Lock()
		st := s.loadReportState()
		st.LastError, st.LastErrorAt = err.Error(), time.Now()
		s.saveReportState(st)
		s.repMu.Unlock()
		fail(w, err)
		return
	}
	s.repMu.Lock()
	st := s.loadReportState()
	st.LastSent, st.LastError = time.Now(), ""
	s.saveReportState(st)
	s.repMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "period": notify.PeriodName(c.Report.Period, from)})
}

// mailReport builds the report over [from, to) and sends it.
func (s *Server) mailReport(ctx context.Context, c notify.Config, from, to time.Time) error {
	if err := c.Email.CheckServer(); err != nil {
		return err
	}
	e := c.Email
	if strings.TrimSpace(c.Report.To) != "" {
		e.To = c.Report.To
	}
	_, off := from.Zone()
	q := store.Query{From: from.UTC(), To: to.UTC(), ZoneOffset: time.Duration(off) * time.Second}
	out, err := s.buildReport(q, "")
	if err != nil {
		return err
	}
	brand, _, _ := s.brand()
	name := notify.PeriodName(c.Report.Period, from)
	text, page := reportBody(out, brand, name, from, to, c.BaseURL)
	return sendReportMail(ctx, e, notify.Message{
		Subject: brand + " traffic report, " + name,
		Text:    text, HTML: page,
		Files: []notify.Attachment{{Name: s.fileStem() + "-report-" + from.Format("2006-01-02") + ".csv",
			Type: "text/csv; charset=utf-8", Data: reportCSV(out)}},
	})
}

// reportBody writes the report as text and as the same in HTML.
func reportBody(out reportOut, brand, name string, from, to time.Time, base string) (text, page string) {
	var t, h strings.Builder
	esc := html.EscapeString
	title := brand + " traffic report, " + name
	span := from.Format("2006-01-02 15:04") + " to " + to.Format("2006-01-02 15:04 MST")
	fmt.Fprintf(&t, "%s\n%s\n", title, span)
	fmt.Fprintf(&h, `<div style="font-family:-apple-system,Segoe UI,Helvetica,Arial,sans-serif;font-size:14px;color:#1b2432;max-width:760px">`+
		`<h2 style="margin:0 0 2px;font-size:18px">%s</h2><div style="color:#5b6575;margin-bottom:14px">%s</div>`, esc(title), esc(span))
	if out.Notice != "" {
		fmt.Fprintf(&t, "\n%s\n", out.Notice)
		fmt.Fprintf(&h, `<p style="color:#b45309">%s</p>`, esc(out.Notice))
	}

	kv := [][2]string{
		{"Total", bytesText(out.Totals.Wire)},
		{"Average", bpsText(out.AvgBps)},
		{"Peak", bpsText(out.PeakBps) + peakWhen(out, from.Location())},
		{"95th percentile", bpsText(out.P95Bps)},
		{"Flows", grouped(out.Totals.Flows)},
		{"Internal hosts", grouped(out.Totals.Hosts)},
	}
	t.WriteString("\nTraffic\n")
	h.WriteString(section("Traffic"))
	h.WriteString(`<table style="border-collapse:collapse">`)
	for _, r := range kv {
		fmt.Fprintf(&t, "  %-16s %s\n", r[0]+":", r[1])
		fmt.Fprintf(&h, `<tr><td style="padding:2px 18px 2px 0;color:#5b6575">%s</td><td style="padding:2px 0;font-weight:600">%s</td></tr>`, esc(r[0]), esc(r[1]))
	}
	h.WriteString(`</table>`)

	if len(out.Ifaces) > 0 {
		t.WriteString("\nInterfaces (in / out, 95th percentile)\n")
		h.WriteString(section("Interfaces"))
		h.WriteString(tableHead("Interface", "In 95%", "Out 95%", "Use 95%", "Source"))
		for i, f := range out.Ifaces {
			if i == 20 {
				break
			}
			nm := ifaceName(f)
			use := ""
			if f.Speed > 0 {
				use = fmt.Sprintf("%.1f%%", f.Util95)
			}
			src := map[string]string{srcCounters: "counters", srcFlows: "flows (sampled)"}[f.Source]
			line := fmt.Sprintf("  %s: %s / %s", nm, bpsText(f.In95), bpsText(f.Out95))
			if use != "" {
				line += ", " + use + " used"
			}
			t.WriteString(line + " [" + src + "]\n")
			h.WriteString(tableRow(nm, bpsText(f.In95), bpsText(f.Out95), use, src))
		}
		h.WriteString(`</table>`)
	}

	tops := []struct {
		title string
		rows  []store.TopRow
	}{{"Top hosts", out.TopHosts}, {"Top applications", out.TopApps}, {"Top countries/regions", out.TopCountries}}
	for _, tp := range tops {
		if len(tp.rows) == 0 {
			continue
		}
		fmt.Fprintf(&t, "\n%s\n", tp.title)
		h.WriteString(section(tp.title))
		h.WriteString(tableHead("", "Traffic", "Share"))
		for i, r := range tp.rows {
			share := ""
			if out.Totals.Wire > 0 {
				share = fmt.Sprintf("%.1f%%", float64(r.Wire)/float64(out.Totals.Wire)*100)
			}
			k := r.Key
			if k == "__internal__" {
				k = "internal"
			}
			if r.Extra != "" && r.Extra != r.Key {
				k += " (" + r.Extra + ")"
			}
			fmt.Fprintf(&t, "  %2d. %s  %s  %s\n", i+1, k, bytesText(r.Wire), share)
			h.WriteString(tableRow(k, bytesText(r.Wire), share))
		}
		h.WriteString(`</table>`)
	}

	fh, fm, fl := out.Findings["high"], out.Findings["medium"], out.Findings["low"]
	fmt.Fprintf(&t, "\nFindings: %d high, %d medium, %d low\n", fh, fm, fl)
	h.WriteString(section("Findings"))
	fmt.Fprintf(&h, `<div>%d high, %d medium, %d low</div>`, fh, fm, fl)
	if len(out.Top) > 0 {
		h.WriteString(`<ul style="margin:6px 0 0;padding-left:18px">`)
		for i, f := range out.Top {
			if i == 10 {
				break
			}
			ev := notify.FromFinding(f, base)
			lvl := map[int]string{1: "low", 2: "medium", 3: "high"}[f.Sev]
			fmt.Fprintf(&t, "  - [%s] %s\n", lvl, ev.Text)
			item := esc(ev.Text)
			if ev.Link != "" {
				item = `<a href="` + esc(ev.Link) + `">` + item + `</a>`
			}
			fmt.Fprintf(&h, `<li>[%s] %s</li>`, lvl, item)
		}
		h.WriteString(`</ul>`)
	}
	if base != "" {
		b := strings.TrimRight(base, "/")
		fmt.Fprintf(&t, "\n%s\n", b)
		fmt.Fprintf(&h, `<p style="margin-top:18px"><a href="%s">%s</a></p>`, esc(b), esc(b))
	}
	t.WriteString("\nThe figures are in the attached CSV file as well.\n")
	h.WriteString(`<p style="color:#5b6575;font-size:12px;margin-top:18px">The figures are in the attached CSV file as well.</p></div>`)
	return t.String(), h.String()
}

func section(s string) string {
	return `<h3 style="margin:18px 0 6px;font-size:15px">` + html.EscapeString(s) + `</h3>`
}

func tableHead(cols ...string) string {
	var b strings.Builder
	b.WriteString(`<table style="border-collapse:collapse;width:100%"><tr>`)
	for i, c := range cols {
		al := "right"
		if i == 0 {
			al = "left"
		}
		fmt.Fprintf(&b, `<th style="text-align:%s;padding:4px 8px;border-bottom:1px solid #d5dae1;color:#5b6575;font-weight:500">%s</th>`, al, html.EscapeString(c))
	}
	b.WriteString(`</tr>`)
	return b.String()
}

func tableRow(cells ...string) string {
	var b strings.Builder
	b.WriteString(`<tr>`)
	for i, c := range cells {
		al := "right"
		if i == 0 {
			al = "left"
		}
		fmt.Fprintf(&b, `<td style="text-align:%s;padding:4px 8px;border-bottom:1px solid #eef0f3">%s</td>`, al, html.EscapeString(c))
	}
	b.WriteString(`</tr>`)
	return b.String()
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

func peakWhen(out reportOut, loc *time.Location) string {
	if out.PeakAt == 0 {
		return ""
	}
	return " at " + time.UnixMilli(out.PeakAt).In(loc).Format("2006-01-02 15:04")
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

// reportCSV is the report's figures as one table: a row for the whole
// period, one per interface and one per entry of the top lists.
func reportCSV(out reportOut) []byte {
	var b bytes.Buffer
	if out.Notice != "" {
		b.WriteString("# " + out.Notice + "\n")
	}
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"section", "rank", "name", "bytes", "in_bytes", "out_bytes", "avg_bps", "peak_bps", "p95_bps",
		"in_p95_bps", "out_p95_bps", "use95_pct", "source"})
	f := func(v float64) string { return strconv.FormatFloat(v, 'f', 0, 64) }
	u := func(v uint64) string { return strconv.FormatUint(v, 10) }
	_ = w.Write([]string{"total", "", "", u(out.Totals.Wire), "", "", f(out.AvgBps), f(out.PeakBps), f(out.P95Bps), "", "", "", "flows"})
	for i, it := range out.Ifaces {
		use := ""
		if it.Speed > 0 {
			use = strconv.FormatFloat(it.Util95, 'f', 1, 64)
		}
		_ = w.Write([]string{"interface", strconv.Itoa(i + 1), csvCell(ifaceName(it)), u(it.InWire + it.OutWire), u(it.InWire), u(it.OutWire),
			"", "", "", f(it.In95), f(it.Out95), use, it.Source})
	}
	for _, tp := range []struct {
		sec  string
		rows []store.TopRow
	}{{"host", out.TopHosts}, {"application", out.TopApps}, {"country", out.TopCountries}} {
		for i, r := range tp.rows {
			_ = w.Write([]string{tp.sec, strconv.Itoa(i + 1), csvCell(r.Key), u(r.Wire), "", "", "", "", "", "", "", "", "flows"})
		}
	}
	w.Flush()
	return b.Bytes()
}
