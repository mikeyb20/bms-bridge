package config

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mikeyb20/bms-bridge/internal/driver"
	_ "github.com/mikeyb20/bms-bridge/internal/driver/modbus"
)

func TestLoadGood(t *testing.T) {
	cfg, err := Load("testdata/good")
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Devices) != 4 {
		t.Fatalf("%d devices", len(cfg.Devices))
	}
	if !strings.HasPrefix(cfg.Hash, "sha256:") || len(cfg.Hash) != 7+64 {
		t.Fatalf("hash %q", cfg.Hash)
	}
	// ahu-3 and ahu-4 share endpoint gw-b; ahu-1 and elevator-1 have their own.
	var shared *Endpoint
	for _, ep := range cfg.Endpoints {
		if ep.Config.ID == "gw-b" {
			shared = ep
		}
	}
	if len(cfg.Endpoints) != 3 || shared == nil || len(shared.Devices) != 2 {
		t.Fatalf("endpoints: %+v", cfg.Endpoints)
	}
	if shared.Devices[0].Endpoint != shared || shared.Devices[1].Endpoint != shared {
		t.Fatal("devices on one endpoint must share the same *Endpoint")
	}

	byKey := map[string]*Device{}
	for _, d := range cfg.Devices {
		byKey[d.Key()] = d
	}
	ahu := byKey["site-001/ahu-1"]
	if ahu == nil || ahu.UnitID != 2 || ahu.Encoding != (Encoding{"big", "big"}) || ahu.Timezone.String() != "America/Toronto" {
		t.Fatalf("ahu-1: %+v", ahu)
	}
	var dp *Point
	for _, p := range ahu.Points {
		if p.ID == "filter_dp" {
			dp = p
		}
	}
	if dp == nil || dp.Table != driver.Input || dp.Address != 110 || dp.Type != "int16" || dp.Scale != 0.1 || dp.Width() != 1 {
		t.Fatalf("filter_dp: %+v", dp)
	}
	elev := byKey["site-001/elevator-1"]
	if elev.Encoding.WordOrder != "little" || elev.Poll.Interval != 2*time.Second {
		t.Fatalf("elevator-1: %+v", elev)
	}

	a3 := byKey["site-001/ahu-3"]
	var mode, hours *Point
	for _, p := range a3.Points {
		switch p.ID {
		case "mode":
			mode = p
		case "run_hours":
			hours = p
		}
	}
	if mode.States[1] != "on" {
		t.Fatalf("unquoted state keys: %+v", mode.States)
	}
	if hours.Group != "counters" || hours.Interval != time.Minute || hours.Width() != 2 {
		t.Fatalf("group override: %+v", hours)
	}
	al := a3.Alarms[0]
	if al.Kind != "threshold" || !al.WorkOrder || !al.Shelvable || al.Raw["op"] != ">" {
		t.Fatalf("alarm: %+v", al)
	}
}

// AC-06 and AC-40 (bridge side): each broken directory fails, and the error
// names the file and the field.
func TestLoadBadNamesFileAndField(t *testing.T) {
	cases := map[string]struct{ file, field, msg string }{
		"bad-address":        {"ahu-9.yaml", "/points/0/source/address", "runs past 65535"},
		"bad-rule-point":     {"ahu-9.yaml", "/alarms/0/points/status", `unknown point "fan_sts"`},
		"bad-shared-address": {"ahu-2.yaml", "/device/endpoint/id", "must share one endpoint id"},
		"bad-schema":         {"ahu-9.yaml", "/points/0/source/table", ""},
		"bad-reserved":       {"ahu-9.yaml", "/alarms/0/id", "is reserved"},
		"bad-tablemix":       {"ahu-9.yaml", "/points/0/source/type", "must be bool"},
		"bad-rawspan":        {"ahu-9.yaml", "/points/0", "must not also set scale or offset"},
	}
	for dir, want := range cases {
		t.Run(dir, func(t *testing.T) {
			_, err := Load(filepath.Join("testdata", dir))
			var errs Errors
			if !errors.As(err, &errs) || len(errs) == 0 {
				t.Fatalf("want config.Errors, got %v", err)
			}
			msg := err.Error()
			wantPrefix := filepath.Join("testdata", dir, want.file) + ": " + want.field
			if !strings.Contains(msg, wantPrefix) || !strings.Contains(msg, want.msg) {
				t.Fatalf("error %q\nwant it to contain %q and %q", msg, wantPrefix, want.msg)
			}
		})
	}
}

func TestLoadReportsEveryError(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"a.yaml", "b.yaml"} {
		src, _ := os.ReadFile("testdata/bad-schema/ahu-9.yaml")
		src = []byte(strings.ReplaceAll(string(src), "ahu-9", strings.TrimSuffix(name, ".yaml")))
		if err := os.WriteFile(filepath.Join(dir, name), src, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	_, err := Load(dir)
	var errs Errors
	if !errors.As(err, &errs) || len(errs) < 2 {
		t.Fatalf("want one error per file, got %v", err)
	}
}

func TestLoadDuplicateDeviceAndUnit(t *testing.T) {
	dir := t.TempDir()
	src, _ := os.ReadFile("testdata/good/ahu-3.yaml")
	os.WriteFile(filepath.Join(dir, "a.yaml"), src, 0o600)
	os.WriteFile(filepath.Join(dir, "b.yaml"), src, 0o600) // same device id
	_, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "also defined in") {
		t.Fatalf("duplicate device: %v", err)
	}
	dir2 := t.TempDir()
	os.WriteFile(filepath.Join(dir2, "a.yaml"), src, 0o600)
	os.WriteFile(filepath.Join(dir2, "b.yaml"), []byte(strings.ReplaceAll(string(src), "id: ahu-3", "id: ahu-5")), 0o600)
	_, err = Load(dir2)
	if err == nil || !strings.Contains(err.Error(), "/device/unit_id") {
		t.Fatalf("duplicate unit on an endpoint: %v", err)
	}
}

func TestLoadEmptyOrMissingDir(t *testing.T) {
	if _, err := Load(t.TempDir()); err == nil {
		t.Fatal("empty dir accepted")
	}
	if _, err := Load(filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("missing dir accepted")
	}
}

// Config must never dial: it is used by `bridge validate`, which promises
// no network (AC-40). Checked structurally: the package does not import net.
func TestConfigDoesNotImportNet(t *testing.T) {
	files, _ := filepath.Glob("*.go")
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		src, _ := os.ReadFile(f)
		if strings.Contains(string(src), "\t\"net\"\n") || strings.Contains(string(src), "\"net/") {
			t.Fatalf("%s imports net", f)
		}
	}
}
