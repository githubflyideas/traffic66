package api

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// handlerReads works out, from this package's source, which query
// parameters each route's handler reads: the string literals given to
// .Get/.Has on url.Values (not on headers) inside the handler and inside
// every function of this package it calls, followed through the calls.
// The route's handler is the innermost function named in its line of
// Handler(): s.paidOnly("x", s.data((*Server).topn)) is topn.
type pkgSource struct {
	funcs map[string]*ast.FuncDecl // by name (methods by method name)
	reads map[string]map[string]bool
}

func loadPkgSource(t *testing.T) *pkgSource {
	t.Helper()
	fset := token.NewFileSet()
	ps := &pkgSource{funcs: map[string]*ast.FuncDecl{}, reads: map[string]map[string]bool{}}
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		af, err := parser.ParseFile(fset, f, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range af.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil {
				if _, dup := ps.funcs[fd.Name.Name]; !dup {
					ps.funcs[fd.Name.Name] = fd
				}
			}
		}
	}
	return ps
}

func mentionsHeader(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && (id.Name == "Header" || id.Name == "Trailer") {
			found = true
		}
		return true
	})
	return found
}

// readsOf is the set of query parameter names fn reads, directly or
// through the functions it calls.
func (ps *pkgSource) readsOf(fn string) map[string]bool {
	if r, ok := ps.reads[fn]; ok {
		return r
	}
	out := map[string]bool{}
	ps.reads[fn] = out // a cycle stops here
	fd := ps.funcs[fn]
	if fd == nil {
		return out
	}
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch f := call.Fun.(type) {
		case *ast.SelectorExpr:
			if (f.Sel.Name == "Get" || f.Sel.Name == "Has") && len(call.Args) == 1 && !mentionsHeader(f.X) {
				if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if s, err := strconv.Unquote(lit.Value); err == nil {
						out[s] = true
					}
				}
			}
			if _, ok := ps.funcs[f.Sel.Name]; ok {
				for k := range ps.readsOf(f.Sel.Name) {
					out[k] = true
				}
			}
		case *ast.Ident:
			if _, ok := ps.funcs[f.Name]; ok {
				for k := range ps.readsOf(f.Name) {
					out[k] = true
				}
			}
		}
		return true
	})
	return out
}

// routeInfo is what Handler() says about one route: its handler, the
// wrappers around it, and whether it is behind sign-in.
type routeInfo struct {
	handler  string
	wrappers []string
	public   bool
}

// routeHandlers maps "METHOD /path" to its routeInfo, from the
// api(…)/adminAPI(…)/mux.Handle(…) lines of Handler().
func (ps *pkgSource) routeHandlers(t *testing.T) map[string]routeInfo {
	t.Helper()
	h := ps.funcs["Handler"]
	if h == nil {
		t.Fatal("no Handler()")
	}
	out := map[string]routeInfo{}
	ast.Inspect(h.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		pat, _ := strconv.Unquote(lit.Value)
		if !strings.Contains(pat, " /") {
			return true
		}
		ri := routeInfo{public: true}
		if id, ok := call.Fun.(*ast.Ident); ok && (id.Name == "api" || id.Name == "adminAPI") {
			ri.public = false
		}
		// the innermost named function among the arguments is the
		// handler; the ones around it are wrappers
		ast.Inspect(call.Args[1], func(n ast.Node) bool {
			if se, ok := n.(*ast.SelectorExpr); ok {
				if _, isFn := ps.funcs[se.Sel.Name]; isFn {
					switch se.Sel.Name {
					case "data", "paidOnly", "adminOnly", "on", "custAPI", "costAPI", "costOn", "sameOriginOnly", "auth":
						ri.wrappers = append(ri.wrappers, se.Sel.Name)
					default:
						ri.handler = se.Sel.Name
					}
				}
			}
			return true
		})
		if ri.handler != "" {
			out[pat] = ri
		}
		return true
	})
	return out
}

// queryReads is every query parameter a route reads.
func (ps *pkgSource) queryReads(ri routeInfo) map[string]bool {
	out := map[string]bool{}
	for _, fn := range append([]string{ri.handler}, ri.wrappers...) {
		for k := range ps.readsOf(fn) {
			out[k] = true
		}
	}
	return out
}

// bodyKind is how a handler reads its body: "json", "raw" or "".
func (ps *pkgSource) bodyKind(fn string) string {
	fd := ps.funcs[fn]
	if fd == nil {
		return ""
	}
	kind := ""
	ast.Inspect(fd.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		name := ""
		switch f := call.Fun.(type) {
		case *ast.Ident:
			name = f.Name
		case *ast.SelectorExpr:
			name = f.Sel.Name
		}
		switch name {
		case "decodeJSON", "decodeBody", "decodeRO", "Decode":
			kind = "json"
		case "ReadAll", "Add":
			for _, a := range call.Args {
				if se, ok := a.(*ast.SelectorExpr); ok && se.Sel.Name == "Body" && kind == "" {
					kind = "raw"
				}
				ast.Inspect(a, func(n ast.Node) bool {
					if se, ok := n.(*ast.SelectorExpr); ok && se.Sel.Name == "Body" && kind == "" {
						kind = "raw"
					}
					return true
				})
			}
		}
		return true
	})
	return kind
}

