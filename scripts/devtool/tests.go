package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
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
	return a.stream([]string{"CGO_ENABLED=0"}, "go", "build", "-o", filepath.Join(out, "bin")+"/", "./cmd/...")
}

// stream runs a command, showing its output as it comes.
func (a *app) stream(env []string, name string, args ...string) error {
	cmd := exec.Command(name, args...)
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
	if err := a.stream(nil, "go", "vet", "./..."); err != nil {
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
	compose := func(args ...string) error {
		return a.stream(nil, "docker", append([]string{"compose", "-p", "bms-bridge-test-slow"}, args...)...)
	}
	defer func() { err = errors.Join(err, compose("down", "-v")) }()
	if err := compose("up", "--build", "--wait", "--wait-timeout", "180"); err != nil {
		return errors.Join(err, compose("logs", "--no-color", "--tail", "50"))
	}
	for _, url := range []string{"http://127.0.0.1:8080/healthz", "http://127.0.0.1:8081/healthz"} {
		if err := a.stream(nil, "curl", "-fsS", url); err != nil {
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
	if len(ran.passed) == 0 {
		return fmt.Errorf("no test for %s passed: name one Test%s_… (zero tests is a failure, not a pass)", id, idTag(id))
	}
	for _, t := range ran.passed {
		a.printf("  pass %s\n", t)
	}
	return a.testFast(nil)
}

func idTag(id string) string { return strings.ReplaceAll(id, "-", "") }

// testPattern matches the ID followed by a non-digit, so W-01 never picks up
// the tests of W-012.
func testPattern(id string) string { return idTag(id) + `([^0-9]|$)` }

// testRun is what a `go test` run did, by top-level test ("pkg.TestName").
type testRun struct{ passed, failed, skipped []string }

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
		case "output", "build-output":
			if logs[key] == nil {
				logs[key] = &strings.Builder{}
			}
			logs[key].WriteString(e.Output)
		case "pass", "skip", "fail", "build-fail":
			if strings.HasSuffix(e.Action, "fail") && logs[key] != nil {
				failures.WriteString(logs[key].String())
			}
			delete(logs, key)
			if e.Test != "" && !strings.Contains(e.Test, "/") {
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
