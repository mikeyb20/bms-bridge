// Command devtool implements the workflow commands behind scripts/dev:
// preflight, build, the test tiers, verify, the guards, the merge gate and the
// worktree commands. docs/learn/dev-workflow.md explains why each one exists.
//
// It never connects to equipment: the only network it uses is GitHub, and the
// only Modbus endpoints it starts are the simulators in docker-compose.yml.
package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// app is what every command needs. Tests build one around a scratch repo.
type app struct {
	dir string    // repo root
	out io.Writer // what the user reads
	// gh calls the GitHub REST API (`gh api <args>`). Tests replace it.
	gh func(args ...string) ([]byte, error)
	// wtDir is where item worktrees go; empty means ~/code/.wt/<repo>.
	wtDir string
}

type command struct {
	name, args, help string
	run              func(a *app, args []string) error
}

func commands() []command {
	return []command{
		{"preflight", "", "Where am I, is the tree clean, is main current, are the tools here", (*app).preflight},
		{"build", "", "Static build of both binaries into .out/bin", (*app).build},
		{"test-fast", "", "Every unit test, no race detector (each change)", (*app).testFast},
		{"test", "", "gofmt, vet, static build, every test with the race detector", (*app).testFull},
		{"test-slow", "", "Demo stack against the simulators in Docker, then torn down", (*app).testSlow},
		{"verify", "<ID>", "Build, run the tests named after the ID (at least one), then test-fast", (*app).verify},
		{"fence-check", "[ID]", "Changed files must be inside .fences/<ID>", (*app).fenceCheck},
		{"guards", "", "Fence, simulators-only, ratchet, proof and diff coverage, against main", (*app).guards},
		{"ci", "", "test plus guards: what the ci check runs, minus Docker and the evals", (*app).ci},
		{"risk-tier", "<PR>", "The PR's tier by main's rules; fails if it still needs michael-ok", (*app).riskTier},
		{"merge", "<PR> [--rebase]", "The only way to merge: checks, tier and freshness first", (*app).merge},
		{"wt-new", "<ID> [name]", "New worktree and branch from fresh main", (*app).wtNew},
		{"wt-done", "<ID>", "Remove that worktree and its local branch once merged", (*app).wtDone},
		{"wt-prune", "", "List worktrees; remove clean ones whose PR is merged", (*app).wtPrune},
	}
}

func main() {
	dir, err := os.Getwd()
	if err == nil {
		dir, err = repoRoot(dir)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "dev:", err)
		os.Exit(1)
	}
	a := &app{dir: dir, out: os.Stdout, gh: ghAPI(dir), wtDir: os.Getenv("DEV_WT_ROOT")}
	os.Exit(a.dispatch(os.Args[1:]))
}

func (a *app) dispatch(args []string) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		a.usage()
		return 0
	}
	for _, c := range commands() {
		if c.name != args[0] {
			continue
		}
		if err := c.run(a, args[1:]); err != nil {
			a.printf("FAIL %s: %v\n", c.name, err)
			return 1
		}
		a.printf("ok   %s\n", c.name)
		return 0
	}
	a.printf("unknown command %q\n\n", args[0])
	a.usage()
	return 2
}

func (a *app) usage() {
	a.printf("usage: scripts/dev <command>\n\n")
	for _, c := range commands() {
		a.printf("  %-26s %s\n", strings.TrimSpace(c.name+" "+c.args), c.help)
	}
}

func (a *app) printf(format string, args ...any) { fmt.Fprintf(a.out, format, args...) }

// oneID returns the single ID argument a command requires.
func oneID(args []string) (string, error) {
	if len(args) < 1 {
		return "", errors.New("needs an ID, for example W-012")
	}
	id := strings.ToUpper(args[0])
	if !idRE.MatchString(id) {
		return "", fmt.Errorf("%q is not an ID (want W-012, AC-04, M-07 or ER-BB-1)", args[0])
	}
	return id, nil
}
