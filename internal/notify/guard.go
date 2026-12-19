package notify

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"time"
)

// errMetadata is the answer for an address that serves a cloud
// machine's own metadata and credentials. Alerts never go there: a
// webhook or mail server set to it would send a request no alert needs.
var errMetadata = errors.New("a cloud metadata address cannot receive alerts")

// errUnchecked is the answer behind a proxy for a webhook host that
// this machine cannot resolve: the proxy would connect to an address
// nobody checked, so nothing is sent.
var errUnchecked = errors.New("behind a proxy the webhook's host name must resolve on this machine too, so that its address can be checked; nothing was sent")

// metadataNets are the addresses cloud platforms serve instance
// metadata on: the IPv4 link-local range (AWS, Google Cloud, Azure,
// Oracle and others use 169.254.169.254; ECS 169.254.170.2), AWS's
// IPv6 address and Alibaba Cloud's.
var metadataNets = func() []*net.IPNet {
	var ns []*net.IPNet
	for _, c := range []string{"169.254.0.0/16", "fd00:ec2::254/128", "100.100.100.200/32"} {
		_, n, _ := net.ParseCIDR(c)
		ns = append(ns, n)
	}
	return ns
}()

func isMetadata(ip net.IP) bool {
	for _, n := range metadataNets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// metadataHost reports whether host, as written, is a metadata address.
// A name is judged by the address it resolves to when connecting.
func metadataHost(host string) bool {
	ip := net.ParseIP(host)
	return ip != nil && isMetadata(ip)
}

// refuseMetadata is a dialer's Control: it sees the address actually
// connected to, after every name lookup.
func refuseMetadata(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	if metadataHost(host) {
		return errMetadata
	}
	return nil
}

// dialer connects to mail servers and webhooks.
var dialer = &net.Dialer{Timeout: sendTimeout, Control: refuseMetadata}

// webhookClient posts to webhooks. It follows no redirect: a webhook is
// the address it was given, and its answer, redirect or not, is the
// result.
var webhookClient = &http.Client{
	Transport: &http.Transport{
		Proxy:                 webhookProxy,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: sendTimeout,
		MaxIdleConns:          4,
		IdleConnTimeout:       time.Minute,
		ForceAttemptHTTP2:     true,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// proxyFromEnv and resolveHost are seams for tests.
var (
	proxyFromEnv = http.ProxyFromEnvironment
	resolveHost  = func(ctx context.Context, host string) ([]net.IP, error) {
		return net.DefaultResolver.LookupIP(ctx, "ip", host)
	}
)

// webhookProxy is the transport's proxy choice. Behind a proxy the
// dial guard only sees the proxy's own address, so the name is judged
// here, by what it resolves to, before the request is handed over. A
// name that does not resolve here is refused: it cannot be checked.
// With no proxy the dial guard judges the address actually connected.
func webhookProxy(req *http.Request) (*url.URL, error) {
	proxy, err := proxyFromEnv(req)
	if err != nil || proxy == nil {
		return proxy, err
	}
	host := req.URL.Hostname()
	if metadataHost(host) {
		return nil, errMetadata
	}
	if net.ParseIP(host) == nil {
		ips, err := resolveHost(req.Context(), host)
		if err != nil || len(ips) == 0 {
			return nil, errUnchecked
		}
		for _, ip := range ips {
			if isMetadata(ip) {
				return nil, errMetadata
			}
		}
	}
	return proxy, nil
}
