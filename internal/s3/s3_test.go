package s3

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// The examples of AWS's Signature Version 4 documentation for S3 ("Examples:
// signature calculations in AWS Signature Version 4"), signed again here.
func TestSignatureMatchesAWSExamples(t *testing.T) {
	c := &Client{Endpoint: "https://s3.amazonaws.com", Region: "us-east-1", Bucket: "examplebucket",
		AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
		now: func() time.Time { return time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC) }}
	const empty = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	for _, tc := range []struct {
		name string
		q    url.Values
		sig  string
	}{
		{"bucket lifecycle", url.Values{"lifecycle": {""}}, "fea454ca298b7da1c68078a5d1bdbfbbe0d65c699e0f91ac7a200a0136783543"},
		{"list objects", url.Values{"max-keys": {"2"}, "prefix": {"J"}}, "34b48302e7b5fa45bde8084f4b7868a86f0a534bc59db6670ed5711ef69dc6f7"},
	} {
		u := c.objectURL("", tc.q)
		req, _ := http.NewRequest(http.MethodGet, u.String(), nil)
		c.sign(req, u, empty)
		auth := req.Header.Get("Authorization")
		if !strings.HasSuffix(auth, "Signature="+tc.sig) || !strings.Contains(auth, "SignedHeaders=host;x-amz-content-sha256;x-amz-date,") {
			t.Errorf("%s: %s", tc.name, auth)
		}
	}
}

func TestEncodeKeys(t *testing.T) {
	if got := encodePath("/b/raw/2026-12-17/a b+c.parquet"); got != "/b/raw/2026-12-17/a%20b%2Bc.parquet" {
		t.Error(got)
	}
	if got := canonicalQuery(url.Values{"prefix": {"a/b c"}, "list-type": {"2"}}); got != "list-type=2&prefix=a%2Fb%20c" {
		t.Error(got)
	}
}

func TestCheck(t *testing.T) {
	c := &Client{Region: "us-east-1", Bucket: "b"}
	if err := c.Check(); err == nil || !strings.Contains(err.Error(), "AWS_ACCESS_KEY_ID") {
		t.Errorf("no credentials: %v", err)
	}
	c.AccessKey, c.SecretKey, c.Endpoint = "a", "s", "minio:9000"
	if err := c.Check(); err == nil {
		t.Error("an endpoint with no scheme was taken")
	}
	c.Endpoint = ""
	if err := c.Check(); err != nil {
		t.Error(err)
	}
	if got := c.base().String(); got != "https://b.s3.us-east-1.amazonaws.com" {
		t.Error(got)
	}
}

// A busy or failing service is tried again; a refusal is not.
func TestRetry(t *testing.T) {
	var mu sync.Mutex
	fail, calls := 0, 0
	status := http.StatusServiceUnavailable
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		calls++
		if fail > 0 {
			fail--
			w.WriteHeader(status)
			fmt.Fprint(w, "<Error><Code>X</Code><Message>m</Message></Error>")
			return
		}
		io.Copy(io.Discard, r.Body)
	}))
	defer srv.Close()
	var waits []time.Duration
	c := &Client{Endpoint: srv.URL, Region: "us-east-1", Bucket: "b", AccessKey: "AK", SecretKey: "SK", PathStyle: true,
		wait: func(_ context.Context, d time.Duration) error { waits = append(waits, d); return nil }}
	ctx := context.Background()

	fail = 2
	if err := c.Put(ctx, "k", strings.NewReader("x")); err != nil {
		t.Fatalf("two 503s then success: %v", err)
	}
	if calls != 3 || len(waits) != 2 || waits[0] != time.Second || waits[1] != 2*time.Second {
		t.Errorf("%d calls, waits %v", calls, waits)
	}

	calls, fail = 0, 10
	if err := c.Put(ctx, "k", strings.NewReader("x")); err == nil {
		t.Fatal("no error after every try failed")
	}
	if calls != tries {
		t.Errorf("%d calls, want %d", calls, tries)
	}

	calls, fail, status = 0, 10, http.StatusForbidden
	if err := c.Put(ctx, "k", strings.NewReader("x")); err == nil || calls != 1 {
		t.Errorf("a refusal: %v after %d calls", err, calls)
	}
}
