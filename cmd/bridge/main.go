// Command bridge reads building equipment over Modbus TCP, maps registers to
// named points, raises alarms and sends them to a CMMS as webhooks.
//
//	bridge run         [--config DIR] [--settings FILE] [--listen ADDR]
//	bridge validate    [--config DIR] [DIR]
//	bridge healthcheck [--listen ADDR]
//	bridge version
//
// Flags fall back to BRIDGE_CONFIG, BRIDGE_SETTINGS and BRIDGE_LISTEN.
// Secrets and identity (BRIDGE_ID, BRIDGE_WEBHOOK_URL, BRIDGE_WEBHOOK_SECRET,
// BRIDGE_API_TOKEN) come only from the environment.
//
// M-04: `run` loads and validates the config (exiting non-zero on any error,
// AC-06) then serves GET /healthz; polling arrives in M-05.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"

	"github.com/mikeyb20/bms-bridge/internal/buildinfo"
	configpkg "github.com/mikeyb20/bms-bridge/internal/config"
	_ "github.com/mikeyb20/bms-bridge/internal/driver/modbus" // registers modbus-tcp
	"github.com/mikeyb20/bms-bridge/internal/health"
	"github.com/mikeyb20/bms-bridge/internal/httpserver"
)

const (
	defaultConfig   = "/etc/bms-bridge/sites"
	defaultSettings = "/etc/bms-bridge/bridge.yaml"
	defaultListen   = ":8080"
)

type cfgErrors = configpkg.Errors

// errUsage makes main exit 2 (usage) instead of 1 (runtime failure).
var errUsage = errors.New("usage")

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	cmd := "run"
	if len(args) > 0 && args[0] != "" && args[0][0] != '-' {
		cmd, args = args[0], args[1:]
	}
	var err error
	switch cmd {
	case "run":
		err = cmdRun(ctx, args, stderr)
	case "validate":
		err = cmdValidate(args, stdout, stderr)
	case "healthcheck":
		err = cmdHealthcheck(ctx, args, stderr)
	case "version":
		fmt.Fprintln(stdout, "bridge", buildinfo.Version)
	default:
		fmt.Fprintf(stderr, "bridge: unknown command %q (want run, validate, healthcheck, version)\n", cmd)
		return 2
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage), errors.Is(err, flag.ErrHelp):
		return 2
	default:
		fmt.Fprintln(stderr, "bridge:", err)
		return 1
	}
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("bridge "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

func cmdRun(ctx context.Context, args []string, stderr io.Writer) error {
	fs := newFlags("run", stderr)
	config := fs.String("config", envOr("BRIDGE_CONFIG", defaultConfig), "directory of device-map YAML files")
	settings := fs.String("settings", envOr("BRIDGE_SETTINGS", defaultSettings), "optional bridge-wide settings file (contracts/bridge-config.schema.json)")
	listen := fs.String("listen", envOr("BRIDGE_LISTEN", defaultListen), "HTTP listen address")
	if err := fs.Parse(args); err != nil {
		return errUsage
	}

	log := slog.New(slog.NewJSONHandler(stderr, nil)).With("component", "bridge")
	log.Info("starting", "version", buildinfo.Version, "config", *config, "settings", *settings)

	cfg, _, err := loadAndPlan(*config)
	if err != nil {
		// AC-06: exit non-zero naming file and field. One log line per error
		// so each is greppable.
		var errs cfgErrors
		if errors.As(err, &errs) {
			for _, e := range errs {
				log.Error("config invalid", "error", e.Error())
			}
		}
		return fmt.Errorf("config %s: %w", *config, err)
	}
	log.Info("config loaded", "files", len(cfg.Files), "devices", len(cfg.Devices), "endpoints", len(cfg.Endpoints), "config_hash", cfg.Hash)

	mux := http.NewServeMux()
	mux.Handle("GET /healthz", health.Handler(func() health.Report {
		return health.Report{Component: "bridge", Status: health.StatusOK, Version: buildinfo.Version}
	}))
	return httpserver.Run(ctx, *listen, mux, log)
}

func cmdValidate(args []string, stdout, stderr io.Writer) error {
	fs := newFlags("validate", stderr)
	config := fs.String("config", envOr("BRIDGE_CONFIG", defaultConfig), "directory of device-map YAML files")
	if err := fs.Parse(args); err != nil {
		return errUsage
	}
	if fs.NArg() > 1 {
		return fmt.Errorf("%w: at most one config directory", errUsage)
	}
	if fs.NArg() == 1 {
		*config = fs.Arg(0)
	}
	cfg, plans, err := loadAndPlan(*config)
	if err != nil {
		fmt.Fprintf(stdout, "INVALID %s\n%v\n", *config, err)
		return fmt.Errorf("%s is invalid", *config)
	}
	printPlan(stdout, cfg, plans)
	fmt.Fprintln(stdout, "\nOK")
	return nil
}

func cmdHealthcheck(ctx context.Context, args []string, stderr io.Writer) error {
	fs := newFlags("healthcheck", stderr)
	listen := fs.String("listen", envOr("BRIDGE_LISTEN", defaultListen), "listen address of the bridge to probe")
	if err := fs.Parse(args); err != nil {
		return errUsage
	}
	return health.Check(ctx, health.LocalURL(*listen))
}
