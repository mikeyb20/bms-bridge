package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

const maxWorktrees = 3

func (a *app) preflight([]string) error {
	var problems []string
	branch, err := a.branch()
	if err != nil {
		return err
	}
	head, err := a.git("log", "-1", "--format=%h %s")
	if err != nil {
		return err
	}
	slug, err := a.slug()
	if err != nil {
		return err
	}
	a.printf("repo     %s\nbranch   %s\nworktree %s\nHEAD     %s\n", slug, branch, a.dir, head)

	for _, tool := range []string{"go", "git", "gh"} {
		if _, err := exec.LookPath(tool); err != nil {
			problems = append(problems, tool+" is not on PATH")
		}
	}
	if _, err := exec.LookPath("docker"); err != nil {
		a.printf("WARN docker is not on PATH, so test-slow can't run\n")
	}
	if d, err := a.dirty(); err != nil {
		return err
	} else if d != "" {
		problems = append(problems, "the tree is dirty:\n"+d)
	}
	if _, err := a.git("fetch", "--quiet", "origin", "main"); err != nil {
		problems = append(problems, "can't fetch origin/main: "+err.Error())
	} else {
		// No local main (some clones) means nothing can be stale.
		if n, err := a.git("rev-list", "--count", "main..origin/main"); err == nil && n != "0" {
			problems = append(problems, "main is "+n+" commits behind origin/main: run git fetch origin main:main")
		}
		if n, err := a.git("rev-list", "--count", "HEAD..origin/main"); err == nil && n != "0" {
			a.printf("WARN this branch is %s commits behind origin/main\n", n)
		}
	}
	wts, err := a.worktrees()
	if err != nil {
		return err
	}
	if len(wts) > maxWorktrees {
		a.printf("WARN %d worktrees (more than %d): run scripts/dev wt-prune\n", len(wts), maxWorktrees)
	}
	if len(problems) > 0 {
		return errors.New(strings.Join(problems, "\n"))
	}
	return nil
}

type worktree struct{ path, branch string }

// worktrees lists every worktree of the repo; the first is the main checkout.
func (a *app) worktrees() ([]worktree, error) {
	out, err := a.git("worktree", "list", "--porcelain")
	if err != nil {
		return nil, err
	}
	var wts []worktree
	for _, line := range strings.Split(out, "\n") {
		if p, ok := strings.CutPrefix(line, "worktree "); ok {
			wts = append(wts, worktree{path: p})
		} else if b, ok := strings.CutPrefix(line, "branch refs/heads/"); ok && len(wts) > 0 {
			wts[len(wts)-1].branch = b
		}
	}
	return wts, nil
}

// wtRoot is ~/code/.wt/<repo>, unless $DEV_WT_ROOT says otherwise.
func (a *app) wtRoot() (string, error) {
	if a.wtDir != "" {
		return a.wtDir, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	slug, err := a.slug()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "code", ".wt", filepath.Base(slug)), nil
}

func (a *app) wtNew(args []string) error {
	id, err := oneID(args)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(id, "W-") {
		return fmt.Errorf("worktrees are for W items, not %s", id)
	}
	name := strings.Join(args[1:], "-")
	if name == "" {
		name = a.itemName(id)
	}
	branch := strings.ToLower(id)
	if s := slugify(name); s != "" {
		branch += "-" + s
	}
	if wt, err := a.findWorktree(id); err != nil {
		return err
	} else if wt != nil {
		return fmt.Errorf("%s already has a worktree at %s", id, wt.path)
	}
	root, err := a.wtRoot()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, branch)
	if _, err := os.Stat(dir); err == nil {
		return fmt.Errorf("%s already exists", dir)
	}
	if _, err := a.git("fetch", "--quiet", "origin", "main"); err != nil {
		return err
	}
	// git itself refuses if the branch already exists.
	if _, err := a.git("worktree", "add", "--quiet", "--no-track", "-b", branch, dir, "origin/main"); err != nil {
		return err
	}
	a.printf("worktree %s on branch %s\n", dir, branch)
	return nil
}

var notSlug = regexp.MustCompile(`[^a-z0-9]+`)

// slugify keeps the first four words of an item title.
func slugify(s string) string {
	words := strings.Split(strings.Trim(notSlug.ReplaceAllString(strings.ToLower(s), "-"), "-"), "-")
	return strings.Join(words[:min(4, len(words))], "-")
}

