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
// M-02 scaffold: `run` serves GET /healthz only; the API arrives in M-06.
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
	"github.com/mikeyb20/bms-bridge/internal/health"
	"github.com/mikeyb20/bms-bridge/internal/httpserver"
)

const defaultListen = ":8080"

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
	log.Info("starting", "version", buildinfo.Version)

	mux := http.NewServeMux()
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
