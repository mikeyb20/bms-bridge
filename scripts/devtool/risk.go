package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os/exec"
	"path"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// okLabel is Michael's approval of a T2 or T3 change. Nothing here ever adds
// or removes it.
const okLabel = "michael-ok"

const sensitiveFile = ".github/sensitive-paths"

// maxRoutineFiles is the size-S cap; more code files than this is size M.
const maxRoutineFiles = 3

// maxRoutineLines is the most added plus deleted lines of code, tests and docs
// not counted, that go in without Michael.
const maxRoutineLines = 200

// planRE matches an item's plan. It guides one change and rules nothing, unlike
// the rest of .claude/.
var planRE = regexp.MustCompile(`^\.claude/plans/[\w-]+\.md$`)

// rule is one line of .github/sensitive-paths: "T2 internal/driver/**".
type rule struct {
	tier int
	glob string
}

// ruleRE allows only the forms matchGlob understands, so a slip can't leave a
// folder unprotected without anyone noticing.
var ruleRE = regexp.MustCompile(`^(?:\*\*/[\w.*-]+|(?:[\w.-]*\w[\w.-]*/)+\*\*|(?:[\w.-]*\w[\w.-]*/)*[\w.*-]*\w[\w.*-]*)$`)

func parseRules(text string) ([]rule, error) {
	var rules []rule
	for i, line := range strings.Split(text, "\n") {
		line, _, _ = strings.Cut(line, "#")
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		if len(f) != 2 || (f[0] != "T2" && f[0] != "T3") {
			return nil, fmt.Errorf("%s:%d: want `T2 <path>` or `T3 <path>`", sensitiveFile, i+1)
		}
		if !ruleRE.MatchString(f[1]) {
			return nil, fmt.Errorf("%s:%d: %q would match nothing: want dir/file, dir/** or **/name, with * in the last part only", sensitiveFile, i+1, f[1])
		}
		rules = append(rules, rule{int(f[0][1] - '0'), f[1]})
	}
	if len(rules) == 0 {
		return nil, fmt.Errorf("%s has no rules", sensitiveFile)
	}
	return rules, nil
}

// change is what a tier is worked out from: the diff, never the author's word.
type change struct {
	files  []string
	lines  map[string]int // added plus deleted, by file
	branch string
	fence  string // text of the branch's fence file, if any
}

// tier returns 0 (docs), 1 (routine), 2 (needs Michael) or 3 (ship/danger),
// and why.
func (c change) tier(rules []rule) (int, []string) {
	tier, reasons := 0, []string(nil)
	raise := func(t int, why string) {
		tier = max(tier, t)
		if t >= 2 {
			reasons = append(reasons, why)
		}
	}
	packages := map[string]bool{}
	var code, lines int
	for _, f := range c.files {
		if planRE.MatchString(f) {
			continue
		}
		for _, r := range rules {
			if matchGlob(r.glob, f) {
				raise(r.tier, fmt.Sprintf("%s is on the sensitive list (T%d %s)", f, r.tier, r.glob))
			}
		}
		if isDoc(f) {
			continue
		}
		raise(1, "")
		if !isTest(f) {
			code++
			lines += c.lines[f]
			packages[path.Dir(f)] = true
		}
	}
	if tier >= 1 && branchID(c.branch) == "" {
		raise(2, fmt.Sprintf("branch %q changes code but names no W item, so no fence was checked", c.branch))
	}
	if code > maxRoutineFiles || len(packages) > 1 {
		raise(2, fmt.Sprintf("size M: %d code files in %d packages", code, len(packages)))
	}
	if lines > maxRoutineLines {
		raise(2, fmt.Sprintf("size M: %d changed lines of code (routine is at most %d)", lines, maxRoutineLines))
	}
	if f, err := parseFence(c.fence); err != nil {
		if tier >= 1 && branchID(c.branch) != "" {
			raise(2, "the fence can't be read: "+err.Error())
		}
	} else {
		if f.size == "M" {
			raise(2, "the fence says size M")
		}
		for _, g := range sortedKeys(f.waivers) {
			raise(2, "the fence waives the "+g+" check: "+f.waivers[g])
		}
	}
	if tier == 1 && len(reasons) == 0 {
		reasons = append(reasons, "routine code outside the sensitive paths")
	} else if tier == 0 {
		reasons = append(reasons, "documentation only")
	}
	return tier, reasons
}

