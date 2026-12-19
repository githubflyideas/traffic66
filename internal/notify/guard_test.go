package notify

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/githubflyideas/traffic66/internal/store"
)

// A cloud machine's metadata address is not a place alerts go: as a
// webhook or a mail server it is refused when saved.
func TestMetadataAddressRefusedWhenSaved(t *testing.T) {
	base := Defaults()
	base.Enabled = true
	for _, hook := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://169.254.170.2/v2/credentials",
		"http://[fd00:ec2::254]/latest/",
		"http://100.100.100.200/latest/meta-data/",
	} {
		c := base
		c.Webhook = hook
		if err := c.Check(); !errors.Is(err, errMetadata) {
			t.Errorf("webhook %s: %v", hook, err)
		}
	}
	c := base
	c.SMTP, c.From, c.To = "169.254.169.254:25", "a@example.com", []string{"b@example.com"}
	if err := c.Check(); !errors.Is(err, errMetadata) {
		t.Errorf("mail server on the metadata address: %v", err)
	}
	// the local network stays usable
	for _, hook := range []string{"http://10.0.0.5/hook", "http://127.0.0.1:8080/hook", "https://hooks.example.com/x"} {
		c := base
		c.Webhook = hook
		if err := c.Check(); err != nil {
			t.Errorf("webhook %s refused: %v", hook, err)
		}
	}
}

// A name that resolves to a metadata address is refused when connecting,
// the address actually dialled being the one judged.
func TestMetadataAddressRefusedWhenDialled(t *testing.T) {
	for _, a := range []string{"169.254.169.254:80", "[fd00:ec2::254]:80", "100.100.100.200:80"} {
		if err := refuseMetadata("tcp", a, nil); !errors.Is(err, errMetadata) {
			t.Errorf("%s: %v", a, err)
		}
	}
	if err := refuseMetadata("tcp", "192.0.2.1:443", nil); err != nil {
		t.Errorf("an ordinary address: %v", err)
	}
	m := Compose([]store.Finding{alertFinding(1, "surge")}, 0)
	c := Defaults()
	c.Webhook = "http://169.254.169.254/latest/meta-data/"
	if err := sendWebhook(context.Background(), c, m); !errors.Is(err, errMetadata) {
		t.Errorf("webhook sent toward the metadata address: %v", err)
	}
	c = Defaults()
	c.SMTP, c.SMTPTLS = "169.254.169.254:25", "none"
	if err := sendMail(context.Background(), c, m); !errors.Is(err, errMetadata) {
		t.Errorf("mail sent toward the metadata address: %v", err)
	}
}

// A webhook's redirect is its answer, not an address to post to next.
func TestWebhookFollowsNoRedirect(t *testing.T) {
	var reached atomic.Int32
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached.Add(1)
	}))
	defer target.Close()
	hook := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL+"/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer hook.Close()
	c := Defaults()
	c.Webhook = hook.URL + "/hook?key=SECRET"
	err := sendWebhook(context.Background(), c, Compose([]store.Finding{alertFinding(1, "surge")}, 0))
	if err == nil || !strings.Contains(err.Error(), "307") || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("redirect answer: %v", err)
	}
	if reached.Load() != 0 {
		t.Error("the redirect was followed")
	}
}

// Behind a proxy the dial guard only sees the proxy's address, so a
// name that resolves to a metadata address must be refused before the
// request is handed to the proxy.
func TestMetadataNameRefusedBehindProxy(t *testing.T) {
	oldProxy, oldResolve := proxyFromEnv, resolveHost
	defer func() { proxyFromEnv, resolveHost = oldProxy, oldResolve }()
	proxyFromEnv = func(*http.Request) (*url.URL, error) {
		return url.Parse("http://127.0.0.1:3128")
	}
	resolveHost = func(_ context.Context, host string) ([]net.IP, error) {
		if host == "metadata.example" {
			return []net.IP{net.ParseIP("169.254.169.254")}, nil
		}
		return []net.IP{net.ParseIP("192.0.2.1")}, nil
	}
	req := httptest.NewRequest("POST", "http://metadata.example/latest/meta-data/", nil)
	if _, err := webhookProxy(req); !errors.Is(err, errMetadata) {
		t.Errorf("metadata name behind proxy: %v", err)
	}
	req = httptest.NewRequest("POST", "https://hooks.example.com/x", nil)
	if p, err := webhookProxy(req); err != nil || p == nil {
		t.Errorf("ordinary name behind proxy: %v %v", p, err)
	}
	// A name this machine cannot resolve cannot be checked: behind a
	// proxy it is refused, not handed over unchecked.
	resolveHost = func(context.Context, string) ([]net.IP, error) {
		return nil, &net.DNSError{Err: "no such host", Name: "x", IsNotFound: true}
	}
	req = httptest.NewRequest("POST", "https://unresolved.example/x", nil)
	if p, err := webhookProxy(req); !errors.Is(err, errUnchecked) || p != nil {
		t.Errorf("unresolvable name behind proxy: %v %v", p, err)
	}
	resolveHost = func(context.Context, string) ([]net.IP, error) { return nil, nil }
	if p, err := webhookProxy(req); !errors.Is(err, errUnchecked) || p != nil {
		t.Errorf("name with no address behind proxy: %v %v", p, err)
	}
	// No proxy: the dial guard judges the address actually connected.
	proxyFromEnv = func(*http.Request) (*url.URL, error) { return nil, nil }
	req = httptest.NewRequest("POST", "http://metadata.example/latest/", nil)
	if p, err := webhookProxy(req); err != nil || p != nil {
		t.Errorf("no proxy: %v %v", p, err)
	}
}
