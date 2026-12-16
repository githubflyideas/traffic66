package api

import (
	"encoding/csv"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/billing"
	"github.com/githubflyideas/traffic66/internal/contract"
	"github.com/githubflyideas/traffic66/internal/store"
)

// Customer billing: customers, contracts, and the invoices made from
// them. The routes read and write Server.Cust; the amounts come from
// the 5-minute samples of the products a contract names (see
// custObjects). Writes are for the administrator.

// billAPI is one book's routes: the customer book bills products, the
// cost book bills links. They differ in where the measurements come
// from and what an object is.
type billAPI struct {
	s    *Server
	book func() *billing.Book
	src  func() billing.SampleSource
	has  func(name string) bool
	// after runs once a contract has been saved.
	after func()
	// extra adds to the answer of the book call.
	extra func(map[string]any)
}

func (s *Server) custAPI() *billAPI {
	return &billAPI{s: s, book: func() *billing.Book { return s.Cust }, src: s.custSource, has: s.hasProduct,
		after: s.SyncCustomerObjects,
		extra: func(m map[string]any) {
			var products []string
			for _, p := range s.Inv.Products() {
				products = append(products, p.Name)
			}
			m["products"] = products
		}}
}

// custSource reads the samples of the products a contract bills.
func (s *Server) custSource() billing.SampleSource {
	return billing.SampleSource{
		Key:     func(o string) string { return "product:" + o },
		Settled: s.Store.BillingSettled,
		Rows: func(key string, from, to time.Time) ([]billing.Sample, error) {
			rows, err := s.Store.BillingSamples(key, from, to)
			if err != nil {
				return nil, err
			}
			out := make([]billing.Sample, len(rows))
			for i, r := range rows {
				out[i] = billing.Sample{At: r.At, In: r.In, Out: r.Out, Inside: r.Inside}
			}
			return out, nil
		},
	}
}

// costSource reads the 5-minute samples of the interfaces a cost
// contract's links name. A bucket the counters covered for less than
// half is no measurement.
func (s *Server) costSource() billing.SampleSource {
	return billing.SampleSource{
		// the key is the interface, not the link's name: two links on one
		// interface are one set of counters and are read once
		Key: func(o string) string {
			l, ok := s.Cost.Link(o)
			if !ok {
				return "link:" + o
			}
			return l.Exporter + "|" + strconv.FormatUint(uint64(l.IfIndex), 10)
		},
		Rows: func(key string, from, to time.Time) ([]billing.Sample, error) {
			cut := strings.LastIndexByte(key, '|')
			if cut < 0 {
				return nil, nil // a link no longer defined: no measurement
			}
			exp, idx := key[:cut], key[cut+1:]
			ifIndex, err := strconv.ParseUint(idx, 10, 32)
			if err != nil {
				return nil, nil
			}
			rows, err := s.Store.IfaceSamples(exp, uint32(ifIndex), from, to)
			if err != nil {
				return nil, err
			}
			out := make([]billing.Sample, 0, len(rows))
			for _, r := range rows {
				if r.Cover >= 150 {
					out = append(out, billing.Sample{At: r.At, In: r.In, Out: r.Out})
				}
			}
			return out, nil
		},
	}
}

func (s *Server) costAPI() *billAPI {
	return &billAPI{s: s, book: func() *billing.Book { return s.Cost }, src: s.costSource,
		has: func(n string) bool { _, ok := s.Cost.Link(n); return ok },
		extra: func(m map[string]any) {
			m["links"] = s.Cost.Links()
			ifs, _ := s.Store.Interfaces(store.Query{From: time.Now().Add(-24 * time.Hour), To: time.Now()})
			if ifs == nil {
				ifs = []store.IfaceInfo{}
			}
			m["interfaces"] = ifs
		}}
}

// SyncCustomerObjects tells the store which products the contracts bill,
// beside the ones the inventory prices, so their samples are kept.
func (s *Server) SyncCustomerObjects() {
	if s.Store == nil || s.Inv == nil {
		return
	}
	objs := s.Inv.BillingObjects()
	var names []string
	if s.Cust != nil {
		names = s.Cust.Objects()
	}
	for _, name := range names {
		if p, ok := s.Inv.Product(name); ok {
			if _, have := objs["product:"+name]; !have {
				objs["product:"+name] = p.VIPs
			}
		}
	}
	s.Store.SetBillingObjects(objs)
}

func (s *Server) hasProduct(name string) bool {
	_, ok := s.Inv.Product(name)
	return ok
}

