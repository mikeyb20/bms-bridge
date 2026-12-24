package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"strings"
	"testing"
	"time"
)

const testRules = "# rules\nT2 internal/driver/**\nT2 CLAUDE.md\nT3 go.mod\n"

const okFence = "size: S\na/x.go\n"

func TestTier(t *testing.T) {
	rules, err := parseRules(testRules)
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		change
		tier int
		why  string
	}{
		"docs":                     {change{files: []string{"docs/a.md", "NEXT.md"}, branch: "tidy"}, 0, "documentation"},
		"sensitive docs":           {change{files: []string{"CLAUDE.md"}, branch: "tidy"}, 2, "CLAUDE.md"},
		"a readme in a driver":     {change{files: []string{"internal/driver/README.md"}}, 2, "sensitive"},
		"code under docs":          {change{files: []string{"docs/x.go"}, branch: "w-1-x", fence: okFence}, 1, "routine"},
		"one file and its test":    {change{files: []string{"a/x.go", "a/x_test.go"}, branch: "w-1-x", fence: okFence}, 1, "routine"},
		"tests only":               {change{files: []string{"a/x_test.go", "b/y_test.go"}, branch: "w-1-x", fence: okFence}, 1, "routine"},
		"two packages":             {change{files: []string{"a/x.go", "b/y.go"}, branch: "w-1-x"}, 2, "2 packages"},
		"four files":               {change{files: []string{"a/1.go", "a/2.go", "a/3.go", "a/4.go"}, branch: "w-1-x"}, 2, "4 code files"},
		"no item":                  {change{files: []string{"a/x.go"}, branch: "tidy"}, 2, "names no W item"},
		"unreadable fence":         {change{files: []string{"a/x.go"}, branch: "w-1-x", fence: "../docs/f.md"}, 2, "fence can't be read"},
		"docs on an item branch":   {change{files: []string{"docs/a.md"}, branch: "w-1-x"}, 0, "documentation"},
		"fix with a shared helper": {change{files: []string{"a/x.go", "internal/testutil/eq.go"}, branch: "w-1-x", fence: okFence}, 1, "routine"},
		"go in a test folder":      {change{files: []string{"a/testdata/x/x.go", "a/x.go"}, branch: "w-1-x", fence: okFence}, 2, "2 packages"},
		"many lines":               {change{files: []string{"a/x.go"}, lines: map[string]int{"a/x.go": 201}, branch: "w-1-x", fence: okFence}, 2, "201 changed lines"},
		"many lines of tests and docs": {change{files: []string{"a/x.go", "a/x_test.go", "docs/a.md"},
			lines: map[string]int{"a/x.go": 200, "a/x_test.go": 900, "docs/a.md": 900}, branch: "w-1-x", fence: okFence}, 1, "routine"},
		"an item's plan": {change{files: []string{"a/x.go", ".claude/plans/W-001.md"}, branch: "w-1-x", fence: okFence}, 1, "routine"},
		"dependency":     {change{files: []string{"go.mod", "internal/driver/x.go"}, branch: "w-1-x"}, 3, "go.mod"},
		"fence says M":   {change{files: []string{"a/x.go"}, branch: "w-1-x", fence: "size: M\na/x.go"}, 2, "size M"},
		"waiver":         {change{files: []string{"a/x.go"}, branch: "w-1-x", fence: "size: S\na/x.go\nwaive: proof - rename"}, 2, "waives the proof"},
	} {
		tier, why := c.change.tier(rules)
		if tier != c.tier || !strings.Contains(strings.Join(why, "; "), c.why) {
			t.Errorf("%s: T%d %q, want T%d mentioning %q", name, tier, why, c.tier, c.why)
		}
	}
	for _, bad := range []string{"", "T1 a/b", "T2", "T2 a b", "T2 [a"} {
		if _, err := parseRules(bad); err == nil {
			t.Errorf("rules %q accepted", bad)
		}
	}
}

