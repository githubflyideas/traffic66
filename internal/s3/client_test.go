package s3_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/s3"
	"github.com/githubflyideas/traffic66/internal/s3/s3test"
)

func TestPutGetListDelete(t *testing.T) {
	f := s3test.New()
	c := s3test.Client(t, f)
	ctx := context.Background()
	big := make([]byte, 2*s3.PartSize+123)
	rand.Read(big)
	for k, v := range map[string][]byte{"p/a.json": []byte("{}"), "p/b c.bin": big, "p/empty": nil, "q/other": []byte("x")} {
		if err := c.Put(ctx, k, bytes.NewReader(v)); err != nil {
			t.Fatalf("put %s: %v", k, err)
		}
	}
	if f.Puts != 3 {
		t.Errorf("%d single puts, want 3 (the large one in parts)", f.Puts)
	}
	rc, err := c.Get(ctx, "p/b c.bin")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(rc)
	rc.Close()
	if !bytes.Equal(got, big) {
		t.Errorf("the object sent in parts came back as %d bytes, want %d", len(got), len(big))
	}
	objs, err := c.List(ctx, "p/")
	if err != nil {
		t.Fatal(err)
	}
	if len(objs) != 3 || objs[0].Key != "p/a.json" || objs[1].Size != int64(len(big)) {
		t.Errorf("listing over pages: %+v", objs)
	}
	if err := c.Delete(ctx, "p/a.json"); err != nil {
		t.Fatal(err)
	}
	if err := c.Delete(ctx, "p/a.json"); err != nil {
		t.Errorf("deleting what is gone: %v", err)
	}
	if _, err := c.Get(ctx, "p/a.json"); !s3.NotFound(err) {
		t.Errorf("get of a deleted object: %v", err)
	}
}

// A body that fails half-way leaves no object and no open upload.
func TestFailedUploadIsAbandoned(t *testing.T) {
	f := s3test.New()
	c := s3test.Client(t, f)
	r := io.MultiReader(bytes.NewReader(make([]byte, s3.PartSize+1)), failing{})
	if err := c.Put(context.Background(), "k", r); err == nil {
		t.Fatal("no error")
	}
	if len(f.Objs) != 0 || len(f.Uploads) != 0 || f.Aborts != 1 {
		t.Errorf("objects %d, open uploads %d, aborts %d", len(f.Objs), len(f.Uploads), f.Aborts)
	}
}

type failing struct{}

func (failing) Read([]byte) (int, error) { return 0, fmt.Errorf("disk error") }

// Server-side encryption is asked for on the writes that create an
// object, a single PUT or the start of a multipart upload, and the
// header is signed like every x-amz- header.
func TestServerSideEncryption(t *testing.T) {
	f := s3test.New()
	type seen struct{ method, query, sse, key, signed string }
	var reqs []seen
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		_, signed, _ := strings.Cut(auth, "SignedHeaders=")
		signed, _, _ = strings.Cut(signed, ",")
		reqs = append(reqs, seen{r.Method, r.URL.RawQuery, r.Header.Get("X-Amz-Server-Side-Encryption"), r.Header.Get("X-Amz-Server-Side-Encryption-Aws-Kms-Key-Id"), signed})
		f.ServeHTTP(w, r)
	}))
	defer srv.Close()
	c := &s3.Client{Endpoint: srv.URL, Region: "us-east-1", Bucket: "bkt", AccessKey: "AK", SecretKey: "SK", PathStyle: true, SSE: "aws:kms", SSEKey: "alias/backups"}
	if err := c.Check(); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.Put(ctx, "small", bytes.NewReader([]byte("x"))); err != nil {
		t.Fatal(err)
	}
	if err := c.Put(ctx, "big", bytes.NewReader(make([]byte, s3.PartSize+1))); err != nil {
		t.Fatal(err)
	}
	creates := 0
	for _, r := range reqs {
		create := (r.method == "PUT" && r.query == "") || (r.method == "POST" && r.query == "uploads=")
		if create {
			creates++
			if r.sse != "aws:kms" || r.key != "alias/backups" {
				t.Errorf("%s ?%s: encryption %q key %q", r.method, r.query, r.sse, r.key)
			}
			if !strings.Contains(r.signed, "x-amz-server-side-encryption") {
				t.Errorf("%s ?%s: encryption header not signed (%s)", r.method, r.query, r.signed)
			}
		} else if r.sse != "" {
			t.Errorf("%s ?%s carries the encryption header", r.method, r.query)
		}
	}
	if creates != 2 {
		t.Errorf("%d creating writes, want 2: %+v", creates, reqs)
	}
	for _, bad := range []s3.Client{{SSE: "aes256"}, {SSE: "KMS"}, {SSE: "AES256", SSEKey: "k"}, {SSEKey: "k"}} {
		bad.Region, bad.Bucket, bad.AccessKey, bad.SecretKey = "us-east-1", "b", "a", "s"
		if bad.Check() == nil {
			t.Errorf("SSE %q key %q accepted", bad.SSE, bad.SSEKey)
		}
	}
}
