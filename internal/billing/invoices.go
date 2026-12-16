package billing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/contract"
	"github.com/githubflyideas/traffic66/internal/tariff"
)

// Sample is one 5-minute bucket of an object: bytes arriving, bytes sent,
// and the bytes that stayed inside it.
type Sample struct {
	At     int64 // bucket start, unix milliseconds
	In     uint64
	Out    uint64
	Inside uint64
}

const bucket = 300 // seconds

// SampleSource answers a contract's questions from 5-minute samples.
// Rows gives the samples of one key; Key names the key of a product.
type SampleSource struct {
	Rows func(key string, from, to time.Time) ([]Sample, error)
	Key  func(object string) string
	// Settled, when set, is the moment up to which the samples are final;
	// a bucket ending after it may still grow and is no measurement.
	Settled func() time.Time
}

// Usage sums the objects bucket by bucket. A bucket with no sample is
// no measurement (negative), not zero.
func (s SampleSource) Usage(objects []string, from, to time.Time) (*contract.Measured, error) {
	n := int(to.Sub(from) / (bucket * time.Second))
	if to.Sub(from)%(bucket*time.Second) != 0 {
		n++
	}
	in := make([]uint64, n)
	out := make([]uint64, n)
	ins := make([]uint64, n)
	coverage := make([]int, n)
	last := make([]int, n)
	dup := make([]bool, n)
	// Each key is read once: two names of one object (or the same name
	// twice) would add its bytes twice.
	seen := map[string]bool{}
	keys := 0
	for _, o := range objects {
		k := s.Key(o)
		if seen[k] {
			continue
		}
		seen[k] = true
		keys++
		rows, err := s.Rows(k, from, to)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			i := int((r.At - from.UnixMilli()) / (bucket * 1000))
			if i < 0 || i >= n {
				continue
			}
			if last[i] == keys {
				// a second sample of one key in one bucket: which one is
				// right is unknown, and adding both bills more than was
				// measured, so the bucket is no measurement
				dup[i] = true
				continue
			}
			last[i] = keys
			coverage[i]++
			in[i] += r.In
			out[i] += r.Out
			ins[i] += r.Inside
		}
	}
	u := &tariff.Usage{Step: bucket, In: make([]float64, n), Out: make([]float64, n), Total: make([]float64, n)}
	complete := true
	var settled time.Time
	if s.Settled != nil {
		settled = s.Settled()
	}
	for i := 0; i < n; i++ {
		end := from.Add(time.Duration(i+1) * bucket * time.Second)
		if keys == 0 || coverage[i] != keys || dup[i] || (s.Settled != nil && end.After(settled)) {
			u.In[i], u.Out[i], u.Total[i] = -1, -1, -1
			complete = false
			continue
		}
		u.In[i] = float64(in[i]) * 8 / bucket
		u.Out[i] = float64(out[i]) * 8 / bucket
		t := in[i] + out[i]
		if t >= ins[i] {
			t -= ins[i]
		}
		u.Total[i] = float64(t) * 8 / bucket
		u.InBytes += in[i]
		u.OutBytes += out[i]
		u.TotalBytes += t
	}
	return &contract.Measured{Usage: u, Complete: complete}, nil
}

// Points is the measurement behind one figure of an invoice, kept with it
// so the figure can be checked after the samples are gone.
type Points struct {
	Objects  []string  `json:"objects"`
	From     time.Time `json:"from"`
	To       time.Time `json:"to"`
	Step     int64     `json:"step"`
	In       []float64 `json:"in"`
	Out      []float64 `json:"out"`
	Total    []float64 `json:"total"`
	Complete bool      `json:"complete"`
}

type recorder struct {
	src contract.Source
	got []Points
}

func (r *recorder) Usage(objects []string, from, to time.Time) (*contract.Measured, error) {
	m, err := r.src.Usage(objects, from, to)
	if err == nil && m != nil && m.Usage != nil {
		r.got = append(r.got, Points{Objects: append([]string(nil), objects...), From: from, To: to,
			Step: m.Usage.Step, In: m.Usage.In, Out: m.Usage.Out, Total: m.Usage.Total, Complete: m.Complete})
	}
	return m, err
}

// Frozen is an invoice as it is kept.
type Frozen struct {
	Format   int               `json:"format"`
	Number   string            `json:"number"`
	Version  int               `json:"version"`
	Invoice  *contract.Invoice `json:"invoice"`
	Points   []Points          `json:"points"`
	FrozenAt time.Time         `json:"frozen_at"`
	By       string            `json:"by"`
	// Reason is the note of a revision or of a freeze on partial data.
	Reason  string `json:"reason,omitempty"`
	Partial bool   `json:"partial,omitempty"`
	// Contract is the contract as it stood.
	Contract contract.Contract `json:"contract"`
	Customer contract.Customer `json:"customer"`
}