// The real list, against the files it is meant to cover.
func TestSensitiveList(t *testing.T) {
	data, err := os.ReadFile("../../" + sensitiveFile)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := parseRules(string(data))
	if err != nil {
		t.Fatal(err)
	}
	for file, want := range map[string]int{
		"internal/driver/modbus/pdu.go": 2, "internal/planner/planner.go": 2, "internal/poller/poller.go": 2,
		"internal/decode/decode.go": 2, "cmd/bridge/deps_test.go": 2, "cmd/bridge/main.go": 2, "cmd/cmms-mock/main.go": 2,
		"internal/alarm/engine.go": 2, "internal/config/config.go": 2, "configs/demo/ahu-1.yaml": 2,
		"cmms/store/schema.sql": 2, "internal/contract/schemas/device-map.schema.json": 2,
		"internal/statusapi/statusapi.go": 2, "cmms/api/api.go": 2,
		".github/workflows/ci.yml": 2, ".evals-version": 2, "scripts/dev": 2, ".claude/settings.json": 2,
		".claude/plans/W-012.md": 0, ".claude/plans/x/run.sh": 2,
		".claude/skills/x/SKILL.md": 2, "CLAUDE.md": 2, "cmms/CLAUDE.md": 2, "AGENTS.md": 2,
		"docker-compose.yml": 2, "compose.yaml": 2, "internal/config/.gitattributes": 2, "docs/spec/decisions.md": 2,
		"go.mod": 3, "go.sum": 3, "go.work": 3, "cmd/bridge/go.mod": 3, "vendor/modules.txt": 3, "Dockerfile": 3, "Dockerfile.sim": 3, ".dockerignore": 3,
		"docs/learn/compose.md": 0, "docs/learn/Dockerfile-notes.md": 0,
		"NEXT.md": 0, "docs/learn/modbus.md": 0, "README.md": 0,
	} {
		if got, _ := (change{files: []string{file}, branch: "w-1-x", fence: okFence}).tier(rules); got != want {
			t.Errorf("%s is T%d, want T%d", file, got, want)
		}
	}
}

// A rule that names a folder without /** protects nothing in it.
func TestSensitiveListNamesNoBareFolder(t *testing.T) {
	data, err := os.ReadFile("../../" + sensitiveFile)
	if err != nil {
		t.Fatal(err)
	}
	rules, err := parseRules(string(data))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rules {
		if info, err := os.Stat("../../" + r.glob); err == nil && info.IsDir() {
			t.Errorf("%s is a folder: write %s/**", r.glob, r.glob)
		}
	}
}

func TestRulesThatWouldMatchNothing(t *testing.T) {
	for _, glob := range []string{"internal/driver/", "/internal/driver/**", "./internal/driver/**", "**/testdata/**",
		"internal/*/store/**", "../x/**", "**", "a/**/b"} {
		if _, err := parseRules("T2 " + glob); err == nil {
			t.Errorf("%s was accepted", glob)
		}
	}
}

// github is a fake GitHub with one pull request.
type github struct {
	scratch
	sha       string
	labels    []string
	labelled  time.Time
	by        string // who added the label
	runs      []map[string]any
	checks    []map[string]any
	runPath   map[string]string // workflow file behind each run id
	state     string
	branch    string
	repo      string
	mergeArgs string
	run       map[string]any // overrides fields of every workflow run
	events    []map[string]any
}

var t0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

// newGitHub returns a repo with rules on main and an open PR that changes the driver.
func newGitHub(t *testing.T) *github {
	g := &github{scratch: newScratch(t), state: "open", branch: "w-012-driver", repo: "o/r", by: "o"}
	g.commit("rules", map[string]string{sensitiveFile: testRules, "internal/driver/d.go": "package driver\n\nvar A = 1\n"})
	g.must("push", "--quiet", "origin", "main")
	g.must("switch", "--quiet", "-c", g.branch)
	g.gh = g.answer
	g.push(map[string]string{"internal/driver/d.go": "package driver\n\nvar A = 2\n"}, 0)
	g.must("switch", "--quiet", "main")
	return g
}

