package api

import (
	"encoding/json"
	"fmt"
	"sync"
	"testing"
)

// Read-only and ordinary accounts live in the same password file. Nothing
// limits how many there are, and creating them in parallel along both
// paths loses none: the two paths share the file's lock.
func TestAccountsBothPathsParallel(t *testing.T) {
	_, h, pw := apiRulesServer(t)
	ck := apiLogin(t, h, pw)
	var wg sync.WaitGroup
	codes := make([]int, 20)
	for i := range codes {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 0 {
				body := fmt.Sprintf(`{"user":"mixuser%d","password":"a-long-enough-password"}`, i)
				codes[i] = apiCall(h, "POST", "/api/users", body, ck, "").Code
			} else {
				body := fmt.Sprintf(`{"user":"mixro%d","password":"a-long-enough-password","kind":"vip","object":"203.0.113.10"}`, i)
				codes[i] = apiCall(h, "POST", "/api/readonly", body, ck, "").Code
			}
		}(i)
	}
	wg.Wait()
	for i, c := range codes {
		if c != 200 {
			t.Errorf("create %d: %d", i, c)
		}
	}
	w := apiCall(h, "GET", "/api/users", "", ck, "")
	var out struct {
		Users []string `json:"users"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil || len(out.Users) != 21 {
		t.Fatalf("user list: %d users (%v) %s", len(out.Users), err, w.Body)
	}
}
