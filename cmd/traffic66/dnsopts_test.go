package main

import (
	"testing"
)

// Reverse lookups run at a fixed rate with a fixed cache in every
// installation; choosing the upstream server is a registered feature.
// Unregistered, -dns-upstream gives way to the system resolver and is
// named for the log; registered, it is used as given.
func TestDNSOptionsByRegistration(t *testing.T) {
	f := serveFlags{dnsUpstream: "10.0.0.53:53"}
	o, ignored := dnsOptions(f, true)
	if o.Upstream != "10.0.0.53:53" || o.PerSecond != dnsDefaultRate || o.TTL != dnsDefaultTTL || len(ignored) != 0 {
		t.Errorf("registered: %+v %v", o, ignored)
	}
	o, ignored = dnsOptions(f, false)
	if o.Upstream != "" || o.PerSecond != dnsDefaultRate || o.TTL != dnsDefaultTTL || len(ignored) != 1 || ignored[0] != "-dns-upstream" {
		t.Errorf("unregistered: %+v %v", o, ignored)
	}
	// nothing set, nothing to say
	if _, ignored := dnsOptions(serveFlags{}, false); len(ignored) != 0 {
		t.Errorf("defaults reported as ignored: %v", ignored)
	}
}
