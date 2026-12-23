package main

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
)

// requiredChecks must be green on the PR's head. Each names the workflow file
// it has to come from, so a job with the same name elsewhere doesn't count.
var requiredChecks = []struct{ name, workflow string }{
	{"ci", ".github/workflows/ci.yml"},
	{"evals / bms-bridge evals", ".github/workflows/evals.yml"},
	{"risk-tier", ".github/workflows/risk-tier.yml"},
}

type checkRun struct {
	ID                       int64
	Name, Status, Conclusion string
	DetailsURL               string `json:"details_url"`
	App                      struct{ Slug string }
}

// merge is the gate while main has no ruleset. It re-derives the risk tier
// from main's rules instead of trusting the PR's own check, because a PR can
// edit the workflow that reports it.
func (a *app) merge(args []string) error {
	n, err := onePR(args)
	if err != nil {
		return err
	}
	method := "squash"
	for _, x := range args[1:] {
		if x != "--rebase" {
			return fmt.Errorf("unknown option %q", x)
		}
		method = "rebase" // an XS batch keeps one commit per fix
	}
	slug, err := a.slug()
	if err != nil {
		return err
	}
	p, err := a.loadPull(slug, n)
	if err != nil {
		return err
	}
	if err := a.gateIsMains(); err != nil {
		return err
	}
	if p.State != "open" || p.Draft {
		return fmt.Errorf("PR #%d is not open and ready", n)
	}
	if p.Head.Repo == nil || p.Head.Repo.FullName != slug {
		return fmt.Errorf("PR #%d comes from another repository", n)
	}
	if out, err := a.git("rev-list", "--count", p.Head.SHA+"..origin/main"); err != nil {
		return err
	} else if out != "0" {
		return fmt.Errorf("the branch is %s commits behind main: merge main in and let the checks run again", out)
	}
	if err := a.checksGreen(slug, p); err != nil {
		return err
	}
	if err := a.reportTier(slug, p); err != nil {
		return err
	}
	// sha makes GitHub refuse if the branch moved since the checks above.
	if _, err := a.gh("-X", "PUT", fmt.Sprintf("repos/%s/pulls/%d/merge", slug, n),
		"-f", "merge_method="+method, "-f", "sha="+p.Head.SHA); err != nil {
		return err
	}
	a.printf("merged PR #%d (%s)\n", n, method)
	if _, err := a.gh("-X", "DELETE", "repos/"+slug+"/git/refs/heads/"+p.Head.Ref); err != nil {
		a.printf("branch %s not deleted here; GitHub deletes it if that setting is on\n", p.Head.Ref)
	}
	return nil
}

// gateIsMains refuses to run a gate that differs from the one on main, so a
// branch that edits the gate can't merge itself with the edited copy.
func (a *app) gateIsMains() error {
	paths := []string{"scripts", "go.mod", "go.sum", "go.work", "go.work.sum", "vendor"}
	if d, err := a.git(append([]string{"status", "--porcelain", "--"}, paths...)...); err != nil {
		return err
	} else if d != "" {
		return fmt.Errorf("uncommitted files could change this gate:\n%s", d)
	}
	if _, err := a.git(append([]string{"diff", "--quiet", "origin/main", "--"}, paths...)...); err != nil {
		if exitCode(err) == 1 {
			return errors.New("scripts/ here differs from main: run merge from an up-to-date main")
		}
		return err
	}
	return nil
}

var runURL = regexp.MustCompile(`/actions/runs/(\d+)/`)

func (a *app) checksGreen(slug string, p pull) error {
	sha := p.Head.SHA
	// Runs from before the PR was pointed at main tested another merge.
	retargeted, err := a.lastEvent(slug, p.Number, func(e prEvent) bool { return e.Event == "base_ref_changed" })
	if err != nil {
		return err
	}
	latest := map[string]checkRun{}
	for page := 1; ; page++ {
		var res struct {
			CheckRuns []checkRun `json:"check_runs"`
		}
		if err := a.getJSON(&res, fmt.Sprintf("repos/%s/commits/%s/check-runs?per_page=100&page=%d", slug, sha, page)); err != nil {
			return err
		}
		for _, c := range res.CheckRuns {
			if c.ID > latest[c.Name].ID {
				latest[c.Name] = c // re-runs and label events add runs; the newest counts
			}
		}
		if len(res.CheckRuns) < 100 {
			break
		}
	}
	var bad []string
	for _, want := range requiredChecks {
		c, ok := latest[want.name]
		switch {
		case !ok:
			bad = append(bad, want.name+" has not run")
		case c.Status != "completed":
			bad = append(bad, want.name+" is still running")
		case c.Conclusion != "success":
			bad = append(bad, want.name+" is "+c.Conclusion)
		default:
			if err := a.fromWorkflow(slug, p, c, want.workflow, retargeted); err != nil {
				bad = append(bad, want.name+": "+err.Error())
			}
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("checks on %.7s:\n  %s", sha, strings.Join(bad, "\n  "))
	}
	return nil
}

// fromWorkflow makes sure a green check is about this PR going into main: the
// same commit can have runs from other PRs and other base branches.
func (a *app) fromWorkflow(slug string, p pull, c checkRun, workflow string, after time.Time) error {
	m := runURL.FindStringSubmatch(c.DetailsURL)
	if m == nil || c.App.Slug != "github-actions" {
		return errors.New("was not reported by GitHub Actions")
	}
	var run struct {
		Path, Event  string
		HeadSHA      string    `json:"head_sha"`
		CreatedAt    time.Time `json:"created_at"`
		PullRequests []struct {
			Number int
			Base   struct{ Ref string }
		} `json:"pull_requests"`
	}
	if err := a.getJSON(&run, "repos/"+slug+"/actions/runs/"+m[1]); err != nil {
		return err
	}
	if path, _, _ := strings.Cut(run.Path, "@"); path != workflow || run.HeadSHA != p.Head.SHA || run.Event != "pull_request" {
		return fmt.Errorf("came from %s (%s), not %s", run.Path, run.Event, workflow)
	}
	if !run.CreatedAt.After(after) {
		return errors.New("ran before the PR was pointed at main: push a commit so they run again")
	}
	for _, pr := range run.PullRequests {
		if pr.Number == p.Number && pr.Base.Ref == "main" {
			return nil
		}
	}
	return fmt.Errorf("ran for another pull request, not #%d into main", p.Number)
}