func (a *billAPI) on(h http.HandlerFunc) http.HandlerFunc {
	return a.s.paidOnly("customer_billing", func(w http.ResponseWriter, r *http.Request) {
		if a.book() == nil {
			writeErr(w, http.StatusServiceUnavailable, "unavailable", nil)
			return
		}
		h(w, r)
	})
}

func (a *billAPI) custBook(w http.ResponseWriter, r *http.Request) {
	m := map[string]any{"customers": a.book().Customers(), "contracts": a.book().Contracts(),
		"recons": a.book().Recons("")}
	a.extra(m)
	writeJSON(w, http.StatusOK, m)
}

func decodeBody(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := decodeJSON(w, r, 1<<20, v, "the body is not readable JSON"); err != nil {
		fail(w, err)
		return false
	}
	return true
}

// custFail answers an error of the billing book: its text is the
// administrator's own input being refused, so it is shown.
// custFail answers a change the book refused. Its checks speak for
// themselves (400 billing_refused, with the sentence); a file the book
// could not write is the server's failure and goes through fail, which
// keeps the path out of the answer.
func custFail(w http.ResponseWriter, err error) {
	if errors.Is(err, billing.ErrPendingInvoice) {
		// a state to wait out, not a bad request
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "code": "invoice_pending"})
		return
	}
	var pe *fs.PathError
	var le *os.LinkError
	if errors.As(err, &pe) || errors.As(err, &le) {
		fail(w, err)
		return
	}
	writeJSON(w, http.StatusBadRequest, map[string]any{"error": err.Error(), "code": "billing_refused"})
}

func (a *billAPI) custPutCustomer(w http.ResponseWriter, r *http.Request) {
	var c contract.Customer
	if !decodeBody(w, r, &c) {
		return
	}
	if err := a.book().PutCustomer(c, userOf(r), a.s.clientIP(r)); err != nil {
		custFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "saved"})
}

func (a *billAPI) custPutContract(w http.ResponseWriter, r *http.Request) {
	var k contract.Contract
	if !decodeBody(w, r, &k) {
		return
	}
	if err := a.book().PutContract(k, userOf(r), a.s.clientIP(r), a.has); err != nil {
		custFail(w, err)
		return
	}
	if a.after != nil {
		a.after()
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "saved"})
}

const atMsg = "at must be a day, YYYY-MM-DD, RFC 3339, or unix milliseconds"

// parseAt reads an instant: empty for now, unix milliseconds, RFC 3339,
// or a day, YYYY-MM-DD, taken at noon in the zone zoneSec east of UTC so
// that the day names the same date the customer's cycles are cut in.
func parseAt(v string, zoneSec int) (time.Time, error) {
	if v == "" {
		return time.Now().UTC(), nil
	}
	if ms, err := strconv.ParseInt(v, 10, 64); err == nil {
		return time.UnixMilli(ms).UTC(), nil
	}
	if t, err := time.Parse(time.RFC3339, v); err == nil {
		return t.UTC(), nil
	}
	d, err := time.ParseInLocation("2006-01-02", v, time.FixedZone("", zoneSec))
	if err != nil {
		return time.Time{}, err
	}
	return d.Add(12 * time.Hour).UTC(), nil
}

