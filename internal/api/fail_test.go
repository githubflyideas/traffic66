package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/githubflyideas/traffic66/internal/store"
)

func TestFailHidesDatabaseErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		code int
		kind string
		api  string
	}{
		// the caller's mistakes: 400 with the sentence
		{&store.ParamError{Msg: `bad port "x"`}, 400, "", "bad_request"},
		{fmt.Errorf("wrapped: %w", &store.ParamError{Msg: "unknown dimension"}), 400, "", "bad_request"},
		{bad("days missing"), 400, "", "bad_request"},
		{errBadRange, 400, "", "bad_range"},
		{&http.MaxBytesError{Limit: 4096}, 413, "", "too_big"},
		{unavailable("offline analysis is not available"), 409, "", "unavailable"},
		{upstream("download: 404"), 502, "", "upstream"},
		// the server's own failures
		{errors.New("something unexpected"), 500, "", "internal"},
		{&fs.PathError{Op: "open", Path: "/secret/path", Err: fs.ErrPermission}, 500, "", "file_error"},
		{errors.New("Out of Memory Error: failed to allocate data of size 64.0 MiB (256.0 MiB/256.0 MiB used)"), 503, "memory", "database"},
		{errors.New("IO Error: Could not write file \"tmp/x.tmp\": No space left on device"), 503, "storage", "database"},
		{errors.New("database/sql/driver: could not connect to database"), 503, "storage", "database"},
	} {
		w := httptest.NewRecorder()
		fail(w, tc.err)
		var body map[string]any
		json.Unmarshal(w.Body.Bytes(), &body)
		kind, _ := body["kind"].(string)
		if w.Code != tc.code || kind != tc.kind || body["code"] != tc.api {
			t.Errorf("%v: %d %v", tc.err, w.Code, body)
		}
		if strings.Contains(w.Body.String(), "Error:") || strings.Contains(w.Body.String(), "/secret") || strings.Contains(w.Body.String(), "unexpected") {
			t.Errorf("%v: server detail sent to the client: %s", tc.err, w.Body.String())
		}
	}
}

// A validation failure says what was wrong; failInput treats an
// unclassified checker error as the caller's, fail as the server's.
func TestFailInputCarriesTheSentence(t *testing.T) {
	w := httptest.NewRecorder()
	fail(w, bad("days must be 0 or more"))
	if !strings.Contains(w.Body.String(), "days must be 0 or more") {
		t.Fatalf("sentence lost: %s", w.Body)
	}
	w = httptest.NewRecorder()
	failInput(w, errors.New("password too short"))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "password too short") {
		t.Fatalf("failInput: %d %s", w.Code, w.Body)
	}
	w = httptest.NewRecorder()
	failInput(w, &fs.PathError{Op: "write", Path: "/data/x", Err: fs.ErrPermission})
	if w.Code != 500 || strings.Contains(w.Body.String(), "/data") {
		t.Fatalf("failInput on a file error: %d %s", w.Code, w.Body)
	}
}

// writeErr's "error" agrees with a "message" given beside it.
func TestErrorSentenceMatchesMessage(t *testing.T) {
	w := httptest.NewRecorder()
	writeErr(w, 400, "bad_watch", map[string]any{"message": "no product line called x"})
	var body map[string]string
	json.Unmarshal(w.Body.Bytes(), &body)
	if body["error"] != "no product line called x" || body["code"] != "bad_watch" {
		t.Fatalf("%v", body)
	}
}
