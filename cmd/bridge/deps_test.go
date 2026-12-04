package main

import (
	"os/exec"
	"strings"
	"testing"
)

// ADR 0002: the reference Modbus library is a test-only peer. It must never
// be linked into a shipped binary, because it contains write function codes.
func TestShippedBinariesExcludeTestOnlyDeps(t *testing.T) {
	gobin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool not on PATH")
	}
	out, err := exec.Command(gobin, "list", "-deps", "github.com/mikeyb20/bms-bridge/cmd/...").CombinedOutput()
	if err != nil {
		t.Fatalf("go list: %v\n%s", err, out)
	}
	for _, banned := range []string{"github.com/simonvetter/modbus", "github.com/goburrow/serial"} {
		if strings.Contains(string(out), banned) {
			t.Fatalf("%s is linked into a binary", banned)
		}
	}
}
