package s3_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"fmt"
	"io"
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
