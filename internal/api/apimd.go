package api

import (
	"sort"
	"strings"
)

// apiMarkdown is the list of routes in docs/API.md: every route of
// apiRouteTable with its method, path and summary, in the table's order,
// then the utility paths outside /api/. It is made from
// the same table and summaries as /api/openapi.json, and a test holds the
// file equal to it, so the page cannot fall behind the program.
func apiMarkdown() string {
	var b strings.Builder
	cell := func(s string) string { return strings.ReplaceAll(s, "|", `\|`) }
	row := func(method, pat string, d rdoc) {
		s := d.summary
		if d.public {
			s += " (no sign-in)"
		}
		b.WriteString("| " + method + " | `" + pat + "` | " + cell(s) + " |\n")
	}
	head := func(title string) {
		b.WriteString("\n### " + title + "\n\n| Method | Path | What it does |\n|---|---|---|\n")
	}
	head("The API")
	for _, rt := range apiRouteTable {
		row(rt.method, rt.pat, apiDocs[rt.method+" "+rt.pat])
	}
	head("Outside /api/")
	keys := make([]string, 0, len(utilityDocs))
	for k := range utilityDocs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		method, pat, _ := strings.Cut(k, " ")
		row(method, pat, utilityDocs[k])
	}
	return b.String()
}
