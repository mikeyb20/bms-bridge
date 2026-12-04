package main

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/testutil"
)

// Starts the binary's run command in-process, then checks that its own
// healthcheck subcommand passes while it runs and fails after it stops.
func TestRunAndHealthcheck(t *testing.T) {
	t.Setenv("CMMS_WEBHOOK_SECRET", "test")
	t.Setenv("CMMS_DB", t.TempDir()+"/cmms.db")
	addr := testutil.FreeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	var logs testutil.SyncBuffer
	go func() { done <- run(ctx, []string{"run", "--listen", addr}, &logs, &logs) }()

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

func TestRunRefusesWithoutSecret(t *testing.T) {
	t.Setenv("CMMS_WEBHOOK_SECRET", "")
	t.Setenv("CMMS_DB", t.TempDir()+"/cmms.db")
	var out bytes.Buffer
	if code := run(context.Background(), []string{"run", "--listen", testutil.FreeAddr(t)}, &out, &out); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
}