// push commits to the PR branch and records the workflow run it starts,
// minutes after t0, with every required check green.
func (g *github) push(files map[string]string, minute int) {
	g.t.Helper()
	g.must("switch", "--quiet", g.branch)
	if files != nil {
		g.commit("change", files)
	}
	g.sha = g.must("rev-parse", "HEAD")
	g.must("push", "--quiet", "--force", "origin", g.branch)
	g.must("switch", "--quiet", "main")
	g.runs = append(g.runs, map[string]any{"head_sha": g.sha, "created_at": t0.Add(time.Duration(minute) * time.Minute)})
	g.checks, g.runPath = nil, map[string]string{}
	for i, c := range requiredChecks {
		g.report(i+1, c.name, c.workflow, "success")
	}
}

func (g *github) report(id int, name, workflow, conclusion string) {
	run := fmt.Sprint(1000 + id)
	g.runPath[run] = workflow
	status := "completed"
	if conclusion == "" {
		status = "in_progress"
	}
	g.checks = append(g.checks, map[string]any{"id": id, "name": name, "status": status, "conclusion": conclusion,
		"details_url": "https://github.com/o/r/actions/runs/" + run + "/job/1", "app": map[string]string{"slug": "github-actions"}})
}

func (g *github) approve(minute int) {
	g.labels, g.labelled = []string{okLabel}, t0.Add(time.Duration(minute)*time.Minute)
}

func (g *github) answer(args ...string) ([]byte, error) {
	url := args[0]
	switch {
	case url == "-X":
		if args[1] == "PUT" {
			g.mergeArgs = strings.Join(args, " ")
		}
		return nil, nil
	case strings.HasSuffix(url, "/pulls/7"):
		var labels []map[string]string
		for _, l := range g.labels {
			labels = append(labels, map[string]string{"name": l})
		}
		return json.Marshal(map[string]any{"number": 7, "state": g.state, "labels": labels,
			"base": map[string]string{"ref": "main"},
			"head": map[string]any{"sha": g.sha, "ref": g.branch, "repo": map[string]string{"full_name": g.repo}}})
	case strings.Contains(url, "/issues/7/events"):
		return json.Marshal(append([]map[string]any{{"event": "labeled", "created_at": g.labelled,
			"actor": map[string]string{"login": g.by}, "label": map[string]string{"name": okLabel}}}, g.events...))
	case strings.Contains(url, "/actions/runs?"):
		return json.Marshal(map[string]any{"workflow_runs": g.runs})
	case strings.Contains(url, "/check-runs"):
		return json.Marshal(map[string]any{"check_runs": g.checks})
	case strings.Contains(url, "/actions/runs/"):
		id := url[strings.LastIndex(url, "/")+1:]
		run := map[string]any{"path": g.runPath[id], "head_sha": g.sha, "event": "pull_request",
			"created_at": g.runs[len(g.runs)-1]["created_at"], "pull_requests": pullRef(7, "main")}
		maps.Copy(run, g.run)
		return json.Marshal(run)
	}
	return nil, fmt.Errorf("unexpected GitHub call %v", args)
}

func pullRef(n int, base string) []map[string]any {
	return []map[string]any{{"number": n, "base": map[string]string{"ref": base}}}
}

func TestSensitiveChangeNeedsTheLabel(t *testing.T) {
	g := newGitHub(t)
	wantErr(t, g.riskTier([]string{"7"}), "T2 needs Michael's michael-ok label")
	wantErr(t, g.merge([]string{"7"}), "needs Michael's")
	if g.mergeArgs != "" {
		t.Fatalf("merged without approval: %s", g.mergeArgs)
	}
	g.approve(1)
	if err := g.riskTier([]string{"#7"}); err != nil {
		t.Fatal(err)
	}
	if err := g.merge([]string{"7"}); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"repos/o/r/pulls/7/merge", "merge_method=squash", "sha=" + g.sha} {
		if !strings.Contains(g.mergeArgs, want) {
			t.Errorf("merge call %q lacks %q", g.mergeArgs, want)
		}
	}
	g.by = "someone-else"
	wantErr(t, g.riskTier([]string{"7"}), "no record of o adding")
}

