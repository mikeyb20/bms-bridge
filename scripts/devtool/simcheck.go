package main

import (
	"fmt"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Hosts that demo files, fixtures and tests may name. The first line is the
// eval lab's simulators, the second is this machine, the third are fixture
// names that the config tests only parse and never dial.
var simHosts = map[string]bool{
	"faultbox": true, "ahu-sim": true, "elevator-sim": true,
	"localhost": true, "127.0.0.1": true,
	"gw": true, "gw-b": true, "gw-9": true,
}

// harmlessIPs may appear in test inputs, but never as an address to dial.
// 10.0.0.5 is the pretend remote caller in the status API's sign-in tests.
var harmlessIPs = map[string]bool{"10.0.0.5": true}

// docRanges are reserved for documentation (RFC 5737, RFC 3849), so nothing
// real answers there.
var docRanges = []netip.Prefix{
	netip.MustParsePrefix("192.0.2.0/24"), netip.MustParsePrefix("198.51.100.0/24"),
	netip.MustParsePrefix("203.0.113.0/24"), netip.MustParsePrefix("2001:db8::/32"),
}

var (
	// address: "host:port" in a device map, on any port.
	mapAddress = regexp.MustCompile(`(?im)^[^#\n]*\baddress["']?\s*:\s*["']?([A-Za-z0-9_][A-Za-z0-9_.-]*):\d+`)
	// host:port anywhere, on the ports building protocols and the lab use:
	// Modbus TCP and TLS, the lab's faultbox, BACnet/IP.
	fieldPort = regexp.MustCompile(`([A-Za-z0-9_][A-Za-z0-9_.-]*):(?:502|802|1502|1503|47808)\b`)
	// Any IP address written out, whatever it is used for. The second form also
	// finds times and MAC addresses, which don't parse as an address.
	ipLiterals = []*regexp.Regexp{
		regexp.MustCompile(`\b(\d{1,3}(?:\.\d{1,3}){3})\b`),
		regexp.MustCompile(`(?:^|[^0-9A-Za-z_:.])([0-9A-Fa-f]{0,4}:[0-9A-Fa-f:]*:[0-9A-Fa-f:.]*)`),
	}
)

// simCheck fails when anything the tests or the demo load names a host that
// isn't a simulator. It catches a real controller's address being written down;
// it can't see one that is put together at run time.
func (a *app) simCheck([]string) error {
	out, err := output(a.dir, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	if err != nil {
		return err
	}
	var bad []string
	for _, file := range splitNUL(out) {
		if !isTestInput(file) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(a.dir, file))
		if os.IsNotExist(err) {
			continue // deleted but not committed yet
		} else if err != nil {
			return err
		}
		for _, h := range realHosts(string(data)) {
			bad = append(bad, file+": "+h)
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("simulators only, but these name another host:\n  %s", strings.Join(bad, "\n  "))
	}
	return nil
}

func isTestInput(file string) bool {
	name := path.Base(file)
	return strings.HasPrefix(file, "configs/") || isTest(file) || strings.HasPrefix(file, "scripts/") ||
		strings.HasPrefix(name, "docker-compose") || strings.HasPrefix(name, "compose")
}

func realHosts(text string) []string {
	var bad []string
	for _, re := range []*regexp.Regexp{mapAddress, fieldPort} {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			if !simHosts[strings.ToLower(m[1])] {
				bad = append(bad, m[1])
			}
		}
	}
	for _, re := range ipLiterals {
		for _, m := range re.FindAllStringSubmatch(text, -1) {
			lit := strings.TrimRight(m[1], ".")
			if ip, err := netip.ParseAddr(lit); err == nil && !harmlessIP(ip) {
				bad = append(bad, lit)
			}
		}
	}
	return bad
}

func harmlessIP(ip netip.Addr) bool {
	if ip.IsLoopback() || ip.IsUnspecified() || harmlessIPs[ip.String()] {
		return true
	}
	return slices.ContainsFunc(docRanges, func(r netip.Prefix) bool { return r.Contains(ip) })
}
