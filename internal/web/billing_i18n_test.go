package web

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"strings"
	"testing"
)

// The customer billing page keeps its own texts. Each language file has
// the keys of the English one, and every key the page asks for exists.
func TestBillingTranslations(t *testing.T) {
	read := func(name string) map[string]string {
		b, err := fs.ReadFile(FS(), name)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	en := read("billing/i18n/en.json")
	files, _ := fs.Glob(FS(), "billing/i18n/*.json")
	for _, f := range files {
		lang := strings.TrimSuffix(strings.TrimPrefix(f, "billing/i18n/"), ".json")
		m := read(f)
		for k, v := range en {
			tv, ok := m[k]
			if !ok {
				t.Errorf("%s: missing %q", f, k)
				continue
			}
			if untranslated(lang, k, v, tv) {
				t.Errorf("%s: %q is still the English text %q", f, k, v)
			}
		}
		for k := range m {
			if _, ok := en[k]; !ok {
				t.Errorf("%s: unknown key %q", f, k)
			}
		}
	}
	js, _ := fs.ReadFile(FS(), "billing/billing.js")
	html, _ := fs.ReadFile(FS(), "billing/index.html")
	for _, m := range regexp.MustCompile(`\bt\('(b\.[a-z.]+)'[,)]`).FindAllSubmatch(js, -1) {
		if _, ok := en[string(m[1])]; !ok {
			t.Errorf("billing.js asks for %q", m[1])
		}
	}
	// Keys also travel in tables (tabs, the labels of the two books)
	// and reach t() through a variable: every quoted key must exist.
	for _, m := range regexp.MustCompile("['\"`](b\\.[a-z][a-z0-9_.]*[a-z0-9_])['\"`]").FindAllSubmatch(js, -1) {
		if _, ok := en[string(m[1])]; !ok {
			t.Errorf("billing.js names %q", m[1])
		}
	}
	for _, m := range regexp.MustCompile(`data-i="(b\.[a-z.]+)"`).FindAllSubmatch(html, -1) {
		if _, ok := en[string(m[1])]; !ok {
			t.Errorf("index.html asks for %q", m[1])
		}
	}
	for _, s := range []string{"frozen", "superseded", "void"} {
		if _, ok := en["b.st."+s]; !ok {
			t.Errorf("state %s has no text", s)
		}
	}
}
