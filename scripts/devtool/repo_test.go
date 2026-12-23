package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain keeps the git and CI settings of the machine running the tests out
// of the scratch repos, and stands in for tools that preflight only looks up.
func TestMain(m *testing.M) {
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GITHUB_HEAD_REF"} {
		os.Unsetenv(k)
	}
	bin, err := os.MkdirTemp("", "dev-tools-")
	if err != nil {
		panic(err)
	}
	for _, tool := range []string{"gh", "docker"} {
		if err := os.WriteFile(filepath.Join(bin, tool), nil, 0o755); err != nil {
			panic(err)
		}
	}
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_SYSTEM": os.DevNull,
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid",
		"PATH": os.Getenv("PATH") + string(os.PathListSeparator) + bin,
	} {
		os.Setenv(k, v)
	}
	code := m.Run()
	os.RemoveAll(bin)
	os.Exit(code)
}

// scratch is a throwaway clone of a throwaway origin, so the commands run
// against real git without touching this repo or the network.
type scratch struct {
	*app
	t   *testing.T
	log *strings.Builder
}

func newScratch(t *testing.T) scratch {
	t.Helper()
	t.Parallel() // each scratch repo is its own folder, and most of the time is git
	root := t.TempDir()
	origin, dir := filepath.Join(root, "origin.git"), filepath.Join(root, "clone")
	var log strings.Builder
	s := scratch{t: t, log: &log, app: &app{dir: root, out: &log, wtDir: filepath.Join(root, "wt")}}
	s.gh = func(...string) ([]byte, error) { return nil, errors.New("this test expects no GitHub call") }
	s.must("init", "--quiet", "--bare", "-b", "main", origin)
	s.must("init", "--quiet", "-b", "main", dir)
	s.dir = dir
	s.must("config", "url."+origin+".insteadOf", "https://github.com/o/r")
	s.must("remote", "add", "origin", "https://github.com/o/r")
	s.commit("first", map[string]string{
		"go.mod":  "module example.invalid/r\n\ngo 1.26\n",
		"a/a.go":  "package a\n\nfunc One() int { return 1 }\n",
		"NEXT.md": "| W-012 | Belt stalls after reload, sometimes | S |\n",
	})
	s.must("push", "--quiet", "-u", "origin", "main")
	return s
}

func (s scratch) must(args ...string) string {
	s.t.Helper()
	out, err := s.git(args...)
	if err != nil {
		s.t.Fatal(err)
	}
	return out
}

func (s scratch) write(files map[string]string) {
	s.t.Helper()
	for name, body := range files {
		p := filepath.Join(s.dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			s.t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			s.t.Fatal(err)
		}
	}
}

func (s scratch) commit(msg string, files map[string]string) string {
	s.t.Helper()
	s.write(files)
	s.must("add", "-A")
	s.must("commit", "--quiet", "-m", msg)
	return s.must("rev-parse", "HEAD")
}

// wantErr fails unless err mentions every part of want.
func wantErr(t *testing.T, err error, want ...string) {
	t.Helper()
	if err == nil {
		t.Fatalf("got no error, want one about %q", want)
	}
	for _, w := range want {
		if !strings.Contains(err.Error(), w) {
			t.Fatalf("error %q does not mention %q", err, w)
		}
	}
}
