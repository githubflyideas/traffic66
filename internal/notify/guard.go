package notify

import (
	"errors"
	"net"
	"net/http"
	"syscall"
	"time"
)

// errMetadata is the answer for an address that serves a cloud
// machine's own metadata and credentials. Alerts never go there: a
// webhook or mail server set to it would send a request no alert needs.
var errMetadata = errors.New("a cloud metadata address cannot receive alerts")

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
		Proxy:                 http.ProxyFromEnvironment,
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: sendTimeout,
		MaxIdleConns:          4,
		IdleConnTimeout:       time.Minute,
		ForceAttemptHTTP2:     true,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}