// pull is the part of a GitHub pull request the gate uses.
type pull struct {
	Number int
	State  string
	Merged bool
	Draft  bool
	Head   struct {
		SHA, Ref string
		Repo     *struct {
			FullName string `json:"full_name"`
		}
	}
	Base   struct{ Ref string }
	Labels []struct{ Name string }
}

func (p pull) hasLabel(name string) bool {
	for _, l := range p.Labels {
		if l.Name == name {
			return true
		}
	}
	return false
}

func (a *app) getJSON(v any, args ...string) error {
	data, err := a.gh(args...)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, v)
}

// loadPull reads PR n and fetches main and its head commit, without checking
// anything out: a PR's own code never runs here.
func (a *app) loadPull(slug string, n int) (pull, error) {
	var p pull
	if err := a.getJSON(&p, fmt.Sprintf("repos/%s/pulls/%d", slug, n)); err != nil {
		return p, err
	}
	if p.Base.Ref != "main" {
		return p, fmt.Errorf("PR #%d targets %s, not main", n, p.Base.Ref)
	}
	if _, err := a.git("fetch", "--quiet", "origin", "+refs/heads/main:refs/remotes/origin/main"); err != nil {
		return p, err
	}
	return p, a.fetchCommit(p.Head.SHA)
}

var shaRE = regexp.MustCompile(`^[0-9a-f]{40}$`)

func (a *app) fetchCommit(sha string) error {
	if !shaRE.MatchString(sha) {
		return fmt.Errorf("%q is not a commit id", sha)
	}
	if _, err := a.git("cat-file", "-e", sha+"^{commit}"); err == nil {
		return nil
	}
	_, err := a.git("fetch", "--quiet", "origin", sha)
	return err
}

// assess works out the tier of a PR by the rules on main, and whether a T2 or
// T3 change has Michael's approval. blocked is why it may not merge yet, or "".
func (a *app) assess(slug string, p pull) (tier int, reasons []string, blocked string, err error) {
	text, err := a.git("show", "origin/main:"+sensitiveFile)
	if err != nil {
		return 0, nil, "", err
	}
	rules, err := parseRules(text)
	if err != nil {
		return 0, nil, "", err
	}
	c := change{branch: p.Head.Ref}
	if c.files, c.lines, err = a.diffSize("origin/main..." + p.Head.SHA); err != nil {
		return 0, nil, "", err
	}
	if len(c.files) == 0 {
		return 0, nil, "", errors.New("the PR changes nothing")
	}
	if id := branchID(p.Head.Ref); id != "" {
		c.fence, _ = a.git("show", p.Head.SHA+":.fences/"+id) // missing: fence-check in ci fails
	}
	tier, reasons = c.tier(rules)
	if tier < 2 {
		return tier, reasons, "", nil
	}
	if !p.hasLabel(okLabel) {
		return tier, reasons, "needs Michael's " + okLabel + " label", nil
	}
	approved, err := a.approvedCommit(slug, p)
	if err != nil {
		return tier, reasons, "", err
	}
	same, err := a.sameChange(approved, p.Head.SHA)
	if err != nil {
		return tier, reasons, "", err
	}
	if !same {
		return tier, reasons, fmt.Sprintf("the change is no longer the one Michael approved (at %.7s): it needs %s removed and added again", approved, okLabel), nil
	}
	return tier, append(reasons, fmt.Sprintf("Michael approved it at %.7s", approved)), "", nil
}

// diffSize lists the files a range changes and how many lines of each. --text
// counts a file that .gitattributes or a stray byte would pass off as binary.
func (a *app) diffSize(span string) ([]string, map[string]int, error) {
	out, err := output(a.dir, "git", "diff", "--numstat", "--text", "--no-renames", "-z", span)
	if err != nil {
		return nil, nil, err
	}
	var files []string
	lines := map[string]int{}
	for _, entry := range splitNUL(out) {
		var added, deleted int
		f := strings.SplitN(entry, "\t", 3)
		if len(f) != 3 {
			return nil, nil, fmt.Errorf("unexpected line from git diff --numstat: %q", entry)
		}
		if _, err := fmt.Sscan(f[0]+" "+f[1], &added, &deleted); err != nil {
			return nil, nil, fmt.Errorf("%q: %w", entry, err)
		}
		files = append(files, f[2])
		lines[f[2]] = added + deleted
	}
	return files, lines, nil
}

