// Command cmms-mock is a small stand-in for a maintenance system (CMMS). It
// receives the bridge's alarm webhooks and heartbeats and keeps
// de-duplicated work orders in SQLite.
//
//	cmms-mock run         [--listen ADDR]
//	cmms-mock healthcheck [--listen ADDR]
//	cmms-mock version
//
// Settings come from the environment: CMMS_LISTEN, CMMS_DB,
// CMMS_WEBHOOK_SECRET, CMMS_HEARTBEAT_TIMEOUT.
//
// M-06: work orders, both dedup layers, the event-only log and stats.
// Heartbeats arrive in M-15, recurrence and PM context in M-18.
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

	"github.com/mikeyb20/bms-bridge/cmms/api"
	"github.com/mikeyb20/bms-bridge/cmms/store"
	"github.com/mikeyb20/bms-bridge/internal/buildinfo"
	"github.com/mikeyb20/bms-bridge/internal/clock"
	"github.com/mikeyb20/bms-bridge/internal/health"
	"github.com/mikeyb20/bms-bridge/internal/httpserver"
)

const (
	defaultListen = ":8080"
	defaultDB     = "/data/cmms.db"
)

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
	case "healthcheck":
		err = cmdHealthcheck(ctx, args, stderr)
	case "version":
		fmt.Fprintln(stdout, "cmms-mock", buildinfo.Version)
	default:
		fmt.Fprintf(stderr, "cmms-mock: unknown command %q (want run, healthcheck, version)\n", cmd)
		return 2
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage), errors.Is(err, flag.ErrHelp):
		return 2
	default:
		fmt.Fprintln(stderr, "cmms-mock:", err)
		return 1
	}
}

func listenFlag(name string, stderr io.Writer) (*flag.FlagSet, *string) {
	fs := flag.NewFlagSet("cmms-mock "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	def := defaultListen
	if v := os.Getenv("CMMS_LISTEN"); v != "" {
		def = v
	}
	return fs, fs.String("listen", def, "HTTP listen address")
}

func cmdRun(ctx context.Context, args []string, stderr io.Writer) error {
	fs, listen := listenFlag("run", stderr)
	if err := fs.Parse(args); err != nil {
		return errUsage
	}
	log := slog.New(slog.NewJSONHandler(stderr, nil)).With("component", "cmms-mock")
	secret := os.Getenv("CMMS_WEBHOOK_SECRET")
	if secret == "" {
		// Fail closed: without a secret every webhook would be unverifiable.
		return errors.New("CMMS_WEBHOOK_SECRET is not set")
	}
	dbPath := os.Getenv("CMMS_DB")
	if dbPath == "" {
		dbPath = defaultDB
	}
	log.Info("starting", "version", buildinfo.Version, "db", dbPath)

	clk := clock.System{}
	st, err := store.OpenSQLite(dbPath, clk)
	if err != nil {
		return fmt.Errorf("open %s: %w", dbPath, err)
	}
	defer st.Close()

	mux := http.NewServeMux()
	(&api.Server{Store: st, Secret: []byte(secret), Clock: clk, Log: log}).Routes(mux)
	mux.Handle("GET /healthz", health.Handler(func() health.Report {
		return health.Report{Component: "cmms-mock", Status: health.StatusOK, Version: buildinfo.Version}
	}))
	return httpserver.Run(ctx, *listen, mux, log)
}

func cmdHealthcheck(ctx context.Context, args []string, stderr io.Writer) error {
	fs, listen := listenFlag("healthcheck", stderr)
	if err := fs.Parse(args); err != nil {
		return errUsage
	}
	return health.Check(ctx, health.LocalURL(*listen))
}
