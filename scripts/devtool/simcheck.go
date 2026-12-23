package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Hosts that demo files, fixtures and tests may name. The first group are the
// eval lab's simulators, the second is this machine, the third are fixture
// names that the config tests only parse and never dial.
var simHosts = map[string]bool{
	"faultbox": true, "ahu-sim": true, "elevator-sim": true,
	"localhost": true, "127.0.0.1": true,
	"gw": true, "gw-b": true, "gw-9": true,
}

var (
	// address: "host:port" in a device map, on any port.
	mapAddress = regexp.MustCompile(`(?m)^[^#\n]*\baddress:\s*["']?([A-Za-z0-9][A-Za-z0-9.-]*):\d+`)
	// host:port anywhere, on the ports building protocols and the lab use:
	// Modbus TCP and TLS, the lab's faultbox, BACnet/IP.
	fieldPort = regexp.MustCompile(`([A-Za-z0-9][A-Za-z0-9.-]*):(?:502|802|1502|1503|47808)\b`)
)

// simCheck fails when anything the tests or the demo load names a host that
// isn't a simulator, so no check can ever reach a real controller.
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
	return strings.HasPrefix(file, "configs/") || isTest(file) ||
		strings.HasPrefix(filepath.Base(file), "docker-compose") || strings.HasPrefix(file, "scripts/")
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
	return bad
}
