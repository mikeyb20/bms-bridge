package main

import (
	"bytes"
	"context"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/testutil"
)

// Starts the binary's run command in-process, then checks that its own
// healthcheck subcommand passes while it runs and fails after it stops.
func TestRunAndHealthcheck(t *testing.T) {
	addr := testutil.FreeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	var logs testutil.SyncBuffer
	go func() {
		done <- run(ctx, []string{"run", "--listen", addr, "--config", "../../configs/demo"}, &logs, &logs)
	}()

	deadline := time.Now().Add(5 * time.Second)
	for run(context.Background(), []string{"healthcheck", "--listen", addr}, &logs, &logs) != 0 {
		if time.Now().After(deadline) {
			t.Fatalf("healthcheck never passed; logs:\n%s", logs.String())
		}
		time.Sleep(20 * time.Millisecond)
	}

	cancel()
	if code := <-done; code != 0 {
		t.Fatalf("run exited %d; logs:\n%s", code, logs.String())
	}
	if code := run(context.Background(), []string{"healthcheck", "--listen", addr}, &logs, &logs); code == 0 {
		t.Fatal("healthcheck passed with nothing listening")
	}
}

func TestUnknownCommandIsUsageError(t *testing.T) {
	var out bytes.Buffer
	if code := run(context.Background(), []string{"bogus"}, &out, &out); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
}

// AC-40 (bridge side) and M-04 done-when: the demo files pass and print a
// plan naming each endpoint; each broken fixture fails.
func TestValidate(t *testing.T) {
	var out bytes.Buffer
	if code := run(context.Background(), []string{"validate", "--config", "../../configs/demo"}, &out, &out); code != 0 {
		t.Fatalf("demo: exit %d\n%s", code, out.String())
	}
	for _, want := range []string{"endpoint site-001/ahu-1", "endpoint site-001/elevator-1", "requests per poll", "largest request", "OK"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("demo output lacks %q:\n%s", want, out.String())
		}
	}
	// Positional form gives the same result.
	if code := run(context.Background(), []string{"validate", "../../configs/demo"}, &out, &out); code != 0 {
		t.Fatalf("positional: exit %d", code)
	}
	for _, bad := range []string{"bad-address", "bad-rule-point", "bad-shared-address", "bad-schema", "bad-reserved", "bad-tablemix", "bad-rawspan"} {
		out.Reset()
		dir := filepath.Join("../../internal/config/testdata", bad)
		if code := run(context.Background(), []string{"validate", "--config", dir}, &out, &out); code != 1 {
			t.Fatalf("%s: exit %d, want 1\n%s", bad, code, out.String())
		}
		if !strings.Contains(out.String(), dir+"/") || !strings.Contains(out.String(), ": /") {
			t.Fatalf("%s: output does not name file and field:\n%s", bad, out.String())
		}
	}
	if code := run(context.Background(), []string{"validate", t.TempDir()}, &out, &out); code != 1 {
		t.Fatalf("empty dir: exit %d", code)
	}
	if code := run(context.Background(), []string{"validate", "a", "b"}, &out, &out); code != 2 {
		t.Fatalf("two dirs: exit %d, want 2", code)
	}
}

// AC-40: validate opens no connections. A listener stands where the config
// points; it must see no connection attempt.
func TestValidateOpensNoSockets(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var accepted atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepted.Add(1)
			c.Close()
		}
	}()
	src, err := os.ReadFile("../../configs/demo/ahu-1.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	cfg := strings.Replace(string(src), "faultbox:1502", ln.Addr().String(), 1)
	if err := os.WriteFile(filepath.Join(dir, "ahu-1.yaml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := run(context.Background(), []string{"validate", dir}, &out, &out); code != 0 {
		t.Fatalf("exit %d\n%s", code, out.String())
	}
	time.Sleep(100 * time.Millisecond)
	if n := accepted.Load(); n != 0 {
		t.Fatalf("validate opened %d connections", n)
	}
}

// AC-06: a site file that fails the schema stops the bridge at start-up,
// naming file and field.
func TestRunRejectsInvalidConfig(t *testing.T) {
	var logs testutil.SyncBuffer
	dir := "../../internal/config/testdata/bad-schema"
	code := run(context.Background(), []string{"run", "--listen", testutil.FreeAddr(t), "--config", dir}, &logs, &logs)
	if code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(logs.String(), "ahu-9.yaml: /points/0/source/table") {
		t.Fatalf("logs do not name file and field:\n%s", logs.String())
	}
}
