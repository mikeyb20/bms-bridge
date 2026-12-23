package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// atBase checks the merge base with main out into a temporary worktree and
// calls f with it, so a check can compare "before this change" with "after".
func (a *app) atBase(f func(base *app) error) (err error) {
	ref, err := a.baseRef()
	if err != nil {
		return err
	}
	sha, err := a.git("merge-base", ref, "HEAD")
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "dev-base-")
	if err != nil {
		return err
	}
	dir := filepath.Join(tmp, "tree")
	defer func() {
		_, rmErr := a.git("worktree", "remove", "--force", dir)
		err = errors.Join(err, rmErr, os.RemoveAll(tmp))
	}()
	if _, err := a.git("worktree", "add", "--quiet", "--detach", dir, sha); err != nil {
		return err
	}
	return f(&app{dir: dir, out: io.Discard, gh: a.gh})
}

// guardNames are the checks an item may waive in its fence, with a reason.
// A waiver always needs Michael's label to merge (see risk.go).
var guardNames = map[string]bool{"proof": true, "coverage": true, "ratchet": true}

// waived reports the reason this branch gives for skipping a guard, or "".
func (a *app) waived(guard string) (string, error) {
	b, err := a.branch()
	if err != nil {
		return "", err
	}
	id := branchID(b)
	if id == "" {
		return "", nil
	}
	data, err := os.ReadFile(filepath.Join(a.dir, ".fences", id))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil // fence-check reports the missing fence
	}
	if err != nil {
		return "", err
	}
	f, err := parseFence(string(data))
	if err != nil {
		return "", fmt.Errorf(".fences/%s: %w", id, err)
	}
	return f.waivers[guard], nil
}

// guards runs every check that compares this branch with main.
func (a *app) guards([]string) error {
	var errs []error
	for _, g := range []struct {
		name string
		run  func([]string) error
	}{
		{"fence-check", a.fenceCheck},
		{"sim-check", a.simCheck},
		{"ratchet", a.ratchet},
		{"proof-check", a.proofCheck},
		{"diff-coverage", a.diffCoverage},
	} {
		a.printf("== %s\n", g.name)
		if err := g.run(nil); err != nil {
			a.printf("FAIL %s: %v\n", g.name, err)
			errs = append(errs, errors.New(g.name))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("failed: %s", strings.ReplaceAll(errors.Join(errs...).Error(), "\n", ", "))
	}
	return nil
}

// ci is what the ci check runs, minus Docker and the evals.
func (a *app) ci([]string) error {
	return errors.Join(a.testFull(nil), a.guards(nil))
}
