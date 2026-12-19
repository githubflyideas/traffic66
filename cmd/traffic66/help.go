package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
)

// Every command's help has the same parts, in the same order: how to call
// it, what it does, examples, and its flags. The flags of serve (and the
// demo) are grouped, so a new user reads the first group and stops; the
// other commands have few flags and one list. Every flag line names its
// default, "off" and "empty" included, so nothing is left to guess.
type cmdHelp struct {
	usage, about string
	examples     []string
}

var helps = map[string]cmdHelp{
	"serve": {"traffic66 [serve] [flags]", "Collect sFlow, NetFlow and IPFIX from your devices and serve the web UI.", []string{
		"traffic66                                         # web UI on :8066, collectors on UDP 6343, 2055, 4739",
		"traffic66 -data /var/lib/traffic66 -retention-days 90",
		"traffic66 -listen sflow=:6343,netflow=:9995       # other UDP ports",
		"traffic66 -tls                                    # HTTPS with a certificate made here",
		"traffic66 -addr 127.0.0.1:8066 -public-url https://traffic66.example.org   # behind a reverse proxy",
	}},
	"demo": {"traffic66 demo [flags]", "Run with a built-in simulated network, to try traffic66 without devices.", []string{
		"traffic66 demo",
		"traffic66 demo -addr :9066 -data /tmp/t66-demo",
	}},
	"tui": {"traffic66 tui [flags]", "Open the terminal UI of a running traffic66.", []string{
		"traffic66 tui                                     # the traffic66 on this machine",
		"traffic66 tui -server https://t66.example.org -user alice",
		"traffic66 tui -lang ja",
	}},
	"simulate": {"traffic66 simulate [flags]", "Send simulated sFlow, NetFlow and IPFIX exports to a collector, for testing.", []string{
		"traffic66 simulate -to 192.0.2.10",
	}},
	"passwd": {"traffic66 passwd [flags]", "Set, add, list or delete login users. Passwords are stored hashed in\n<data directory>/password; a running traffic66 uses changes at the next sign-in.\nAdd -data <directory> when traffic66 runs with -data.", []string{
		"traffic66 passwd                                  # set the password of admin",
		"traffic66 passwd -user alice                      # add alice, or change her password",
		"traffic66 passwd -user alice -delete              # delete alice",
		"traffic66 passwd -list                            # list the users",
		"traffic66 passwd -generate                        # set a random password and print it",
		"printf 'pw\\npw\\n' | traffic66 passwd -user bob   # from a script",
	}},
	"backup": {"traffic66 backup [flags]", "Write a snapshot of the data directory: one .tar.gz with a SHA-256 for every file,\nread back and checked before it is kept. traffic66 must be stopped: a database in\nuse is not copied. The offline-analysis data and scratch files are left out.", []string{
		"traffic66 backup                                  # traffic66-backup-<date>.tar.gz here",
		"traffic66 backup -data /opt/traffic66/traffic66-data -out /mnt/usb/t66.tar.gz",
		"traffic66 backup -no-raw                          # without the flow detail: much smaller, the summaries stay",
	}},
	"restore": {"traffic66 restore [flags] FILE", "Check a snapshot against its checksums and put it into a data directory. The files\nare written beside it and moved into place only when everything matches. A directory\nthat holds something is refused unless -force, which moves it aside, never deletes it.\nGive the options before the file.", []string{
		"traffic66 restore -check t66.tar.gz               # check only",
		"traffic66 restore -data /opt/traffic66/traffic66-data t66.tar.gz",
		"traffic66 restore -force -data /opt/traffic66/traffic66-data t66.tar.gz",
		"traffic66 restore -s3-bucket my-bucket -s3-list   # the backups traffic66 took to S3 (-s3-every)",
		"traffic66 restore -s3-bucket my-bucket -data /opt/traffic66/traffic66-data   # the newest",
	}},
	"gen-token": {"traffic66 gen-token [flags]", "Make an API token for a program: it signs in as its user, within its\nscope (read: only look; write: everything the user may do), with the header\nAuthorization: Bearer <token>. Only the token's hash is stored, in\n<data directory>/tokens.json; the secret is printed once.", []string{
		"traffic66 gen-token -name zabbix                  # a read token for admin",
		"traffic66 gen-token -name backup -user alice -scope write",
		"traffic66 gen-token -name report -days 90          # stops working after 90 days",
		"traffic66 gen-token -list                         # list the tokens",
		"traffic66 gen-token -revoke <id>                  # revoke one",
	}},
	"interfaces": {"traffic66 interfaces", "List the network interfaces usable for local capture (-capture).", []string{
		"traffic66 interfaces",
	}},
	"version": {"traffic66 version", "Print the version and the kind of build.", nil},
	"pcap": {"traffic66 FILE.pcap [FILE2.pcapng FILE3.pcap] [flags]", "Analyse capture files in the web UI, on this computer only.", []string{
		"traffic66 capture.pcapng",
		"traffic66 a.pcap b.pcap -dns",
	}},
}

// flagGroup is one headed section of a command's flag list.
type flagGroup struct {
	title string
	names []string
}

