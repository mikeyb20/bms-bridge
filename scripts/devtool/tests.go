package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"
)

// idRE accepts the IDs work is tracked by: W items, spec IDs and migrated
// expert-review rows.
var idRE = regexp.MustCompile(`^(W|AC|M|F|ER)-([A-Z]+-)?[0-9]+$`)

// outDir is the only place these commands write; it is git-ignored.
func (a *app) outDir() (string, error) {
	d := filepath.Join(a.dir, ".out")
	return d, os.MkdirAll(d, 0o755)
}

func (a *app) build([]string) error {
	out, err := a.outDir()
	if err != nil {
		return err
	}
	return a.stream(context.Background(), []string{"CGO_ENABLED=0"}, "go", "build", "-o", filepath.Join(out, "bin")+"/", "./cmd/...")
}

// stream runs a command, showing its output as it comes.
func (a *app) stream(ctx context.Context, env []string, name string, args ...string) error {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir = a.dir
	cmd.Env = append(os.Environ(), env...)
	cmd.Stdout, cmd.Stderr = a.out, a.out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%s %s: %w", name, strings.Join(args, " "), err)
	}
	return nil
}

func (a *app) testFast([]string) error {
	_, err := a.goTest("test-fast", "./...")
	return err
}

func (a *app) testFull([]string) error {
	unformatted, err := output(a.dir, "gofmt", "-l", ".")
	if err != nil {
		return err
	}
	if s := strings.TrimSpace(unformatted); s != "" {
		return fmt.Errorf("gofmt needed:\n%s", s)
	}
	if err := a.stream(context.Background(), nil, "go", "vet", "./..."); err != nil {
		return err
	}
	if err := a.build(nil); err != nil {
		return err
	}
	_, err = a.goTest("test", "-race", "./...")
	return err
}

// testSlow brings the demo stack up in its own compose project, so it can
// never remove the volumes of a demo you are running. Every Modbus endpoint in
// it is a simulator. The ports are fixed, so it fails if the demo is up.
func (a *app) testSlow([]string) (err error) {
	// Ctrl-C must still reach the teardown below: the services restart
	// themselves, so a stack left behind keeps its ports.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	compose := func(ctx context.Context, args ...string) error {
		return a.stream(ctx, nil, "docker", append([]string{"compose", "-p", "bms-bridge-test-slow"}, args...)...)
	}
	defer func() { err = errors.Join(err, compose(context.Background(), "down", "-v")) }()
	if err := compose(ctx, "up", "--build", "--wait", "--wait-timeout", "180"); err != nil {
		return errors.Join(err, compose(ctx, "logs", "--no-color", "--tail", "50"))
	}
	for _, url := range []string{"http://127.0.0.1:8080/healthz", "http://127.0.0.1:8081/healthz"} {
		if err := a.stream(ctx, nil, "curl", "-fsS", url); err != nil {
			return err
		}
	}
	return nil
}

// verify proves one item: the tests that carry its ID ran and passed. A test
// carries an ID by naming it without the dash: TestW012_BeltStalls, TestAC04….
func (a *app) verify(args []string) error {
	id, err := oneID(args)
	if err != nil {
		return err
	}
	if d, err := a.dirty(); err != nil {
		return err
	} else if d != "" {
		a.printf("WARN the tree is dirty, so this proves uncommitted code:\n%s\n", d)
	}
	if err := a.build(nil); err != nil {
		return err
	}
	ran, err := a.goTest("verify-"+id, "-run", testPattern(id), "./...")
	if err != nil {
		return err
	}
	if len(ran.passed)+len(ran.skipped) == 0 {
		return fmt.Errorf("no test carries %s: name one Test%s_… (zero tests is a failure, not a pass)", id, idTag(id))
	}
	if len(ran.skipped) > 0 {
		return fmt.Errorf("skipped, so not proven:\n  %s", strings.Join(ran.skipped, "\n  "))
	}
	for _, t := range ran.passed {
		a.printf("  pass %s\n", t)
	}
	return a.testFast(nil)
}

func idTag(id string) string { return strings.ReplaceAll(id, "-", "") }

