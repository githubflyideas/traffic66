package api

import (
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log"
	"math"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/store"
)

// Monthly statements: once a month is over, the hourly figures of every
// product line are frozen into a file of their own. The file is written
// once and never changed; next to it sits its SHA-256, so a later check
// shows whether it is still what was frozen. A statement is a registered
// feature, like the Traffic statistics it comes from.
//
// Files: <data>/statements/YYYY-MM/<line>.json and <line>.json.sha256.
// traffic66 never overwrites or deletes them, and a purge of the flow
// data does not touch them.

const statementFormat = 1

var statementMonth = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// statement is what one file holds: the hourly figures of a product line
// over one calendar month in the zone it was frozen in.
type statement struct {
	Format  int    `json:"format"`
	Month   string `json:"month"`
	Group   string `json:"group"`
	ZoneSec int    `json:"tz_seconds"` // the zone the month and the hours were cut in
	Frozen  int64  `json:"frozen_at"`
	Version string `json:"version"`
	*billingOut
	// Complete is false when the records do not reach back to the start
	// of the month: the figures are then what was left, and say so.
	Complete bool `json:"complete"`
}

// statementName makes a safe file name of a product line's name: the
// letters and digits stay (any script), the rest becomes a dash, and a
// short hash of the full name keeps two lines that differ only in
// punctuation apart.
func statementName(group string) string {
	var b strings.Builder
	for _, r := range group {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r > 127 && r != 0xFFFD:
			b.WriteRune(r)
		default:
			if !strings.HasSuffix(b.String(), "-") {
				b.WriteByte('-')
			}
		}
	}
	h := sha256.Sum256([]byte(group))
	n := strings.Trim(b.String(), "-")
	if len(n) > 40 {
		n = strings.TrimRight(n[:40], "-")
		for !isRuneStart(n) { // cut inside a multibyte character
			n = n[:len(n)-1]
		}
	}
	return n + "-" + hex.EncodeToString(h[:3])
}

func isRuneStart(s string) bool { return strings.ToValidUTF8(s, "�") == s }

func (s *Server) statementDir() string { return filepath.Join(s.DataDir, "statements") }

// monthRange is a calendar month cut in the zone.
func monthRange(month string, zoneSec int) (time.Time, time.Time, error) {
	if !statementMonth.MatchString(month) {
		return time.Time{}, time.Time{}, errBadRange
	}
	tm, _ := time.Parse("2006-01", month)
	zone := time.FixedZone("", zoneSec)
	from := time.Date(tm.Year(), tm.Month(), 1, 0, 0, 0, 0, zone)
	return from.UTC(), from.AddDate(0, 1, 0).UTC(), nil
}

// freezeMonth writes the statement of every product line for a finished
// month, skipping the ones already frozen. It returns the lines it wrote.
func (s *Server) freezeMonth(month string, zoneSec int, now time.Time) ([]string, error) {
	from, to, err := monthRange(month, zoneSec)
	if err != nil {
		return nil, err
	}
	if s.DataDir == "" || s.Inv == nil {
		return nil, unavailable("statements need a data directory")
	}
	if now.Before(to.Add(time.Hour)) {
		return nil, errMonthOpen
	}
	var done []string
	type freezeObj struct {
		kind, Name string
		addrs      []netip.Addr
	}
	var objs []freezeObj
	for _, p := range s.Inv.Products() {
		objs = append(objs, freezeObj{"product", p.Name, p.VIPs})
	}
	for _, p := range s.Inv.Pools() {
		objs = append(objs, freezeObj{"pool", p.Name, p.Addrs})
	}
	for _, p := range objs {
		if len(p.addrs) == 0 {
			continue
		}
		dir := filepath.Join(s.statementDir(), month)
		path := filepath.Join(dir, statementName(p.Name)+".json")
		if _, err := os.Stat(path); err == nil {
			continue
		}
		q := store.Query{From: from, To: to, ZoneOffset: time.Duration(zoneSec) * time.Second}
		b, err := s.Store.BillingHourly(q, p.addrs)
		if err != nil {
			return done, fmt.Errorf("%s: %w", p.Name, err)
		}
		if b.Bytes == 0 && len(b.Members) == 0 {
			continue // nothing was carried: nothing to state
		}
		obj := billingObject{Kind: p.kind, Name: p.Name, Addrs: p.addrs}
		out := s.billingOutOf(obj, q, b)
		if err := s.attachCharge(obj, q, out); err != nil {
			return done, fmt.Errorf("%s: %w", p.Name, err)
		}
		st := statement{Format: statementFormat, Month: month, Group: p.Name, ZoneSec: zoneSec,
			Frozen: now.UnixMilli(), Version: s.Version, billingOut: out,
			Complete: out.DataFrom == 0 || out.DataFrom <= from.UnixMilli()+int64(time.Hour/time.Millisecond)}
		body, err := json.MarshalIndent(st, "", " ")
		if err != nil {
			return done, err
		}
		if err := writeOnce(path, body); err != nil {
			return done, err
		}
		done = append(done, p.Name)
		s.audit("statement frozen month=%s group=%s", month, p.Name)
	}
	return done, nil
}