// serveFlagGroups is the flag layout of serve and the demo. Flags from
// parts compiled in separately follow, grouped by extFlagGroups.
var serveFlagGroups = []flagGroup{
	{"Common options", []string{"addr", "data", "listen", "tls", "http", "user", "password", "retention-days", "min-free"}},
	{"Collection and data", []string{"capture", "archive-dir", "memory", "no-dns", "dns-upstream"}},
	{"Reverse proxy", []string{"public-url", "trusted-proxies", "tls-cert", "tls-key"}},
	{"Backup to S3", []string{"s3-bucket", "s3-every", "s3-keep", "s3-archive", "s3-prefix", "s3-region", "s3-endpoint", "s3-path-style", "s3-sse", "s3-sse-kms-key"}},
}

// extFlagGroups groups the flags a separately compiled part added (the
// ones in fs that before does not name) by their prefix, so the
// Enterprise options read as their own sections. The registration
// interface stays a plain func, which the parts already use.
func extFlagGroups(fs *flag.FlagSet, before map[string]bool) []flagGroup {
	buckets := map[string][]string{}
	fs.VisitAll(func(f *flag.Flag) {
		if before[f.Name] {
			return
		}
		title := "Enterprise"
		switch {
		case f.Name == "ldap" || strings.HasPrefix(f.Name, "ldap-"):
			title = "Enterprise · LDAP"
		case f.Name == "syslog" || strings.HasPrefix(f.Name, "syslog-"):
			title = "Enterprise · syslog"
		}
		buckets[title] = append(buckets[title], f.Name)
	})
	var out []flagGroup
	for _, title := range []string{"Enterprise · LDAP", "Enterprise · syslog", "Enterprise"} {
		if names := buckets[title]; len(names) > 0 {
			out = append(out, flagGroup{title, names})
		}
	}
	return out
}

// hiddenFlags work as before but are not shown in help: tuning and file
// locations the defaults and the web UI already cover. The manual still
// documents them.
var hiddenFlags = map[string]bool{
	"l2-overhead":   true,
	"sampling-wait": true,
	"asn":           true,
	"inventory":     true,
	"threat":        true,
}

// printHelp writes the help of a command; fs gives its flags, if any, and
// groups their layout (nil: one alphabetical list).
func printHelp(w io.Writer, name string, fs *flag.FlagSet, groups ...[]flagGroup) {
	h := helps[name]
	fmt.Fprintf(w, "Usage: %s\n\n%s\n", h.usage, h.about)
	if len(h.examples) > 0 {
		fmt.Fprint(w, "\nExamples:\n")
		for _, e := range h.examples {
			fmt.Fprintf(w, "  %s\n", e)
		}
	}
	if fs == nil {
		return
	}
	byName := map[string]*flag.Flag{}
	fs.VisitAll(func(f *flag.Flag) {
		if !hiddenFlags[f.Name] {
			byName[f.Name] = f
		}
	})
	if len(byName) == 0 {
		return
	}
	var layout []flagGroup
	if len(groups) > 0 {
		layout = groups[0]
	}
	if len(layout) == 0 {
		names := make([]string, 0, len(byName))
		for n := range byName {
			names = append(names, n)
		}
		sort.Strings(names)
		printFlagGroup(w, "Flags", names, byName)
		return
	}
	shown := map[string]bool{}
	for _, g := range layout {
		var names []string
		for _, n := range g.names {
			if byName[n] != nil && !shown[n] {
				names = append(names, n)
				shown[n] = true
			}
		}
		if len(names) > 0 {
			printFlagGroup(w, g.title, names, byName)
		}
	}
	// A flag nobody grouped is still shown: help must not lose a flag by
	// forgetting it.
	var rest []string
	for n := range byName {
		if !shown[n] {
			rest = append(rest, n)
		}
	}
	if len(rest) > 0 {
		sort.Strings(rest)
		printFlagGroup(w, "Other options", rest, byName)
	}
}

func printFlagGroup(w io.Writer, title string, names []string, byName map[string]*flag.Flag) {
	fmt.Fprintf(w, "\n%s:\n", title)
	for _, n := range names {
		f := byName[n]
		place, usage := flag.UnquoteUsage(f)
		if place != "" {
			fmt.Fprintf(w, "  -%s %s\n", f.Name, place)
		} else {
			fmt.Fprintf(w, "  -%s\n", f.Name)
		}
		fmt.Fprintf(w, "        %s (default %s)\n", usage, defaultText(f))
	}
}

// defaultText is a flag's default in words: a boolean is on or off, an
// empty string is empty, a set string is quoted.
func defaultText(f *flag.Flag) string {
	if g, ok := f.Value.(flag.Getter); ok {
		switch v := g.Get().(type) {
		case bool:
			if v {
				return "on"
			}
			return "off"
		case string:
			if v == "" {
				return "empty"
			}
			return fmt.Sprintf("%q", v)
		}
	}
	if f.DefValue == "" {
		return "empty"
	}
	return f.DefValue
}

// withHelp makes fs print the command's help for -h.
func withHelp(fs *flag.FlagSet, name string, groups ...[]flagGroup) *flag.FlagSet {
	fs.Usage = func() { printHelp(os.Stderr, name, fs, groups...) }
	return fs
}

// wantsHelp reports whether args ask for help (commands without flags).
func wantsHelp(args []string) bool {
	for _, a := range args {
		switch a {
		case "-h", "-help", "--help":
			return true
		}
	}
	return false
}
