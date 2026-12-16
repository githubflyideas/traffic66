package web

import (
	"encoding/json"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// Every language must have every key, with the same placeholders.
func TestTranslationsComplete(t *testing.T) {
	read := func(name string) map[string]string {
		b, err := fs.ReadFile(FS(), "i18n/"+name)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		return m
	}
	en := read("en.json")
	ph := regexp.MustCompile(`\{\w+\}`)
	files, _ := fs.Glob(FS(), "i18n/*.json")
	// The languages of the UI, by total number of speakers (Ethnologue).
	for _, want := range langOrder {

		if _, err := fs.Stat(FS(), "i18n/"+want+".json"); err != nil {
			t.Errorf("missing language %s", want)
		}
	}
	for _, f := range files {
		lang := strings.TrimSuffix(f[len("i18n/"):], ".json")
		m := read(f[len("i18n/"):])
		for k, v := range en {
			tv, ok := m[k]
			if !ok {
				t.Errorf("%s: missing %q", f, k)
				continue
			}
			if untranslated(lang, k, v, tv) {
				t.Errorf("%s: %q is still the English text %q", f, k, v)
			}
			a, b := ph.FindAllString(v, -1), ph.FindAllString(tv, -1)
			sort.Strings(a)
			sort.Strings(b)
			if strings.Join(a, ",") != strings.Join(b, ",") {
				t.Errorf("%s: %q placeholders %v vs %v", f, k, a, b)
			}
		}
		for k := range m {
			if _, ok := en[k]; !ok {
				t.Errorf("%s: unknown key %q", f, k)
			}
		}
	}
}

// sameAsEnglish lists the texts a language may leave exactly as in
// English although they run to two words or more: a product name, and
// terms of the trade that those languages write in English. "*" is every
// language.
var sameAsEnglish = map[string]bool{
	"*:ld.p_ad":         true, // Active Directory
	"id:wl.title":       true, // White label
	"ru:wl.title":       true,
	"vi:sankey.by_conv": true, // Client → server, as the vi columns say
}

var (
	placeholder = regexp.MustCompile(`\{\w+\}`)
	word        = regexp.MustCompile(`\p{L}{2,}`)
)

// untranslated reports a text of another language that is word for word
// the English one. One word may well be the same (Port, Total, Logo); two
// words or more are a phrase or a sentence that was not translated,
// unless sameAsEnglish lets it through.
func untranslated(lang, key, en, tv string) bool {
	if lang == "en" || tv != en || sameAsEnglish["*:"+key] || sameAsEnglish[lang+":"+key] {
		return false
	}
	return len(word.FindAllString(placeholder.ReplaceAllString(en, ""), -1)) >= 2
}

func TestUntranslatedRule(t *testing.T) {
	cases := []struct {
		lang, key, en, tv string
		want              bool
	}{
		{"fr", "range.too_long", "One query can span at most 30 days", "One query can span at most 30 days", true},
		{"bn", "bill.month_used_sub", "inbound {in} + outbound {out}", "inbound {in} + outbound {out}", true},
		{"fr", "rk.port", "Port", "Port", false},
		{"es", "fd.hm", "{h} h {m} min", "{h} h {m} min", false},
		{"de", "ld.p_ad", "Active Directory", "Active Directory", false},
		{"en", "range.too_long", "One query", "One query", false},
		{"fr", "range.too_long", "One query", "Une requête", false},
	}
	for _, c := range cases {
		if got := untranslated(c.lang, c.key, c.en, c.tv); got != c.want {
			t.Errorf("untranslated(%q, %q) = %v, want %v", c.lang, c.key, got, c.want)
		}
	}
}

// Every key the pages ask for by name is in the English file, and the
// Chinese and Japanese use their full country/region wording.
func TestTranslationsUsed(t *testing.T) {
	b, _ := fs.ReadFile(FS(), "i18n/en.json")
	en := map[string]string{}
	if err := json.Unmarshal(b, &en); err != nil {
		t.Fatal(err)
	}
	used := regexp.MustCompile(`\bt\('([a-z0-9_]+\.[a-z0-9_.]*[a-z0-9])'\s*[,)]`)
	for _, f := range []string{"app.js", "limits.js", "embed.js"} {
		js, err := fs.ReadFile(FS(), f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range used.FindAllStringSubmatch(string(js), -1) {
			if _, ok := en[m[1]]; !ok {
				t.Errorf("%s uses %q, which en.json lacks", f, m[1])
			}
		}
	}
	read := func(l string) map[string]string {
		b, _ := fs.ReadFile(FS(), "i18n/"+l+".json")
		m := map[string]string{}
		json.Unmarshal(b, &m)
		return m
	}
	for k, v := range read("zh") {
		if strings.Count(v, "国家") != strings.Count(v, "国家/地区") {
			t.Errorf("zh %s: 国家 without /地区: %s", k, v)
		}
	}
	for k, v := range read("ja") {
		if strings.Contains(v, "国家") || strings.Contains(v, "国/地域") {
			t.Errorf("ja %s: write 国・地域: %s", k, v)
		}
	}
}

// langOrder is the languages by total number of speakers (Ethnologue),
// Traditional Chinese last: its readers are fewer than Korean's. The
// README and manual switchers follow the same order.
var langOrder = []string{"en", "zh", "hi", "es", "ar", "fr", "bn", "pt", "id", "ur", "ru", "de", "ja", "vi", "ko", "zh-tw"}

// TestLanguageOrder keeps every UI language list in speaker order.
func TestLanguageOrder(t *testing.T) {
	check := func(name, src string) {
		t.Helper()
		i := strings.Index(src, "const LANGS =")
		if i < 0 {
			t.Fatalf("%s: language list not found", name)
		}
		j := strings.Index(src[i:], "];")
		if j < 0 {
			t.Fatalf("%s: language list not closed", name)
		}
		block := src[i : i+j]
		list := regexp.MustCompile(`['"]([a-z]{2}(?:-[a-z]+)?)['"]`).FindAllStringSubmatch(block, -1)
		var codes []string
		for _, x := range list {
			codes = append(codes, x[1])
		}
		// app.js pairs each code with its name; the names are not codes,
		// but a two-letter name would be read as one. Keep only the codes
		// of langOrder, in the order they appear.
		known := map[string]bool{}
		for _, c := range langOrder {
			known[c] = true
		}
		var got []string
		for _, c := range codes {
			if known[c] {
				got = append(got, c)
			}
		}
		if strings.Join(got, " ") != strings.Join(langOrder, " ") {
			t.Errorf("%s: language order %v, want %v", name, got, langOrder)
		}
	}
	app, err := fs.ReadFile(FS(), "app.js")
	if err != nil {
		t.Fatal(err)
	}
	check("app.js", string(app))
	emb, err := fs.ReadFile(FS(), "embed.js")
	if err != nil {
		t.Fatal(err)
	}
	check("embed.js", string(emb))
}