// writeOnce writes the file and its checksum, refusing to replace
// either. The checksum goes last: a file without one is incomplete and
// is reported as such, never as a statement.
func writeOnce(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444)
	if err != nil {
		return err
	}
	_, err = f.Write(body)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
		return err
	}
	sum := sha256.Sum256(body)
	line := hex.EncodeToString(sum[:]) + "  " + filepath.Base(path) + "\n"
	return os.WriteFile(path+".sha256", []byte(line), 0o444)
}

var errMonthOpen = errors.New("month_open")

// statementLoop freezes the months that have ended, once an hour. It
// looks at the last six months, so a installation that was off over a
// month end catches up, and a month whose records have already expired
// from the summaries simply has nothing to freeze.
func (s *Server) statementLoop() {
	// the first look comes after the installation has settled, not at
	// the very start
	time.Sleep(2 * time.Minute)
	for {
		if s.pagesOpen() && s.DataDir != "" && s.Store != nil {
			now := time.Now()
			_, off := now.Zone()
			zone := time.FixedZone("", off)
			first := time.Date(now.In(zone).Year(), now.In(zone).Month(), 1, 0, 0, 0, 0, zone)
			for i := 1; i <= 6; i++ {
				m := first.AddDate(0, -i, 0)
				if ds := s.Store.DataStart(); ds.IsZero() || ds.After(m.AddDate(0, 1, 0)) {
					continue
				}
				if _, err := s.freezeMonth(m.Format("2006-01"), off, now); err != nil && !errors.Is(err, errMonthOpen) {
					log.Printf("statements: %s: %v", m.Format("2006-01"), err)
				}
			}
		}
		time.Sleep(time.Hour)
	}
}

type statementRow struct {
	Month    string   `json:"month"`
	Group    string   `json:"group"`
	File     string   `json:"file"`
	SHA256   string   `json:"sha256"`
	Frozen   int64    `json:"frozen_at"`
	Bytes    uint64   `json:"bytes"`
	P95Bps   float64  `json:"p95_bps"`
	Amount   *float64 `json:"amount,omitempty"`
	Pool     string   `json:"pool,omitempty"`
	Currency string   `json:"currency,omitempty"`
	Decimals int      `json:"currency_decimals,omitempty"`
	Size     int64    `json:"size"`
	// OK is set by a check only
	OK   *bool  `json:"ok,omitempty"`
	Note string `json:"note,omitempty"`
}

// listStatements reads the directory; with check it also recomputes each
// file's SHA-256 and compares it with the one written beside it.
func (s *Server) listStatements(check bool) []statementRow {
	var rows []statementRow
	months, _ := os.ReadDir(s.statementDir())
	for _, m := range months {
		if !m.IsDir() || !statementMonth.MatchString(m.Name()) {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(s.statementDir(), m.Name()))
		for _, f := range files {
			if f.IsDir() || !strings.HasSuffix(f.Name(), ".json") {
				continue
			}
			path := filepath.Join(s.statementDir(), m.Name(), f.Name())
			row := statementRow{Month: m.Name(), File: f.Name()}
			body, err := os.ReadFile(path)
			if err != nil {
				row.Note = "unreadable"
				rows = append(rows, row)
				continue
			}
			row.Size = int64(len(body))
			sum := sha256.Sum256(body)
			row.SHA256 = hex.EncodeToString(sum[:])
			var st struct {
				Group    string  `json:"group"`
				Frozen   int64   `json:"frozen_at"`
				Bytes    uint64  `json:"bytes"`
				P95      float64 `json:"p95_bps"`
				Pool     string  `json:"pool"`
				Currency string  `json:"currency"`
				Decimals int     `json:"currency_decimals"`
				Charge   *struct {
					Amount float64 `json:"amount"`
				} `json:"charge"`
			}
			json.Unmarshal(body, &st)
			row.Group, row.Frozen, row.Bytes, row.P95Bps = st.Group, st.Frozen, st.Bytes, st.P95
			row.Pool, row.Currency, row.Decimals = st.Pool, st.Currency, st.Decimals
			if st.Charge != nil {
				row.Amount = &st.Charge.Amount
			}
			if check {
				want, err := os.ReadFile(path + ".sha256")
				ok := err == nil && strings.HasPrefix(strings.TrimSpace(string(want)), row.SHA256)
				row.OK = &ok
				if err != nil {
					row.Note = "no_checksum"
				} else if !ok {
					row.Note = "changed"
				}
			}
			rows = append(rows, row)
		}
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Month != rows[j].Month {
			return rows[i].Month > rows[j].Month
		}
		return rows[i].Group < rows[j].Group
	})
	return rows
}

