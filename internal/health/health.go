// Package health holds the /healthz handler and the healthcheck client that
// both binaries share.
//
// The runtime images are distroless (no shell, no curl), so a compose
// healthcheck cannot run `curl /healthz`. Instead each binary has a
// `healthcheck` subcommand that calls its own /healthz and exits 0 or 1.
package health

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

// Status values for GET /healthz. "degraded" still answers 200 so compose
// does not restart-loop a bridge whose notify path is failing (design/15).
const (
	StatusOK       = "ok"
	StatusDegraded = "degraded"
)

// Report is the /healthz body.
type Report struct {
	Component string   `json:"component"`
	Status    string   `json:"status"`
	Version   string   `json:"version"`
	Reasons   []string `json:"reasons,omitempty"`
}

// Handler serves GET /healthz. report is called on every request so callers
// can return live state; at M-02 it is constant.
func Handler(report func() Report) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(report())
	})
}

// Check calls url and returns nil only on HTTP 200. Both "ok" and "degraded"
// count as healthy for the container: degraded is surfaced elsewhere.
func Check(ctx context.Context, url string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthz: HTTP %d", resp.StatusCode)
	}
	return nil
}

// LocalURL turns a listen address such as ":8080" or "0.0.0.0:8080" into the
// loopback /healthz URL the healthcheck subcommand calls.
func LocalURL(listen string) string {
	host, port := splitHostPort(listen)
	if host == "" || host == "0.0.0.0" || host == "::" || host == "[::]" {
		host = "127.0.0.1"
	}
	return "http://" + host + ":" + port + "/healthz"
}

func splitHostPort(addr string) (string, string) {
	for i := len(addr) - 1; i >= 0; i-- {
		if addr[i] == ':' {
			return addr[:i], addr[i+1:]
		}
	}
	return addr, "8080"
}