// The API description says what each route reads: the same query
// parameters its handler reads (no more, no fewer), a request body exactly
// where the handler reads one, and public exactly for the routes outside
// the sign-in wrapper.
func TestOpenAPIMatchesHandlers(t *testing.T) {
	ps := loadPkgSource(t)
	routes := ps.routeHandlers(t)
	docs := map[string]rdoc{}
	for k, d := range apiDocs {
		docs[k] = d
	}
	for k, d := range utilityDocs {
		docs[k] = d
	}
	for _, rt := range apiRouteTable {
		if _, ok := apiDocs[rt.method+" "+rt.pat]; !ok {
			t.Errorf("%s %s: no entry in apiDocs", rt.method, rt.pat)
		}
	}
	for k := range apiDocs {
		found := false
		for _, rt := range apiRouteTable {
			found = found || rt.method+" "+rt.pat == k
		}
		if !found {
			t.Errorf("apiDocs has %s, which is not a route", k)
		}
	}
	for key, ri := range routes {
		d, ok := docs[key]
		if !ok {
			t.Errorf("%s: registered but not described", key)
			continue
		}
		read := ps.queryReads(ri)
		documented := map[string]bool{}
		for _, p := range d.params {
			if p.in != "query" {
				continue
			}
			if documented[p.name] {
				t.Errorf("%s: %s listed twice", key, p.name)
			}
			documented[p.name] = true
			if !read[p.name] {
				t.Errorf("%s: documents %q, which %s never reads", key, p.name, ri.handler)
			}
		}
		for name := range read {
			if !documented[name] {
				t.Errorf("%s: %s reads %q, which is not documented", key, ri.handler, name)
			}
		}
		if d.public != ri.public {
			t.Errorf("%s: documented public=%v, registered public=%v", key, d.public, ri.public)
		}
		method, _, _ := strings.Cut(key, " ")
		if method == "GET" {
			continue
		}
		switch bk := ps.bodyKind(ri.handler); {
		case bk == "json" && d.body == nil:
			t.Errorf("%s: %s reads a JSON body the document does not describe", key, ri.handler)
		case bk == "raw" && d.rawBody == "":
			t.Errorf("%s: %s reads an upload the document does not describe", key, ri.handler)
		case bk == "" && (d.body != nil || d.rawBody != ""):
			t.Errorf("%s: documents a body %s never reads", key, ri.handler)
		}
	}
}

// The document itself: valid shape, every operation with a 200 schema and
// a body where the method has one, the sign-in routes public.
func TestOpenAPIDocument(t *testing.T) {
	doc := openapiDoc()
	b, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Servers []map[string]any
		Paths   map[string]map[string]struct {
			Parameters  []map[string]any
			RequestBody map[string]any `json:"requestBody"`
			Responses   map[string]map[string]any
			Security    []map[string]any
		}
		Components struct{ Schemas map[string]any }
	}
	if err := json.Unmarshal(b, &d); err != nil {
		t.Fatal(err)
	}
	if len(d.Servers) == 0 {
		t.Error("no servers")
	}
	n := 0
	for p, ops := range d.Paths {
		for m, op := range ops {
			n++
			if op.Responses["200"]["content"] == nil {
				t.Errorf("%s %s: 200 without a content schema", m, p)
			}
			if (m == "post" || m == "delete") && op.RequestBody == nil {
				t.Errorf("%s %s: no requestBody", m, p)
			}
			if op.Security == nil {
				t.Errorf("%s %s: no security", m, p)
			}
		}
	}
	if n != len(apiRouteTable)+len(utilityDocs) {
		t.Errorf("%d operations, want %d", n, len(apiRouteTable)+len(utilityDocs))
	}
	for _, p := range []string{"/api/login", "/api/loginhint", "/api/openapi.json", "/healthz"} {
		for m, op := range d.Paths[p] {
			if len(op.Security) != 0 {
				t.Errorf("%s %s is public but its security is %v", m, p, op.Security)
			}
		}
	}
	if len(d.Paths["/api/status"]["get"].Security) == 0 {
		t.Error("/api/status documented as public")
	}
	// every $ref names a schema that exists
	for _, ref := range regexp.MustCompile(`#/components/schemas/(\w+)`).FindAllStringSubmatch(string(b), -1) {
		if d.Components.Schemas[ref[1]] == nil {
			t.Errorf("$ref to missing schema %s", ref[1])
		}
	}
	// a required parameter really is required: topn without dim is a 400
	var topnDim map[string]any
	for _, prm := range d.Paths["/api/topn"]["get"].Parameters {
		if prm["name"] == "dim" {
			topnDim = prm
		}
	}
	if topnDim == nil || topnDim["required"] != true {
		t.Errorf("topn dim not required: %v", topnDim)
	}
}

func TestDumpRouteReads(t *testing.T) {
	if os.Getenv("T66_DUMP") == "" {
		t.Skip("set T66_DUMP=1 to print the parameters each route reads")
	}
	ps := loadPkgSource(t)
	rh := ps.routeHandlers(t)
	keys := make([]string, 0, len(rh))
	for k := range rh {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		var ns []string
		for n := range ps.queryReads(rh[k]) {
			ns = append(ns, n)
		}
		sort.Strings(ns)
		t.Logf("%-40s %-22s %s", k, rh[k].handler, strings.Join(ns, ","))
	}
}