// GET /api/statements. A read-only account sees the frozen months of
// its own bound product line and no other line's: the filter is here,
// on the server, not in the page. A VIP-bound account has no
// statements — they are frozen per product line — and gets the empty
// list, which is the truth.
func (s *Server) getStatements(w http.ResponseWriter, r *http.Request) {
	rows := s.listStatements(false)
	if ro, isRO := s.roRole(userOf(r)); isRO {
		kept := []statementRow{}
		for _, row := range rows {
			if ro.Kind == "product" && row.Group == ro.Object {
				kept = append(kept, row)
			}
		}
		rows = kept
	}
	writeJSON(w, http.StatusOK, map[string]any{"statements": rows})
}

// GET /api/statements/verify
func (s *Server) verifyStatements(w http.ResponseWriter, r *http.Request) {
	rows := s.listStatements(true)
	bad := 0
	for _, x := range rows {
		if x.OK == nil || !*x.OK {
			bad++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"statements": rows, "checked": len(rows), "changed": bad})
}

// POST /api/statements?month=YYYY-MM&tz=… freezes a finished month now.
func (s *Server) postStatement(w http.ResponseWriter, r *http.Request) {
	month := r.URL.Query().Get("month")
	zo := int(zoneOffset(r.URL.Query().Get("tz")).Seconds())
	done, err := s.freezeMonth(month, zo, time.Now())
	if err != nil {
		if errors.Is(err, errMonthOpen) {
			writeErr(w, http.StatusBadRequest, "month_open", nil)
			return
		}
		fail(w, err)
		return
	}
	s.audit("statement freeze month=%s lines=%d", month, len(done))
	writeJSON(w, http.StatusOK, map[string]any{"month": month, "frozen": done})
}

// GET /api/statements/file?month=&file=&format=json|csv
func (s *Server) getStatementFile(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	month, file := v.Get("month"), v.Get("file")
	if !statementMonth.MatchString(month) || file != filepath.Base(file) || !strings.HasSuffix(file, ".json") {
		writeErrMsg(w, http.StatusBadRequest, "bad_request", "month must be YYYY-MM and file the name of a statement .json file")
		return
	}
	body, err := os.ReadFile(filepath.Join(s.statementDir(), month, file))
	if err == nil {
		if ro, isRO := s.roRole(userOf(r)); isRO {
			var head struct {
				Group string `json:"group"`
			}
			json.Unmarshal(body, &head)
			if ro.Kind != "product" || head.Group != ro.Object {
				writeErr(w, http.StatusForbidden, "readonly_scope", nil)
				return
			}
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		writeErr(w, http.StatusNotFound, "not_found", nil)
		return
	} else if err != nil {
		fail(w, err)
		return
	}
	if v.Get("format") == "csv" {
		var st statement
		st.billingOut = &billingOut{}
		if err := json.Unmarshal(body, &st); err != nil || st.Billing == nil {
			writeErr(w, http.StatusInternalServerError, "bad_statement", nil)
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+strings.TrimSuffix(file, ".json")+`-`+month+`.csv"`)
		w.Write([]byte{0xEF, 0xBB, 0xBF})
		writeStatementCSV(csv.NewWriter(w), &st)
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+file[:len(file)-5]+`-`+month+`.json"`)
	w.Write(body)
}

func writeStatementCSV(cw *csv.Writer, st *statement) {
	cw.Write([]string{"hour_start", "in_bytes", "out_bytes", "bytes", "in_bps", "out_bps", "total_bps"})
	zone := time.FixedZone("", st.ZoneSec)
	secs := float64(st.Step)
	for i, t := range st.Times {
		cw.Write([]string{time.UnixMilli(t).In(zone).Format(time.RFC3339),
			strconv.FormatInt(int64(math.Round(st.In[i]*secs/8)), 10),
			strconv.FormatInt(int64(math.Round(st.Out[i]*secs/8)), 10),
			strconv.FormatInt(int64(math.Round(st.Total[i]*secs/8)), 10),
			strconv.FormatFloat(st.In[i], 'f', 0, 64), strconv.FormatFloat(st.Out[i], 'f', 0, 64),
			strconv.FormatFloat(st.Total[i], 'f', 0, 64)})
	}
	cw.Write([]string{"total", strconv.FormatUint(st.InBytes, 10), strconv.FormatUint(st.OutBytes, 10), strconv.FormatUint(st.Bytes, 10), "", "", ""})
	cw.Write([]string{"p95_bps", strconv.FormatFloat(st.P95Bps, 'f', 0, 64)})
	cw.Write([]string{"avg_bps", strconv.FormatFloat(st.AvgBps, 'f', 0, 64)})
	cw.Write([]string{"peak_bps", strconv.FormatFloat(st.PeakBps, 'f', 0, 64)})
	if st.Method != "" {
		cw.Write([]string{"method", st.Method})
		cw.Write([]string{"dir", st.Dir})
	}
	if st.Pool != "" {
		cw.Write([]string{"pool", st.Pool})
	}
	if st.Charge != nil {
		cw.Write([]string{"currency", st.Currency})
		cw.Write([]string{"price", st.Charge.PriceText})
		cw.Write([]string{"overage", strconv.FormatFloat(st.Charge.Overage, 'f', -1, 64)})
		cw.Write([]string{"amount", strconv.FormatFloat(st.Charge.Amount, 'f', -1, 64)})
	}
	cw.Flush()
}
