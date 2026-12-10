package billing

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/githubflyideas/traffic66/internal/atomicfile"
)

// Recon is what the other side billed for a cycle, written down to be
// held against what was worked out here.
type Recon struct {
	Contract string    `json:"contract"`
	Cycle    string    `json:"cycle"`  // the day the cycle starts, YYYY-MM-DD in the customer's zone
	Amount   int64     `json:"amount"` // billed, in the smallest currency unit
	Figure   string    `json:"figure,omitempty"`
	Note     string    `json:"note,omitempty"`
	By       string    `json:"by"`
	At       time.Time `json:"at"`
}

// PutRecon records the other side's bill for a cycle, replacing an
// earlier record of the same cycle; the earlier one stays in the audit log.
func (b *Book) PutRecon(r Recon, actor, from string) error {
	if _, err := time.Parse("2006-01-02", r.Cycle); err != nil {
		return errors.New("cycle: a date, YYYY-MM-DD")
	}
	if len(r.Note) > 500 || len(r.Figure) > 32 {
		return errors.New("note or figure too long")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if _, _, err := b.pair(r.Contract); err != nil {
		return err
	}
	r.By, r.At = actor, time.Now().UTC()
	old := b.recons
	next := make([]Recon, 0, len(old)+1)
	for _, x := range old {
		if x.Contract != r.Contract || x.Cycle != r.Cycle {
			next = append(next, x)
		}
	}
	next = append(next, r)
	if len(next) > 100000 {
		return errors.New("too many records")
	}
	b.recons = next
	data, err := json.MarshalIndent(next, "", " ")
	if err == nil {
		err = atomicfile.WriteFile(filepath.Join(b.dir, "recon.json"), data, 0o644)
	}
	if err != nil {
		b.recons = old
		return err
	}
	return b.audit(actor, from, "recon", r.Contract+"/"+r.Cycle, "put", r)
}

// Recons lists the records of a contract ("" for all), newest cycle first.
func (b *Book) Recons(contractID string) []Recon {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []Recon
	for _, r := range b.recons {
		if contractID == "" || strings.EqualFold(r.Contract, contractID) {
			out = append(out, r)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Cycle > out[j].Cycle })
	return out
}
