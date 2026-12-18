package main

import "testing"

// A store reached over plain http:// on another machine is warned about;
// https:// and a store on this machine are not.
func TestS3PlainHTTPNote(t *testing.T) {
	for ep, warn := range map[string]bool{
		"":                               false,
		"https://minio.example.org:9000": false,
		"http://127.0.0.1:9000":          false,
		"http://[::1]:9000":              false,
		"http://localhost:9000":          false,
		"http://minio.example.org:9000":  true,
		"HTTP://10.0.0.5:9000":           true,
	} {
		if got := (&s3Flags{endpoint: ep}).plainNote() != ""; got != warn {
			t.Errorf("%q: warned %v, want %v", ep, got, warn)
		}
	}
}
