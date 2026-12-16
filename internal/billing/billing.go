// Package billing keeps what the customer invoices are made from — the
// customers, their contracts — and the invoices once they are frozen.
//
// Everything is under one directory, apart from the traffic data:
//
//	customers.json, contracts.json   the book, replaced atomically
//	audit.log                        one JSON line per change, each carrying the
//	                                 hash of the line before it
//	invoices/<customer>/<cycle>/vN.json        a frozen invoice, written once
//	invoices/<customer>/<cycle>/vN.json.sha256 its checksum
//	invoices/<customer>/<cycle>/vN.void.json   the mark of a voided invoice
//
// A frozen file is never rewritten: a correction is a new version, a
// withdrawal a separate mark file.
package billing

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
	"github.com/githubflyideas/traffic66/internal/contract"
)

// Book is the customers and contracts, and the directory they live in.
type Book struct {
	mu        sync.Mutex
	lmu       sync.RWMutex // the links, see links.go
	dir       string
	customers []*contract.Customer
	contracts []*contract.Contract
	links     []Link
	recons    []Recon
}

// Open reads the book in dir; a directory with nothing in it is an empty book.
func Open(dir string) (*Book, error) {
	b := &Book{dir: dir}
	if err := os.MkdirAll(filepath.Join(dir, "invoices"), 0o755); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "customers.json"), &b.customers); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "contracts.json"), &b.contracts); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "links.json"), &b.links); err != nil {
		return nil, err
	}
	if err := readJSON(filepath.Join(dir, "recon.json"), &b.recons); err != nil {
		return nil, err
	}
	if err := b.recoverFreezes(); err != nil {
		return nil, err
	}
	return b, nil
}

