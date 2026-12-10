package billing

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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
	seen := make([]bool, n)
	for _, o := range objects {
		rows, err := s.Rows(s.Key(o), from, to)
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			i := int((r.At - from.UnixMilli()) / (bucket * 1000))
			if i < 0 || i >= n {
				continue
			}
			in[i] += r.In
			out[i] += r.Out
			ins[i] += r.Inside
			seen[i] = true
		}
	}
	u := &tariff.Usage{Step: bucket, In: make([]float64, n), Out: make([]float64, n), Total: make([]float64, n)}
	complete := true
	for i := 0; i < n; i++ {
		if !seen[i] {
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
	fh, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o444)
	if err != nil {
		return nil, err
	}
	if _, err = fh.Write(data); err == nil {
		err = fh.Sync()
	}
	if cerr := fh.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(path)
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
	out, err := readDir(dir)
	if err != nil {
		return nil, err
	}
	for _, r := range out {
		if r.Version == version {
			return r, nil
		}
	}
	return nil, errors.New("not found after writing")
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
		if vd, err := os.ReadFile(filepath.Join(dir, strings.TrimSuffix(name, ".json")+".void.json")); err == nil {
			var v Void
			if json.Unmarshal(vd, &v) == nil {
				r.Void, r.Status = &v, "void"
			}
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
		cs, _ := os.ReadDir(filepath.Join(root, k.Name()))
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
	data, _ := json.Marshal(Void{At: time.Now().UTC(), By: actor, Reason: reason})
	if err := atomicfile.WriteFile(path, data, 0o444); err != nil {
		return err
	}
	return b.audit(actor, from, "invoice", number, "void", map[string]string{"reason": reason})
}

// Verify checks every kept invoice against its checksum and the audit log
// against its chain, and returns what does not hold.
func (b *Book) Verify() []string {
	var bad []string
	root := filepath.Join(b.dir, "invoices")
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") || strings.HasSuffix(path, ".void.json") {
			return nil
		}
		data, rerr := os.ReadFile(path)
		want, serr := os.ReadFile(path + ".sha256")
		sum := sha256.Sum256(data)
		if rerr != nil || serr != nil || strings.TrimSpace(string(want)) != hex.EncodeToString(sum[:]) {
			rel, _ := filepath.Rel(root, path)
			bad = append(bad, rel)
		}
		return nil
	})
	if err := b.VerifyAudit(); err != nil {
		bad = append(bad, err.Error())
	}
	return bad
}
