package main

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/contract"
	"github.com/mikeyb20/bms-bridge/internal/testutil"
	"github.com/mikeyb20/bms-bridge/internal/testutil/modbussim"
)

// M-05 done-when, in-process: the real demo ahu-1 map, pointed at a local
// Modbus sim instead of faultbox, shows sat with quality good and the sim's
// value at /status/devices/site-001%2Fahu-1, and every response validates
// against contracts/bridge-status.openapi.yaml.
func TestRunServesLiveStatus(t *testing.T) {
	sim := modbussim.Start(t, 2)
	sim.SetFloat32(100, 13.25)

	raw, err := os.ReadFile("../../configs/demo/ahu-1.yaml")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	yaml := strings.Replace(string(raw), "faultbox:1502", sim.Addr, 1)
	if yaml == string(raw) {
		t.Fatal("demo ahu-1 no longer points at faultbox:1502; update this test")
	}
	if err := os.WriteFile(filepath.Join(dir, "ahu-1.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}

	addr := testutil.FreeAddr(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	var logs testutil.SyncBuffer
	go func() { done <- run(ctx, []string{"run", "--listen", addr, "--config", dir}, &logs, &logs) }()
	defer func() {
		cancel()
		if code := <-done; code != 0 {
			t.Errorf("run exited %d; logs:\n%s", code, logs.String())
		}
	}()

	get := func(path string) (int, []byte) {
		resp, err := http.Get("http://" + addr + path)
		if err != nil {
			return 0, nil
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, b
	}

	// The demo map polls every 5 s with a jittered start, so allow 8 s.
	deadline := time.Now().Add(8 * time.Second)
	var body []byte
	for {
		code, b := get("/status/devices/site-001%2Fahu-1")
		if code == 200 && strings.Contains(string(b), `"id":"sat","value":13.25`) && strings.Contains(string(b), `"quality":"good"`) {
			body = b
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("sat never good; last %d %s\nlogs:\n%s", code, b, logs.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	check := func(sch *contract.Schema, b []byte) {
		t.Helper()
		v, err := sch.ValidateJSON(b)
		if err != nil || len(v) > 0 {
			t.Fatalf("contract violation %+v %v\n%s", v, err, b)
		}
	}
	check(contract.StatusAPI("/status/devices/{id}", "get", "200"), body)
	var dev struct {
		Points []struct {
			ID, Quality string
			Value       any
		}
	}
	_ = json.Unmarshal(body, &dev)
	sat := dev.Points[0]
	if sat.ID != "sat" || sat.Quality != "good" || sat.Value != 13.25 {
		t.Fatalf("sat %+v", sat)
	}

	code, b := get("/status")
	if code != 200 {
		t.Fatal(code)
	}
	check(contract.StatusAPI("/status", "get", "200"), b)

	code, b = get("/healthz")
	if code != 200 {
		t.Fatal(code)
	}
	check(contract.StatusAPI("/healthz", "get", "200"), b)

	code, b = get("/metrics")
	if code != 200 || strings.Contains(string(b), "point=") || !strings.Contains(string(b), `bridge_device_link_up{site="site-001",device="ahu-1"} 1`) {
		t.Fatalf("metrics %d\n%s", code, b)
	}
	if sim.Writes() != 0 {
		t.Fatalf("%d writes reached the sim", sim.Writes())
	}
}
