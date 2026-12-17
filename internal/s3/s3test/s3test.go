// Package s3test serves a fake S3 for tests.
package s3test

import (
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/githubflyideas/traffic66/internal/s3"
)

// Fake is the part of S3 the client uses, in memory, path style with the
// bucket "bkt". It checks that requests are signed, not the signature.
type Fake struct {
	mu      sync.Mutex
	Objs    map[string][]byte
	Uploads map[string]map[int][]byte
	Page    int // keys per listing page
	Puts    int // objects sent in one request
	Aborts  int // multipart uploads abandoned
}

// New returns an empty Fake.
func New() *Fake {
	return &Fake{Objs: map[string][]byte{}, Uploads: map[string]map[int][]byte{}, Page: 2}
}

// ServeHTTP answers one request.
func (f *Fake) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=AK/") {
		http.Error(w, "<Error><Code>AccessDenied</Code><Message>unsigned</Message></Error>", http.StatusForbidden)
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/bkt")
	key := strings.TrimPrefix(path, "/")
	q := r.URL.Query()
	body, _ := io.ReadAll(r.Body)
	switch {
	case r.Method == http.MethodGet && key == "":
		var keys []string
		for k := range f.Objs {
			if strings.HasPrefix(k, q.Get("prefix")) && k > q.Get("continuation-token") {
				keys = append(keys, k)
			}
		}
		sort.Strings(keys)
		type obj struct {
			Key  string
			Size int
		}
		var res struct {
			XMLName               xml.Name `xml:"ListBucketResult"`
			Contents              []obj
			IsTruncated           bool
			NextContinuationToken string
		}
		for i, k := range keys {
			if i == f.Page {
				res.IsTruncated, res.NextContinuationToken = true, keys[i-1]
				break
			}
			res.Contents = append(res.Contents, obj{k, len(f.Objs[k])})
		}
		xml.NewEncoder(w).Encode(res)
	case r.Method == http.MethodPost && q.Has("uploads"):
		id := strconv.Itoa(len(f.Uploads) + 1)
		f.Uploads[id] = map[int][]byte{}
		fmt.Fprintf(w, "<InitiateMultipartUploadResult><UploadId>%s</UploadId></InitiateMultipartUploadResult>", id)
	case r.Method == http.MethodPut && q.Has("uploadId"):
		n, _ := strconv.Atoi(q.Get("partNumber"))
		f.Uploads[q.Get("uploadId")][n] = body
		w.Header().Set("ETag", fmt.Sprintf(`"p%d"`, n))
	case r.Method == http.MethodPost && q.Has("uploadId"):
		parts := f.Uploads[q.Get("uploadId")]
		var all []byte
		for i := 1; i <= len(parts); i++ {
			all = append(all, parts[i]...)
		}
		f.Objs[key] = all
		delete(f.Uploads, q.Get("uploadId"))
		fmt.Fprint(w, "<CompleteMultipartUploadResult/>")
	case r.Method == http.MethodDelete && q.Has("uploadId"):
		delete(f.Uploads, q.Get("uploadId"))
		f.Aborts++
		w.WriteHeader(http.StatusNoContent)
	case r.Method == http.MethodPut:
		f.Objs[key] = body
		f.Puts++
	case r.Method == http.MethodGet:
		b, ok := f.Objs[key]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			fmt.Fprint(w, "<Error><Code>NoSuchKey</Code><Message>gone</Message></Error>")
			return
		}
		w.Write(b)
	case r.Method == http.MethodDelete:
		delete(f.Objs, key)
		w.WriteHeader(http.StatusNoContent)
	default:
		w.WriteHeader(http.StatusBadRequest)
	}
}

// Client is a client of a Fake served for the length of the test.
func Client(t testing.TB, f *Fake) *s3.Client {
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	return &s3.Client{Endpoint: srv.URL, Region: "us-east-1", Bucket: "bkt", AccessKey: "AK", SecretKey: "SK", PathStyle: true}
}
