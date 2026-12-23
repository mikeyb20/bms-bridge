package main

import (
	"bytes"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strings"
)

func repoRoot(dir string) (string, error) {
	out, err := output(dir, "git", "rev-parse", "--show-toplevel")
	return strings.TrimSpace(out), err
}

// output runs a command and returns its stdout. The error carries stderr, so
// callers never have to guess why git refused.
func output(dir, name string, args ...string) (string, error) {
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return stdout.String(), fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return stdout.String(), nil
}

func (a *app) git(args ...string) (string, error) {
	out, err := output(a.dir, "git", args...)
	return strings.TrimRight(out, "\n"), err
}

// ghAPI calls GitHub through the gh CLI, which already holds the credentials.
func ghAPI(dir string) func(args ...string) ([]byte, error) {
	return func(args ...string) ([]byte, error) {
		out, err := output(dir, "gh", append([]string{"api"}, args...)...)
		return []byte(out), err
	}
}

// baseRef is the main branch a change is compared with: the remote's copy when
// there is one, because a local main can be stale.
func (a *app) baseRef() (string, error) {
	for _, ref := range []string{"origin/main", "main"} {
		if _, err := a.git("rev-parse", "--verify", "--quiet", ref+"^{commit}"); err == nil {
			return ref, nil
		}
	}
	return "", errors.New("neither origin/main nor main exists here")
}

// changedFiles lists files changed between the merge base with main and HEAD.
// Renames count as a delete plus an add, so moving a file can't hide its old path.
func (a *app) changedFiles() ([]string, error) {
	base, err := a.baseRef()
	if err != nil {
		return nil, err
	}
	out, err := output(a.dir, "git", "diff", "--name-only", "--no-renames", "-z", base+"...HEAD")
	if err != nil {
		return nil, err
	}
	return splitNUL(out), nil
}

// uncommittedFiles lists staged, unstaged and untracked files.
func (a *app) uncommittedFiles() ([]string, error) {
	tracked, err := output(a.dir, "git", "diff", "--name-only", "--no-renames", "-z", "HEAD")
	if err != nil {
		return nil, err
	}
	untracked, err := output(a.dir, "git", "ls-files", "--others", "--exclude-standard", "-z")
	return append(splitNUL(tracked), splitNUL(untracked)...), err
}

func splitNUL(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == 0 })
}

func (a *app) dirty() (string, error) { return a.git("status", "--porcelain") }

var slugRE = regexp.MustCompile(`github\.com[:/]([^/]+/[^/]+?)(\.git)?/?$`)

// slug is "owner/repo", read from the origin remote.
func (a *app) slug() (string, error) {
	url, err := a.git("config", "--get", "remote.origin.url")
	if err != nil {
		return "", err
	}
	m := slugRE.FindStringSubmatch(url)
	if m == nil {
		return "", fmt.Errorf("origin %q is not a GitHub repository", url)
	}
	return m[1], nil
}