// prEvent is one entry of a pull request's history on GitHub.
type prEvent struct {
	Event     string
	CreatedAt time.Time `json:"created_at"`
	Actor     struct{ Login string }
	Label     struct{ Name string }
}

// lastEvent returns when the newest matching event happened, or a zero time.
func (a *app) lastEvent(slug string, pr int, match func(prEvent) bool) (time.Time, error) {
	var last time.Time
	for page := 1; ; page++ {
		var events []prEvent
		if err := a.getJSON(&events, fmt.Sprintf("repos/%s/issues/%d/events?per_page=100&page=%d", slug, pr, page)); err != nil {
			return last, err
		}
		for _, e := range events {
			if match(e) && e.CreatedAt.After(last) {
				last = e.CreatedAt
			}
		}
		if len(events) < 100 {
			return last, nil
		}
	}
}

// approvedCommit returns the PR's head at the moment the label was last added:
// the newest commit that had started a workflow run by then. GitHub records
// both times, so an author can't backdate them the way commit dates can be.
func (a *app) approvedCommit(slug string, p pull) (string, error) {
	owner, _, _ := strings.Cut(slug, "/")
	labelled, err := a.lastEvent(slug, p.Number, func(e prEvent) bool {
		return e.Event == "labeled" && e.Label.Name == okLabel && e.Actor.Login == owner
	})
	if err != nil {
		return "", err
	}
	if labelled.IsZero() {
		return "", fmt.Errorf("no record of %s adding %s", owner, okLabel)
	}
	var runs struct {
		WorkflowRuns []struct {
			HeadSHA   string    `json:"head_sha"`
			CreatedAt time.Time `json:"created_at"`
		} `json:"workflow_runs"`
	}
	// Newest first, so one page holds the latest run before the label.
	q := fmt.Sprintf("repos/%s/actions/runs?event=pull_request&branch=%s&per_page=100&created=%%3C%%3D%s",
		slug, url.QueryEscape(p.Head.Ref), labelled.UTC().Format("2006-01-02T15:04:05Z"))
	if err := a.getJSON(&runs, q); err != nil {
		return "", err
	}
	var sha string
	var at time.Time
	for _, r := range runs.WorkflowRuns {
		if !r.CreatedAt.After(labelled) && r.CreatedAt.After(at) {
			sha, at = r.HeadSHA, r.CreatedAt
		}
	}
	if sha == "" {
		return "", fmt.Errorf("no workflow run before %s was added, so what Michael approved is unknown", okLabel)
	}
	return sha, a.fetchCommit(sha)
}

// sameChange reports whether merging either commit into today's main gives
// exactly the same files. That holds after main is merged in, and fails for any
// other difference, including the same edit made in a different place.
func (a *app) sameChange(x, y string) (bool, error) {
	if x == y {
		return true, nil
	}
	tx, okX, err := a.mergedTree(x)
	if err != nil {
		return false, err
	}
	ty, okY, err := a.mergedTree(y)
	return okX && okY && tx == ty, err
}

// mergedTree returns the tree that merging sha into main would produce, or
// false if it conflicts. Nothing is checked out or committed.
func (a *app) mergedTree(sha string) (string, bool, error) {
	tree, err := a.git("merge-tree", "--write-tree", "origin/main", sha)
	if exitCode(err) == 1 {
		return "", false, nil // a conflict, so someone resolved it by hand since
	}
	return tree, err == nil, err
}

func onePR(args []string) (int, error) {
	if len(args) < 1 {
		return 0, errors.New("needs a pull request number")
	}
	n, err := strconv.Atoi(strings.TrimPrefix(args[0], "#"))
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%q is not a pull request number", args[0])
	}
	return n, nil
}

func (a *app) riskTier(args []string) error {
	n, err := onePR(args)
	if err != nil {
		return err
	}
	slug, err := a.slug()
	if err != nil {
		return err
	}
	p, err := a.loadPull(slug, n)
	if err != nil {
		return err
	}
	return a.reportTier(slug, p)
}

func (a *app) reportTier(slug string, p pull) error {
	tier, reasons, blocked, err := a.assess(slug, p)
	if err != nil {
		return err
	}
	a.printf("PR #%d is T%d:\n  %s\n", p.Number, tier, strings.Join(reasons, "\n  "))
	if blocked != "" {
		return fmt.Errorf("T%d %s", tier, blocked)
	}
	return nil
}

// exitCode is for commands where a non-zero exit is an answer, not a fault.
func exitCode(err error) int {
	var e *exec.ExitError
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return -1
}