// Record is a kept invoice with its present state.
type Record struct {
	Frozen
	Status string `json:"status"` // frozen, superseded or void
	Void   *Void  `json:"void,omitempty"`
	SHA256 string `json:"sha256"`
}

// Void is the mark of a withdrawn invoice.
type Void struct {
	At     time.Time `json:"at"`
	By     string    `json:"by"`
	Reason string    `json:"reason"`
}

func (b *Book) pair(contractID string) (*contract.Customer, *contract.Contract, error) {
	var k *contract.Contract
	for _, x := range b.contracts {
		if x.ID == contractID {
			k = x
		}
	}
	if k == nil {
		return nil, nil, errors.New("no such contract")
	}
	for _, c := range b.customers {
		if c.ID == k.Customer {
			return c, k, nil
		}
	}
	return nil, nil, errors.New("no such customer")
}

// ZoneOf is the zone, in seconds east of UTC, of the customer of the
// contract, 0 when there is no such contract.
func (b *Book) ZoneOf(contractID string) int {
	b.mu.Lock()
	defer b.mu.Unlock()
	if c, _, err := b.pair(contractID); err == nil {
		return c.ZoneSec
	}
	return 0
}

// Preview works out the invoice of the cycle containing at, without
// keeping anything, with the measurements it rests on.
func (b *Book) Preview(contractID string, at time.Time, src contract.Source) (*contract.Invoice, []Points, error) {
	b.mu.Lock()
	c, k, err := b.pair(contractID)
	var cc contract.Customer
	var kk contract.Contract
	if err == nil {
		cc, kk = *c, *k
	}
	b.mu.Unlock()
	if err != nil {
		return nil, nil, err
	}
	rec := &recorder{src: src}
	inv, err := contract.Compute(&cc, &kk, contract.CycleOf(&cc, &kk, at), rec)
	if err != nil {
		return nil, nil, err
	}
	return inv, rec.got, nil
}

func cycleDir(c *contract.Customer, p contract.Period) string {
	return p.From.In(time.FixedZone("", c.ZoneSec)).Format("2006-01-02")
}

// FreezeOpts are the choices of a freeze.
type FreezeOpts struct {
	Actor, From string
	// Partial freezes an invoice that rests on incomplete measurements;
	// Reason is then required and is kept with it.
	Partial bool
	// Revise freezes a new version over an existing one; Reason is required.
	Revise bool
	Reason string
}