func readJSON(path string, v any) error {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

func (b *Book) saveFile(name string, v any) error {
	data, err := json.MarshalIndent(v, "", " ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(filepath.Join(b.dir, name), data, 0o644)
}

// Limits on what the book holds.
const (
	MaxCustomers = 10000
	MaxContracts = 100000
)

// Customers returns a copy of the customers, by id.
func (b *Book) Customers() []contract.Customer {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]contract.Customer, 0, len(b.customers))
	for _, c := range b.customers {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Contracts returns a copy of the contracts, by id.
func (b *Book) Contracts() []contract.Contract {
	b.mu.Lock()
	defer b.mu.Unlock()
	out := make([]contract.Contract, 0, len(b.contracts))
	for _, k := range b.contracts {
		out = append(out, *k)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Customer and Contract find one by id.
func (b *Book) Customer(id string) (contract.Customer, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, c := range b.customers {
		if c.ID == id {
			return *c, true
		}
	}
	return contract.Customer{}, false
}

func (b *Book) Contract(id string) (contract.Contract, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, k := range b.contracts {
		if k.ID == id {
			return *k, true
		}
	}
	return contract.Contract{}, false
}

// PutCustomer adds or replaces a customer.
func (b *Book) PutCustomer(c contract.Customer, actor, from string) error {
	if err := c.Validate(); err != nil {
		return err
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	next := append([]*contract.Customer(nil), b.customers...)
	i := indexOf(len(next), func(i int) bool { return next[i].ID == c.ID })
	if i < 0 {
		if len(next) >= MaxCustomers {
			return errors.New("too many customers")
		}
		next = append(next, &c)
	} else {
		next[i] = &c
	}
	old := b.customers
	b.customers = next
	if err := b.saveFile("customers.json", next); err != nil {
		b.customers = old
		return err
	}
	return b.audit(actor, from, "customer", c.ID, "put", c)
}

// PutContract adds or replaces a contract after every check: the
// contract itself, the objects it names, and that no object is billed
// twice at once.
func (b *Book) PutContract(k contract.Contract, actor, from string, hasObject func(string) bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	var cust *contract.Customer
	for _, c := range b.customers {
		if c.ID == k.Customer {
			cust = c
		}
	}
	if cust == nil {
		return errors.New("no such customer")
	}
	if cust.Disabled && !k.Disabled {
		return errors.New("the customer is disabled")
	}
	if err := k.Validate(cust, hasObject); err != nil {
		return err
	}
	// Refused when saved; one saved before still computes, with a
	// warning that keeps its invoices from freezing as complete.
	if dup := k.DoubleBilled(); len(dup) > 0 {
		return errors.New(dup[0])
	}
	next := append([]*contract.Contract(nil), b.contracts...)
	i := indexOf(len(next), func(i int) bool { return next[i].ID == k.ID })
	if i < 0 {
		if len(next) >= MaxContracts {
			return errors.New("too many contracts")
		}
		next = append(next, &k)
	} else {
		if next[i].Customer != k.Customer {
			return errors.New("a contract keeps its customer")
		}
		next[i] = &k
	}
	if err := contract.CheckOverlap(b.customers, next); err != nil {
		return err
	}
	old := b.contracts
	b.contracts = next
	if err := b.saveFile("contracts.json", next); err != nil {
		b.contracts = old
		return err
	}
	return b.audit(actor, from, "contract", k.ID, "put", k)
}

// Objects is every product name a contract bills.
func (b *Book) Objects() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	seen := map[string]bool{}
	var out []string
	for _, k := range b.contracts {
		if k.Disabled {
			continue
		}
		for _, it := range k.Items {
			for _, o := range it.Objects {
				if !seen[o] {
					seen[o] = true
					out = append(out, o)
				}
			}
		}
	}
	sort.Strings(out)
	return out
}

func indexOf(n int, f func(int) bool) int {
	for i := 0; i < n; i++ {
		if f(i) {
			return i
		}
	}
	return -1
}

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	At     time.Time       `json:"at"`
	Actor  string          `json:"actor"`
	From   string          `json:"from,omitempty"`
	Kind   string          `json:"kind"`
	Object string          `json:"object"`
	Action string          `json:"action"`
	Detail json.RawMessage `json:"detail,omitempty"`
	Prev   string          `json:"prev"`
	Hash   string          `json:"hash"`
}

func (e *AuditEntry) sum() string {
	c := *e
	c.Hash = ""
	data, _ := json.Marshal(c)
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

// audit appends one entry; the caller holds b.mu.
func (b *Book) audit(actor, from, kind, object, action string, detail any) error {
	raw, err := json.Marshal(detail)
	if err != nil {
		return err
	}
	e := AuditEntry{At: time.Now().UTC(), Actor: actor, From: from, Kind: kind, Object: object, Action: action, Detail: raw}
	last, err := b.lastHash()
	if err != nil {
		return err
	}
	e.Prev = last
	e.Hash = e.sum()
	line, _ := json.Marshal(e)
	f, err := os.OpenFile(filepath.Join(b.dir, "audit.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := f.Write(append(line, '\n')); err != nil {
		return err
	}
	return f.Sync()
}

func (b *Book) lastHash() (string, error) {
	var last string
	err := b.eachAudit(func(e AuditEntry) error { last = e.Hash; return nil })
	return last, err
}

func (b *Book) eachAudit(f func(AuditEntry) error) error {
	fh, err := os.Open(filepath.Join(b.dir, "audit.log"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer fh.Close()
	sc := bufio.NewScanner(fh)
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var e AuditEntry
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return fmt.Errorf("audit log: %w", err)
		}
		if err := f(e); err != nil {
			return err
		}
	}
	return sc.Err()
}

// Audit returns the entries about one object ("" for all), newest first,
// at most limit.
func (b *Book) Audit(object string, limit int) ([]AuditEntry, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []AuditEntry
	err := b.eachAudit(func(e AuditEntry) error {
		if object == "" || e.Object == object {
			out = append(out, e)
		}
		return nil
	})
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, err
}

// VerifyAudit checks that every entry carries the hash of its content
// and the hash of the entry before.
func (b *Book) VerifyAudit() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	prev, n := "", 0
	return b.eachAudit(func(e AuditEntry) error {
		n++
		if e.Prev != prev || e.Hash != e.sum() {
			return fmt.Errorf("audit log: entry %d does not follow from the one before", n)
		}
		prev = e.Hash
		return nil
	})
}
