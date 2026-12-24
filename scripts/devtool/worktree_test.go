package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// prs makes GitHub answer with one closed PR whose head is sha.
func (s scratch) prs(sha string, merged bool) {
	at := "null"
	if merged {
		at = `"2026-01-01T00:00:00Z"`
	}
	s.gh = func(...string) ([]byte, error) {
		return fmt.Appendf(nil, `[{"number":7,"merged_at":%s,"head":{"sha":%q}}]`, at, sha), nil
	}
}

func TestWorktreeLifecycle(t *testing.T) {
	s := newScratch(t)
	if err := s.wtNew([]string{"W-012"}); err != nil {
		t.Fatal(err)
	}
	const branch = "w-012-belt-stalls-after-reload"
	dir := filepath.Join(os.Getenv("DEV_WT_ROOT"), branch)
	wantErr(t, s.wtNew([]string{"W-012", "other"}), "already has a worktree")

	inside := scratch{t: t, log: s.log, app: &app{dir: dir, out: s.out}}
	tip := inside.commit("work", map[string]string{"a/b.go": "package a\n"})

	s.gh = func(...string) ([]byte, error) { return []byte(`[]`), nil }
	wantErr(t, s.wtDone([]string{"W-012"}), "not merged", "no merged pull request")
	s.prs(tip, false) // closed without merging
	wantErr(t, s.wtDone([]string{"W-012"}), "no merged pull request")
	s.prs(s.must("rev-parse", "main"), true) // merged, then more was committed
	wantErr(t, s.wtDone([]string{"W-012"}), "didn't merge")

	s.prs(tip, true)
	inside.write(map[string]string{"scratch.txt": "not committed"})
	wantErr(t, s.wtDone([]string{"W-012"}), "worktree remove")
	if err := s.wtPrune(nil); err != nil || !strings.Contains(s.log.String(), "uncommitted files") {
		t.Fatalf("prune of a dirty worktree: %v\n%s", err, s.log)
	}
	if err := os.Remove(filepath.Join(dir, "scratch.txt")); err != nil {
		t.Fatal(err)
	}
	// Run from inside the worktree it removes: the branch must go too.
	inside.gh = s.gh
	if err := inside.wtDone([]string{"W-012"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("worktree still there: %v", err)
	}
	if out := s.must("branch", "--list", branch); out != "" {
		t.Errorf("branch still there: %s", out)
	}
}

// A brand-new worktree has nothing that main lacks, but it isn't finished work.
func TestPruneKeepsAFreshWorktree(t *testing.T) {
	s := newScratch(t)
	if err := s.wtNew([]string{"W-013", "new thing"}); err != nil {
		t.Fatal(err)
	}
	s.gh = func(...string) ([]byte, error) { return []byte(`[]`), nil }
	if err := s.wtPrune(nil); err != nil {
		t.Fatal(err)
	}
	if wt, err := s.findWorktree("W-013"); err != nil || wt == nil {
		t.Fatalf("fresh worktree was removed (%v)", err)
	}
}

func TestPruneRemovesAMergedWorktree(t *testing.T) {
	s := newScratch(t)
	if err := s.wtNew([]string{"W-014"}); err != nil {
		t.Fatal(err)
	}
	s.prs(s.must("rev-parse", "w-014"), true)
	if err := s.wtPrune(nil); err != nil {
		t.Fatal(err)
	}
	if wt, err := s.findWorktree("W-014"); err != nil || wt != nil {
		t.Fatalf("merged worktree still there (%v)", err)
	}
}

func TestPreflight(t *testing.T) {
	s := newScratch(t)
	bin := t.TempDir() // preflight only looks tools up, so empty stand-ins do
	for _, tool := range []string{"gh", "docker"} {
		if err := os.WriteFile(filepath.Join(bin, tool), nil, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := s.preflight(nil); err != nil {
		t.Fatal(err)
	}
	s.write(map[string]string{"new.txt": "x"})
	wantErr(t, s.preflight(nil), "dirty", "new.txt")

	s.commit("ahead", nil)
	s.must("push", "--quiet", "origin", "main")
	s.must("reset", "--quiet", "--hard", "HEAD~1")
	wantErr(t, s.preflight(nil), "1 commits behind")
}