// Freeze computes and keeps the invoice of the cycle containing at.
func (b *Book) Freeze(contractID string, at time.Time, src contract.Source, o FreezeOpts) (*Record, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	c, k, err := b.pair(contractID)
	if err != nil {
		return nil, err
	}
	p := contract.CycleOf(c, k, at)
	if !p.To.Before(time.Now()) {
		return nil, errors.New("the cycle has not ended")
	}
	rec := &recorder{src: src}
	inv, err := contract.Compute(c, k, p, rec)
	if err != nil {
		return nil, err
	}
	if !inv.Complete && !o.Partial {
		return nil, errors.New("incomplete: " + strings.Join(inv.Warnings, "; "))
	}
	if (o.Partial || o.Revise) && strings.TrimSpace(o.Reason) == "" {
		return nil, errors.New("a reason is required")
	}
	dir := filepath.Join(b.dir, "invoices", k.ID, cycleDir(c, p))
	// An interrupted freeze of this cycle waits for the recovery at the
	// next start, whatever version it was: say so before anything else
	// refuses, so the answer names what is to be done.
	if pend, err := filepath.Glob(filepath.Join(dir, "v*.json.pending")); err != nil {
		return nil, err
	} else if len(pend) > 0 {
		return nil, ErrPendingInvoice
	}
	recs, err := readDir(dir)
	if err != nil {
		return nil, err
	}
	version := 1
	for _, r := range recs {
		if r.Version >= version {
			version = r.Version + 1
		}
		if r.Status == "frozen" && !o.Revise {
			return nil, errors.New("already frozen: a new version needs a reason")
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	f := Frozen{Format: 1, Number: fmt.Sprintf("%s-%s-v%d", k.ID, cycleDir(c, p), version), Version: version,
		Invoice: inv, Points: rec.got, FrozenAt: time.Now().UTC(), By: o.Actor, Reason: o.Reason,
		Partial: !inv.Complete, Contract: *k, Customer: *c}
	data, err := json.MarshalIndent(f, "", " ")
	if err != nil {
		return nil, err
	}
	path := filepath.Join(dir, "v"+strconv.Itoa(version)+".json")
	pending := path + ".pending"
	hashes, err := b.invoiceHashes()
	if err != nil {
		return nil, err
	}
	if hashes[f.Number] != "" {
		return nil, fmt.Errorf("invoice already audited: %s", f.Number)
	}
	if _, err := os.Lstat(pending); err == nil {
		return nil, ErrPendingInvoice
	} else if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err := atomicfile.WriteFile(pending, data, 0o600); err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	hexsum := hex.EncodeToString(sum[:])
	if err := atomicfile.WriteFile(path+".sha256", []byte(hexsum+"\n"), 0o444); err != nil {
		return nil, err
	}
	action := "freeze"
	if o.Revise {
		action = "revise"
	}
	if err := b.audit(o.Actor, o.From, "invoice", f.Number, action, map[string]any{"sha256": hexsum, "total": inv.Total, "reason": o.Reason}); err != nil {
		return nil, err
	}
	if err := publishFreeze(pending, path); err != nil {
		// audited but not published: the pending file waits for the
		// recovery at the next start, like any interrupted freeze
		log.Printf("billing: audited invoice %s not published, left for recovery: %v", f.Number, err)
		return nil, ErrPendingInvoice
	}
	return &Record{Frozen: f, SHA256: hexsum, Status: "frozen"}, nil
}

// readDir reads every kept invoice of one cycle, with its state.
func readDir(dir string) ([]*Record, error) {
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var recs []*Record
	for _, e := range ents {
		name := e.Name()
		if !strings.HasPrefix(name, "v") || !strings.HasSuffix(name, ".json") || strings.HasSuffix(name, ".void.json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		var r Record
		if err := json.Unmarshal(data, &r.Frozen); err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		sum := sha256.Sum256(data)
		r.SHA256 = hex.EncodeToString(sum[:])
		r.Status = "frozen"
		marker := filepath.Join(dir, strings.TrimSuffix(name, ".json")+".void.json")
		v, err := readVoid(marker)
		if err == nil {
			r.Void, r.Status = v, "void"
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		recs = append(recs, &r)
	}
	sort.Slice(recs, func(i, j int) bool { return recs[i].Version < recs[j].Version })
	live := -1
	for i, r := range recs {
		if r.Status == "frozen" {
			live = i
		}
	}
	for i, r := range recs {
		if r.Status == "frozen" && i != live {
			r.Status = "superseded"
		}
	}
	return recs, nil
}

func readVoid(path string) (*Void, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var v Void
	if json.Unmarshal(data, &v) != nil || v.At.IsZero() || strings.TrimSpace(v.Reason) == "" {
		return nil, fmt.Errorf("invalid void record: %s", path)
	}
	return &v, nil
}

// ErrPendingInvoice refuses a freeze while an interrupted freeze of
// the same invoice waits on disk: a restart recovers it (or sets it
// aside unaudited) before the freeze may be retried. The API names it
// with a code so the page can say it in the reader's language.
var ErrPendingInvoice = errors.New("pending invoice: restart to recover before retrying")

// Invoices lists the kept invoices of a contract ("" for all), newest cycle first.
func (b *Book) Invoices(contractID string) ([]*Record, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []*Record
	root := filepath.Join(b.dir, "invoices")
	ks, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, k := range ks {
		if contractID != "" && k.Name() != contractID {
			continue
		}
		cs, err := os.ReadDir(filepath.Join(root, k.Name()))
		if err != nil {
			return nil, err
		}
		for _, c := range cs {
			recs, err := readDir(filepath.Join(root, k.Name(), c.Name()))
			if err != nil {
				return nil, err
			}
			out = append(out, recs...)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].Invoice.From.Equal(out[j].Invoice.From) {
			return out[i].Invoice.From.After(out[j].Invoice.From)
		}
		return out[i].Number > out[j].Number
	})
	return out, nil
}

// Invoice finds one kept invoice by number.
func (b *Book) Invoice(number string) (*Record, error) {
	recs, err := b.Invoices("")
	if err != nil {
		return nil, err
	}
	for _, r := range recs {
		if r.Number == number {
			return r, nil
		}
	}
	return nil, errors.New("no such invoice")
}

// VoidInvoice withdraws a frozen invoice; its file stays.
func (b *Book) VoidInvoice(number, actor, from, reason string) error {
	if strings.TrimSpace(reason) == "" {
		return errors.New("a reason is required")
	}
	r, err := b.Invoice(number)
	if err != nil {
		return err
	}
	if r.Status == "void" {
		return errors.New("already void")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	c := r.Customer
	k := r.Contract
	p := contract.Period{From: r.Invoice.From, To: r.Invoice.To}
	path := filepath.Join(b.dir, "invoices", k.ID, cycleDir(&c, p), "v"+strconv.Itoa(r.Version)+".void.json")
	if _, err := os.Stat(path); err == nil {
		return errors.New("already void")
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	data, _ := json.Marshal(Void{At: time.Now().UTC(), By: actor, Reason: reason})
	if err := atomicfile.WriteFile(path, data, 0o444); err != nil {
		return err
	}
	return b.audit(actor, from, "invoice", number, "void", map[string]string{"reason": reason})
}

// Verify checks every kept invoice against its checksum and the audit log
// against its chain, and returns what does not hold.
func (b *Book) Verify() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	expected, auditErr := b.invoiceHashes()
	var bad []string
	root := filepath.Join(b.dir, "invoices")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() && strings.HasSuffix(path, ".json.pending") {
			bad = append(bad, "pending: "+path)
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		if strings.HasSuffix(path, ".void.json") {
			if _, err := readVoid(path); err != nil {
				bad = append(bad, err.Error())
			}
			return nil
		}
		data, rerr := os.ReadFile(path)
		want, serr := os.ReadFile(path + ".sha256")
		sum := sha256.Sum256(data)
		hash := hex.EncodeToString(sum[:])
		var header struct{ Number string }
		invalid := json.Unmarshal(data, &header) != nil || header.Number == ""
		if auditErr == nil {
			invalid = invalid || expected[header.Number] != hash
			delete(expected, header.Number)
		}
		if invalid || rerr != nil || serr != nil || strings.TrimSpace(string(want)) != hash {
			rel, _ := filepath.Rel(root, path)
			bad = append(bad, rel)
		}
		return nil
	})
	if err != nil {
		bad = append(bad, err.Error())
	}
	if auditErr != nil {
		bad = append(bad, auditErr.Error())
	} else {
		for number := range expected {
			bad = append(bad, "missing invoice: "+number)
		}
	}
	return bad
}

// Caller owns the book lock or is opening the book.
func (b *Book) invoiceHashes() (map[string]string, error) {
	hashes := make(map[string]string)
	prev := ""
	err := b.eachAudit(func(e AuditEntry) error {
		if e.Prev != prev || e.Hash != e.sum() {
			return errors.New("broken audit chain")
		}
		prev = e.Hash
		if e.Kind != "invoice" || (e.Action != "freeze" && e.Action != "revise") {
			return nil
		}
		var detail struct{ SHA256 string }
		if json.Unmarshal(e.Detail, &detail) != nil || len(detail.SHA256) != 64 || hashes[e.Object] != "" {
			return fmt.Errorf("invalid invoice audit: %s", e.Object)
		}
		hashes[e.Object] = detail.SHA256
		return nil
	})
	return hashes, err
}

func publishFreeze(pending, path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("invoice already exists: %s", path)
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Chmod(pending, 0o444); err != nil {
		return err
	}
	return os.Rename(pending, path)
}

// Only publish an interrupted freeze if audited bytes and checksum agree.
func (b *Book) recoverFreezes() error {
	var hashes map[string]string
	return filepath.WalkDir(filepath.Join(b.dir, "invoices"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".json.pending") {
			return err
		}
		if !d.Type().IsRegular() {
			return fmt.Errorf("unexpected pending file: %s", p)
		}
		if hashes == nil {
			hashes, err = b.invoiceHashes()
			if err != nil {
				return err
			}
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		var f Frozen
		if json.Unmarshal(data, &f) != nil || f.Invoice == nil || f.Number == "" {
			return fmt.Errorf("invalid pending invoice: %s", p)
		}
		path := strings.TrimSuffix(p, ".pending")
		want := hashes[f.Number]
		if want == "" {
			// Keep unaudited data for inspection, outside the invoice list.
			return os.Rename(p, p+".uncommitted-"+strconv.FormatInt(time.Now().UnixNano(), 10))
		}
		sum := sha256.Sum256(data)
		check, err := os.ReadFile(path + ".sha256")
		if err != nil || want != hex.EncodeToString(sum[:]) || strings.TrimSpace(string(check)) != want {
			return fmt.Errorf("pending invoice checksum mismatch: %s", p)
		}
		return publishFreeze(p, path)
	})
}