// moveMain adds a commit to main that touches the driver file above the
// place the PR changes, or conflicts with it.
func (g *github) moveMain(body string) {
	g.t.Helper()
	g.commit("main moves", map[string]string{"internal/driver/d.go": body})
	g.must("push", "--quiet", "origin", "main")
}

func TestLongChangeIsNotRoutine(t *testing.T) {
	g := newGitHub(t)
	g.push(map[string]string{"internal/driver/d.go": "package driver\n\nvar A = 1\n", "a/long.go": "package a\n" + strings.Repeat("\nvar _ = 1", 210) + "\n",
		".gitattributes": "*.go binary\n", ".fences/W-012": "size: S\na/long.go\n"}, 1)
	wantErr(t, g.riskTier([]string{"7"}), "T2 needs")
	if !strings.Contains(g.log.String(), "changed lines of code") {
		t.Errorf("the reason is missing:\n%s", g.log)
	}
}

func TestApprovalCarriesOverOnlyForTheSameDiff(t *testing.T) {
	t.Run("main merged in, diff unchanged", func(t *testing.T) {
		g := newGitHub(t)
		g.approve(1)
		g.commit("main moves", map[string]string{"b/b.go": "package b\n"})
		g.must("push", "--quiet", "origin", "main")
		wantErr(t, g.merge([]string{"7"}), "1 commits behind main")
		g.must("switch", "--quiet", g.branch)
		g.must("merge", "--quiet", "--no-edit", "main")
		g.push(nil, 5)
		if err := g.merge([]string{"7"}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("diff changed", func(t *testing.T) {
		g := newGitHub(t)
		g.approve(1)
		g.push(map[string]string{"internal/driver/d.go": "package driver\n\nvar A = 5\n"}, 5)
		wantErr(t, g.merge([]string{"7"}), "no longer the one Michael approved")
		g.approve(6) // looked again, label removed and added
		if err := g.merge([]string{"7"}); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("same edit, another point", func(t *testing.T) {
		g := newGitHub(t)
		points := strings.Repeat("- id: p\n  scale: 1\n  offset: 0\n  units: Pa\n  alarm: true\n", 6)
		edit := func(n int) string {
			parts := strings.SplitAfter(points, "alarm: true\n")
			parts[n] = strings.Replace(parts[n], "true", "false", 1)
			return strings.Join(parts, "")
		}
		g.commit("map", map[string]string{"internal/driver/map.yaml": points})
		g.must("push", "--quiet", "origin", "main")
		g.must("switch", "--quiet", g.branch)
		g.must("merge", "--quiet", "--no-edit", "main")
		g.push(map[string]string{"internal/driver/map.yaml": edit(2)}, 1)
		g.approve(2)
		if err := g.riskTier([]string{"7"}); err != nil {
			t.Fatal(err)
		}
		g.push(map[string]string{"internal/driver/map.yaml": edit(4)}, 5)
		wantErr(t, g.merge([]string{"7"}), "no longer the one Michael approved")
	})
	t.Run("whitespace counts", func(t *testing.T) {
		g := newGitHub(t)
		g.approve(1)
		g.push(map[string]string{"internal/driver/d.go": "package driver\n\nvar  A = 2\n"}, 5)
		wantErr(t, g.riskTier([]string{"7"}), "no longer the one")
	})
	t.Run("conflict resolved by hand", func(t *testing.T) {
		g := newGitHub(t)
		g.approve(1)
		g.moveMain("package driver\n\nvar A = 3\n")
		g.must("switch", "--quiet", g.branch)
		if _, err := g.git("merge", "--quiet", "--no-edit", "main"); err == nil {
			t.Fatal("expected a conflict")
		}
		g.commit("resolved", map[string]string{"internal/driver/d.go": "package driver\n\nvar A = 2\n"})
		g.push(nil, 5)
		wantErr(t, g.merge([]string{"7"}), "no longer the one Michael approved")
	})
	t.Run("label older than every run", func(t *testing.T) {
		g := newGitHub(t)
		g.approve(-1)
		wantErr(t, g.riskTier([]string{"7"}), "what Michael approved is unknown")
	})
}

func TestMergeRefuses(t *testing.T) {
	const ciFile = ".github/workflows/ci.yml"
	for name, c := range map[string]struct {
		spoil func(g *github)
		want  string
	}{
		"red check":                 {func(g *github) { g.report(50, "ci", ciFile, "failure") }, "ci is failure"},
		"running check":             {func(g *github) { g.report(50, "ci", ciFile, "") }, "ci is still running"},
		"skipped evals":             {func(g *github) { g.checks = g.checks[:1] }, "evals / bms-bridge evals has not run"},
		"check from another file":   {func(g *github) { g.report(50, "ci", ".github/workflows/fake.yml", "success") }, "came from .github/workflows/fake.yml"},
		"check not from Actions":    {func(g *github) { g.checks[0]["app"] = map[string]string{"slug": "some-app"} }, "not reported by GitHub Actions"},
		"closed":                    {func(g *github) { g.state = "closed" }, "not open"},
		"fork":                      {func(g *github) { g.repo = "stranger/r" }, "another repository"},
		"check of another PR":       {func(g *github) { g.run = map[string]any{"pull_requests": pullRef(8, "main")} }, "another pull request"},
		"check into another branch": {func(g *github) { g.run = map[string]any{"pull_requests": pullRef(7, "x")} }, "another pull request"},
		"check of a push":           {func(g *github) { g.run = map[string]any{"event": "push"} }, "(push)"},
		"retargeted since": {func(g *github) {
			g.events = []map[string]any{{"event": "base_ref_changed", "created_at": t0.Add(time.Minute)}}
		}, "before the PR was pointed at main"},
		"untracked file in the gate": {func(g *github) { g.write(map[string]string{"scripts/devtool/evil.go": "package main\n"}) }, "uncommitted files"},
		"older gate": {func(g *github) {
			g.commit("ahead of main", map[string]string{"scripts/dev": "edited"})
		}, "differs from main"},
		"edited gate": {func(g *github) { g.write(map[string]string{"go.mod": "module x\n"}) }, "uncommitted files"},
	} {
		t.Run(name, func(t *testing.T) {
			g := newGitHub(t)
			g.approve(1)
			c.spoil(g)
			wantErr(t, g.merge([]string{"7"}), c.want)
			if g.mergeArgs != "" {
				t.Errorf("merged anyway: %s", g.mergeArgs)
			}
		})
	}
	g := newGitHub(t)
	wantErr(t, g.merge(nil), "needs a pull request number")
	wantErr(t, g.merge([]string{"x"}), "not a pull request number")
	wantErr(t, g.merge([]string{"7", "--force"}), "unknown option")
}

// A PR can't loosen the rules it is judged by: they are read from main.
func TestRulesComeFromMain(t *testing.T) {
	g := newGitHub(t)
	g.push(map[string]string{sensitiveFile: "T3 nothing/x\n"}, 2)
	wantErr(t, g.riskTier([]string{"7"}), "needs Michael's")
}

func TestRoutinePRMergesWithoutALabel(t *testing.T) {
	g := newGitHub(t)
	g.must("branch", "--quiet", "-D", g.branch)
	g.branch = "w-013-routine"
	g.must("branch", "--quiet", g.branch)
	g.push(map[string]string{"a/a.go": "package a\n\nfunc One() int { return 2 }\n", ".fences/W-013": "size: XS\na/a.go\n"}, 3)
	if err := g.merge([]string{"7", "--rebase"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(g.mergeArgs, "merge_method=rebase") || !strings.Contains(g.log.String(), "PR #7 is T1") {
		t.Errorf("merge call %q, output:\n%s", g.mergeArgs, g.log)
	}
}
