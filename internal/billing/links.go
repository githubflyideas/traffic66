package billing

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"encoding/json"
	"github.com/githubflyideas/traffic66/internal/atomicfile"
)

// The links are read while a contract is being saved or an invoice
// computed, with the book's lock held, so they have a lock of their own.

// Link is one interface whose traffic is bought: an upstream's port, an
// exchange port. A cost contract names links where a customer contract
// names products.
type Link struct {
	Name     string `json:"name"`
	Exporter string `json:"exporter"`
	IfIndex  uint32 `json:"ifindex"`
	Note     string `json:"note,omitempty"`
}

var linkName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._ -]{0,63}$`)

// MaxLinks bounds the links a book holds.
const MaxLinks = 5000

func (b *Book) saveLinks() error {
	data, err := json.MarshalIndent(b.links, "", " ")
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(filepath.Join(b.dir, "links.json"), data, 0o644)
}

// Links returns the links by name.
func (b *Book) Links() []Link {
	b.lmu.RLock()
	defer b.lmu.RUnlock()
	out := append([]Link(nil), b.links...)
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Link finds one by name.
func (b *Book) Link(name string) (Link, bool) {
	b.lmu.RLock()
	defer b.lmu.RUnlock()
	for _, l := range b.links {
		if l.Name == name {
			return l, true
		}
	}
	return Link{}, false
}

// PutLink adds or replaces a link.
func (b *Book) PutLink(l Link, actor, from string) error {
	l.Name = strings.TrimSpace(l.Name)
	if !linkName.MatchString(l.Name) {
		return errors.New("link name: letters, digits, space . _ - only, up to 64")
	}
	if strings.TrimSpace(l.Exporter) == "" || l.IfIndex == 0 {
		return errors.New("a link names the device and the interface number")
	}
	if len(l.Note) > 500 {
		return errors.New("note too long")
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.lmu.Lock()
	defer b.lmu.Unlock()
	next := append([]Link(nil), b.links...)
	i := indexOf(len(next), func(i int) bool { return next[i].Name == l.Name })
	if i < 0 {
		if len(next) >= MaxLinks {
			return errors.New("too many links")
		}
		next = append(next, l)
	} else {
		next[i] = l
	}
	old := b.links
	b.links = next
	if err := b.saveLinks(); err != nil {
		b.links = old
		return err
	}
	return b.audit(actor, from, "link", l.Name, "put", l)
}

// DeleteLink removes a link no contract names.
func (b *Book) DeleteLink(name, actor, from string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, k := range b.contracts {
		for _, it := range k.Items {
			for _, o := range it.Objects {
				if o == name {
					return fmt.Errorf("contract %s bills this link", k.ID)
				}
			}
		}
	}
	b.lmu.Lock()
	defer b.lmu.Unlock()
	i := indexOf(len(b.links), func(i int) bool { return b.links[i].Name == name })
	if i < 0 {
		return errors.New("no such link")
	}
	old := b.links
	next := append(append([]Link(nil), b.links[:i]...), b.links[i+1:]...)
	b.links = next
	if err := b.saveLinks(); err != nil {
		b.links = old
		return err
	}
	return b.audit(actor, from, "link", name, "delete", nil)
}