func (a *billAPI) custPreview(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("contract")
	at, err := parseAt(r.URL.Query().Get("at"), a.book().ZoneOf(id))
	if err != nil {
		writeErrMsg(w, http.StatusBadRequest, "bad_request", atMsg)
		return
	}
	inv, pts, err := a.book().Preview(id, at, a.src())
	if err != nil {
		custFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoice": inv, "points": pts})
}

func (a *billAPI) custInvoices(w http.ResponseWriter, r *http.Request) {
	recs, err := a.book().Invoices(r.URL.Query().Get("contract"))
	if err != nil {
		fail(w, err)
		return
	}
	// the list does not carry the measurements
	type row struct {
		*billing.Record
		Points []billing.Points `json:"points,omitempty"`
	}
	out := make([]row, len(recs))
	for i, x := range recs {
		out[i] = row{Record: x}
	}
	writeJSON(w, http.StatusOK, out)
}

func (a *billAPI) custInvoice(w http.ResponseWriter, r *http.Request) {
	rec, err := a.book().Invoice(r.URL.Query().Get("number"))
	if err != nil {
		writeErr(w, http.StatusNotFound, "not_found", nil)
		return
	}
	switch r.URL.Query().Get("format") {
	case "csv":
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="`+safeFile(rec.Number)+`.csv"`)
		w.Write([]byte("\xef\xbb\xbf"))
		cw := csv.NewWriter(w)
		inv := rec.Invoice
		cw.Write([]string{"number", "customer", "contract", "from", "to", "version", "currency", "subtotal", "adjusted", "tax", "total", "complete", "status"})
		cw.Write([]string{rec.Number, inv.Customer, inv.Contract, inv.From.Format(time.RFC3339), inv.To.Format(time.RFC3339),
			strconv.Itoa(rec.Version), inv.Currency, minor(inv.Subtotal, inv.Exponent), minor(inv.Adjusted, inv.Exponent),
			minor(inv.Tax, inv.Exponent), minor(inv.Total, inv.Exponent), strconv.FormatBool(inv.Complete), rec.Status})
		cw.Write(nil)
		cw.Write([]string{"number", "kind", "ref", "object", "description", "quantity", "price", "amount", "note"})
		for _, l := range inv.Lines {
			cw.Write([]string{rec.Number, l.Kind, l.Ref, l.Object, l.Description, l.Quantity, l.Price, minor(l.Amount, inv.Exponent), l.Note})
		}
		cw.Flush()
	default:
		writeJSON(w, http.StatusOK, rec)
	}
}

func safeFile(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '/' || r == '\\' || r == '"' || r < 32 {
			return '_'
		}
		return r
	}, s)
}

// minor writes an amount in smallest units as a decimal in the major unit.
func minor(a int64, exp int) string {
	neg := a < 0
	if neg {
		a = -a
	}
	s := strconv.FormatInt(a, 10)
	if exp > 0 {
		for len(s) <= exp {
			s = "0" + s
		}
		s = s[:len(s)-exp] + "." + s[len(s)-exp:]
	}
	if neg {
		s = "-" + s
	}
	return s
}

func (a *billAPI) custFreeze(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Contract string `json:"contract"`
		At       string `json:"at"`
		Partial  bool   `json:"partial"`
		Revise   bool   `json:"revise"`
		Reason   string `json:"reason"`
	}
	if !decodeBody(w, r, &in) {
		return
	}
	at, err := parseAt(in.At, a.book().ZoneOf(in.Contract))
	if err != nil {
		writeErrMsg(w, http.StatusBadRequest, "bad_request", atMsg)
		return
	}
	rec, err := a.book().Freeze(in.Contract, at, a.src(), billing.FreezeOpts{
		Actor: userOf(r), From: a.s.clientIP(r), Partial: in.Partial, Revise: in.Revise, Reason: in.Reason})
	if err != nil {
		custFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (a *billAPI) custVoid(w http.ResponseWriter, r *http.Request) {
	var in struct{ Number, Reason string }
	if !decodeBody(w, r, &in) {
		return
	}
	if err := a.book().VoidInvoice(in.Number, userOf(r), a.s.clientIP(r), in.Reason); err != nil {
		custFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "voided"})
}

func (a *billAPI) custVerify(w http.ResponseWriter, r *http.Request) {
	bad := a.book().Verify()
	if bad == nil {
		bad = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": len(bad) == 0, "problems": bad})
}

func (a *billAPI) custAudit(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if n <= 0 || n > 1000 {
		n = 200
	}
	es, err := a.book().Audit(r.URL.Query().Get("object"), n)
	if err != nil && !errors.Is(err, errBadRange) {
		fail(w, err)
		return
	}
	if es == nil {
		es = []billing.AuditEntry{}
	}
	writeJSON(w, http.StatusOK, es)
}

// ---- the cost book's own calls

func (s *Server) costPutLink(w http.ResponseWriter, r *http.Request) {
	var l billing.Link
	if !decodeBody(w, r, &l) {
		return
	}
	if err := s.Cost.PutLink(l, userOf(r), s.clientIP(r)); err != nil {
		custFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "saved"})
}

func (s *Server) costDeleteLink(w http.ResponseWriter, r *http.Request) {
	if err := s.Cost.DeleteLink(r.URL.Query().Get("name"), userOf(r), s.clientIP(r)); err != nil {
		custFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "deleted"})
}

func (s *Server) costPutRecon(w http.ResponseWriter, r *http.Request) {
	var in billing.Recon
	if !decodeBody(w, r, &in) {
		return
	}
	if err := s.Cost.PutRecon(in, userOf(r), s.clientIP(r)); err != nil {
		custFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"ok": "saved"})
}

// costOn guards the cost routes beside the common ones: a book of its own,
// kept nowhere else.
func (s *Server) costOn(h http.HandlerFunc) http.HandlerFunc { return s.costAPI().on(h) }