// itemName reads the item's title from its NEXT.md queue row.
func (a *app) itemName(id string) string {
	data, _ := os.ReadFile(filepath.Join(a.dir, "NEXT.md")) // no file: the ID alone names the branch
	for _, line := range strings.Split(string(data), "\n") {
		cells := strings.Split(line, "|")
		if len(cells) > 2 && strings.TrimSpace(cells[1]) == id {
			return cells[2]
		}
	}
	return ""
}

func (a *app) findWorktree(id string) (*worktree, error) {
	wts, err := a.worktrees()
	if err != nil {
		return nil, err
	}
	for _, wt := range wts[1:] {
		if branchID(wt.branch) == id {
			return &wt, nil
		}
	}
	return nil, nil
}

func (a *app) wtDone(args []string) error {
	id, err := oneID(args)
	if err != nil {
		return err
	}
	wt, err := a.findWorktree(id)
	if err != nil {
		return err
	}
	if wt == nil {
		return fmt.Errorf("no worktree on a %s branch", strings.ToLower(id))
	}
	merged, why, err := a.merged(wt.branch)
	if err != nil {
		return err
	}
	if !merged {
		return fmt.Errorf("%s is not merged (%s), so it stays", wt.branch, why)
	}
	return a.removeWorktree(*wt)
}

// removeWorktree removes a merged worktree and its branch. Without --force,
// git itself refuses when the worktree has changed or untracked files.
func (a *app) removeWorktree(wt worktree) error {
	wts, err := a.worktrees()
	if err != nil {
		return err
	}
	// From the main checkout, because a.dir may be the folder being removed.
	main := &app{dir: wts[0].path}
	if _, err := main.git("worktree", "remove", wt.path); err != nil {
		return err
	}
	// -D because a squash merge leaves the branch looking unmerged to git;
	// merged() has already matched its tip to the merged PR.
	if _, err := main.git("branch", "-D", wt.branch); err != nil {
		return err
	}
	a.printf("removed %s and branch %s\n", wt.path, wt.branch)
	return nil
}

// merged reports whether everything on the branch reached main: a merged PR
// whose head contains the branch tip. Asking GitHub is the only way that works
// for squash merges, and a branch that never had a PR is never "merged".
func (a *app) merged(branch string) (bool, string, error) {
	slug, err := a.slug()
	if err != nil {
		return false, "", err
	}
	owner, _, _ := strings.Cut(slug, "/")
	data, err := a.gh("repos/" + slug + "/pulls?state=closed&per_page=100&head=" + owner + ":" + branch)
	if err != nil {
		return false, "", err
	}
	var prs []struct {
		Number   int
		MergedAt *string `json:"merged_at"`
		Head     struct{ SHA string }
	}
	if err := json.Unmarshal(data, &prs); err != nil {
		return false, "", err
	}
	tip, err := a.git("rev-parse", "refs/heads/"+branch)
	if err != nil {
		return false, "", err
	}
	why := "no merged pull request"
	for _, pr := range prs {
		if pr.MergedAt == nil {
			continue
		}
		if pr.Head.SHA == tip {
			return true, "", nil
		}
		if _, err := a.git("merge-base", "--is-ancestor", tip, pr.Head.SHA); err == nil {
			return true, "", nil
		}
		why = fmt.Sprintf("it has commits that PR #%d didn't merge", pr.Number)
	}
	return false, why, nil
}

func (a *app) wtPrune([]string) error {
	wts, err := a.worktrees()
	if err != nil {
		return err
	}
	for _, wt := range wts[1:] {
		if wt.branch == "" {
			a.printf("keep   %s (detached)\n", wt.path)
			continue
		}
		merged, why, err := a.merged(wt.branch)
		if err != nil {
			return err
		}
		if !merged {
			a.printf("keep   %s (%s)\n", wt.path, why)
			continue
		}
		if d, err := output(wt.path, "git", "status", "--porcelain"); err != nil || d != "" {
			a.printf("keep   %s (merged, but it has uncommitted files)\n", wt.path)
			continue
		}
		if err := a.removeWorktree(wt); err != nil {
			return err
		}
	}
	_, err = (&app{dir: wts[0].path}).git("worktree", "prune")
	return err
}
