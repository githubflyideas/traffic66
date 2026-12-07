package api

import (
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
)

// nullPaths lists where a decoded JSON value holds null.
func nullPaths(v any, at string, out *[]string) {
	switch x := v.(type) {
	case nil:
		*out = append(*out, at)
	case map[string]any:
		for k, e := range x {
			nullPaths(e, at+"."+k, out)
		}
	case []any:
		for i, e := range x {
			if i < 3 {
				nullPaths(e, fmt.Sprintf("%s[%d]", at, i), out)
			}
		}
	}
}

// A list with nothing in it is [] in every answer, not null: a program
// reading the answer loops over it, and null is not a list.
func TestEmptyListsAreNotNull(t *testing.T) {
	s, _ := billingServer(t)
	wire(s)
	h := s.Handler()
	var found []string
	for _, p := range []string{
		"/api/status", "/api/overview?range=5m", "/api/topn?range=5m&dim=client&by=wire", "/api/sankey?range=5m",
		"/api/series?range=5m&by=client", "/api/records?range=5m", "/api/threats?range=5m",
		"/api/rings?range=5m&inner=server&outer=client", "/api/geolines?range=5m", "/api/ifaces?range=5m",
		"/api/sources", "/api/inventory", "/api/racks", "/api/findings?range=5m", "/api/cleanup", "/api/geo",
		"/api/tokens", "/api/users", "/api/readonly", "/api/threats/lists", "/api/geopolicy", "/api/watches",
	} {
		r := httptest.NewRequest("GET", p, nil)
		r.SetBasicAuth("admin", "pw")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 200 {
			continue
		}
		var v any
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			continue
		}
		var nulls []string
		nullPaths(v, "", &nulls)
		for _, n := range nulls {
			if p == "/api/status" && n == ".tls" { // an object that is absent without TLS
				continue
			}
			found = append(found, strings.SplitN(p, "?", 2)[0]+" "+n)
		}
	}
	sort.Strings(found)
	if len(found) > 0 {
		t.Errorf("null where a list or object belongs:\n  %s", strings.Join(found, "\n  "))
	}
}

type nnInner struct {
	Rows []int  `json:"rows"`
	Note string `json:"note,omitempty"`
	Skip []int  `json:"skip,omitempty"`
}

// The normaliser changes nil slices, wherever they are, and leaves the rest
// as it was: values that write themselves, byte slices, nil maps and
// pointers, and answers with no nil slice at all (not copied).
func TestNoNilLists(t *testing.T) {
	enc := func(v any) string { b, _ := json.Marshal(noNilLists(v)); return string(b) }
	var nilMap map[string]int
	var nilPtr *nnInner
	var raw []byte
	for _, c := range []struct {
		in   any
		want string
	}{
		{map[string]any{"a": []string(nil), "b": []int{1}}, `{"a":[],"b":[1]}`},
		{[]nnInner{{}, {Rows: []int{2}}}, `[{"rows":[]},{"rows":[2]}]`},
		{&nnInner{}, `{"rows":[]}`},
		{map[string]any{"x": []any{[]int(nil)}}, `{"x":[[]]}`},
		{[][]float64{nil, {1}}, `[[],[1]]`},
		{map[string]any{"m": nilMap, "p": nilPtr, "b": raw}, `{"b":null,"m":null,"p":null}`},
		{map[string]any{"s": "x", "n": 3}, `{"n":3,"s":"x"}`},
		{nil, `null`},
	} {
		if got := enc(c.in); got != c.want {
			t.Errorf("%v: %s, want %s", c.in, got, c.want)
		}
	}
	in := map[string]any{"a": []int{1}}
	if out := noNilLists(in).(map[string]any); fmt.Sprintf("%p", out) != fmt.Sprintf("%p", in) {
		t.Error("an answer with no nil slice was copied")
	}
}
