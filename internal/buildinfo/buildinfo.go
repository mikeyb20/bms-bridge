// Package buildinfo holds values stamped into the binaries at build time.
package buildinfo

// Version is set with -ldflags "-X github.com/mikeyb20/bms-bridge/internal/buildinfo.Version=...".
// It is "dev" for local builds.
var Version = "dev"
