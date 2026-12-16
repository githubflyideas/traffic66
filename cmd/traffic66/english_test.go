package main

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode"
)

// Code, comments, pull requests and the CHANGELOG are written in English
// only. The interface languages, the translated README and manual
// editions, and real sample data in tests are product content, so this
// check looks at comments and at the two English documents, never at
// string literals.
//
// It flags letters from non-Latin scripts. Punctuation, arrows, currency
// signs, the micro sign and accented Latin letters pass: they appear in English text and
// flagging them would only teach people to ignore the check.
func TestCommentsAndChangelogAreEnglish(t *testing.T) {
	root := filepath.Join("..", "..")
	var bad []string
	note := func(where, text string) {
		for _, r := range text {
			if r != 'µ' && unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
				bad = append(bad, where+": "+strings.TrimSpace(text))
				return
			}
		}
	}

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
		if err != nil {
			return err
		}
		for _, group := range f.Comments {
			for _, c := range group.List {
				note(path, c.Text)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{"CHANGELOG.md", filepath.Join(".github", "pull_request_template.md")} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			note(name, line)
		}
	}

	if len(bad) > 0 {
		t.Fatalf("non-English text where English only is the rule:\n%s", strings.Join(bad, "\n"))
	}
}