// testPattern matches the ID as a whole word, right after Test or Fuzz or after
// an underscore, so W-01 never picks up W-012's tests, nor F-13 NF-13's.
func testPattern(id string) string {
	return `(^Test|^Fuzz|_)` + idTag(id) + `([^0-9]|$)`
}

// testRun is what a `go test` run did, by top-level test ("pkg.TestName").
// skipped also lists subtests, because a test whose cases all skipped "passes".
type testRun struct {
	passed, failed, skipped []string
	buildFailed             bool // a package didn't compile, so its tests never ran
	crashed                 bool // a test binary died, so its later tests never ran
}

type testEvent struct {
	Action, Package, ImportPath, Test, Output string
}

// goTest runs `go test -json`, keeps the full event log in .out/<name>.jsonl
// and prints only failures and a one-line summary.
func (a *app) goTest(name string, args ...string) (testRun, error) {
	out, err := a.outDir()
	if err != nil {
		return testRun{}, err
	}
	report := filepath.Join(out, name+".jsonl")
	f, err := os.Create(report)
	if err != nil {
		return testRun{}, err
	}
	defer f.Close()

	start := time.Now()
	cmd := exec.Command("go", append([]string{"test", "-json", "-count=1"}, args...)...)
	cmd.Dir = a.dir
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return testRun{}, err
	}
	cmd.Stderr = a.out
	if err := cmd.Start(); err != nil {
		return testRun{}, err
	}
	run, failures, readErr := readEvents(io.TeeReader(stdout, f))
	waitErr := cmd.Wait()
	a.printf("%s", failures)
	a.printf("%s: %d passed, %d failed, %d skipped in %.1f s (report %s)\n", name,
		len(run.passed), len(run.failed), len(run.skipped), time.Since(start).Seconds(), report)
	if readErr != nil {
		return run, readErr
	}
	if waitErr != nil {
		return run, fmt.Errorf("go test: %w", waitErr)
	}
	return run, nil
}

// readEvents sorts `go test -json` events into results and collects the output
// of everything that failed: tests, packages and builds.
func readEvents(r io.Reader) (testRun, string, error) {
	var run testRun
	var failures strings.Builder
	logs := map[string]*strings.Builder{}
	running := map[string][]string{} // tests started and not finished, by package
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 16<<20)
	for sc.Scan() {
		var e testEvent
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			fmt.Fprintln(&failures, sc.Text()) // not an event: a toolchain message
			continue
		}
		key := e.Package + e.ImportPath + "." + e.Test
		switch e.Action {
		case "run":
			running[e.Package] = append(running[e.Package], key)
		case "output", "build-output":
			if logs[key] == nil {
				logs[key] = &strings.Builder{}
			}
			logs[key].WriteString(e.Output)
			if e.Test == "" && (strings.Contains(e.Output, "[build failed]") || strings.Contains(e.Output, "[setup failed]")) {
				run.buildFailed = true
			}
			if strings.HasPrefix(e.Output, "panic: ") || strings.HasPrefix(e.Output, "fatal error: ") {
				run.crashed = true
			}
		case "pass", "skip", "fail", "build-fail":
			if e.Test != "" {
				running[e.Package] = slices.DeleteFunc(running[e.Package], func(k string) bool { return k == key })
			} else if e.Action == "fail" {
				// The test binary died (panic, os.Exit, timeout): the tests it
				// was running never report, and their output holds the reason.
				run.crashed = run.crashed || len(running[e.Package]) > 0
				for _, k := range running[e.Package] {
					if logs[k] != nil {
						failures.WriteString(logs[k].String())
					}
					run.failed = append(run.failed, k)
				}
				delete(running, e.Package)
			}
			if strings.HasSuffix(e.Action, "fail") && logs[key] != nil {
				failures.WriteString(logs[key].String())
			}
			delete(logs, key)
			if e.Test != "" && (e.Action == "skip" || !strings.Contains(e.Test, "/")) {
				run.add(e.Action, key)
			}
		}
	}
	return run, failures.String(), sc.Err()
}

func (r *testRun) add(action, test string) {
	switch action {
	case "pass":
		r.passed = append(r.passed, test)
	case "skip":
		r.skipped = append(r.skipped, test)
	case "fail":
		r.failed = append(r.failed, test)
	}
}
