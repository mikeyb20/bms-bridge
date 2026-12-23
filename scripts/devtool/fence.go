package main

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// fence is one .fences/<ID> file: the size of the item and the paths it may
// change. Format, one entry per line, # starts a comment:
//
//	size: S
//	internal/planner/planner.go
//	internal/planner/*_test.go
//	waive: proof - refactor, behaviour unchanged
type fence struct {
	size    string
	globs   []string
	waivers map[string]string // guard name to reason
}

// sizeCaps limits code files per item, tests and docs not counted. M has no
// cap because its plan is reviewed instead.
var sizeCaps = map[string]int{"XS": 1, "S": 3, "M": -1}

func parseFence(text string) (fence, error) {
	f := fence{waivers: map[string]string{}}
	sc := bufio.NewScanner(strings.NewReader(text))
	for sc.Scan() {
		line, _, _ := strings.Cut(sc.Text(), "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if v, ok := strings.CutPrefix(line, "size:"); ok {
			f.size = strings.ToUpper(strings.TrimSpace(v))
			continue
		}
		if v, ok := strings.CutPrefix(line, "waive:"); ok {
			guard, why, _ := strings.Cut(strings.TrimSpace(v), " - ")
			if !guardNames[guard] || strings.TrimSpace(why) == "" {
				return f, fmt.Errorf("%q: want `waive: proof|coverage|ratchet - <reason>`", line)
			}
			f.waivers[guard] = strings.TrimSpace(why)
			continue
		}
		if err := checkGlob(line); err != nil {
			return f, err
		}
		f.globs = append(f.globs, line)
	}
	if _, ok := sizeCaps[f.size]; !ok {
		return f, fmt.Errorf("needs a line `size: XS`, `size: S` or `size: M`, got %q", f.size)
	}
	if len(f.globs) == 0 {
		return f, errors.New("lists no paths")
	}
	return f, nil
}

// checkGlob refuses patterns that fence nothing in: a wildcard is allowed only
// below two named folders (internal/alarm/** yes, internal/** no).
func checkGlob(g string) error {
	if _, err := path.Match(g, ""); err != nil {
		return fmt.Errorf("bad pattern %q: %w", g, err)
	}
	named, _, wild := strings.Cut(g, "*")
	if !wild {
		named, _, wild = strings.Cut(g, "[")
	}
	if !wild {
		named, _, wild = strings.Cut(g, "?")
	}
	if wild && strings.Count(named, "/") < 2 {
		return fmt.Errorf("%q is too wide: name at least two folders before a wildcard", g)
	}
	return nil
}

// matchGlob is path.Match plus a trailing /** for "everything below" and a
// leading **/ for "a file of this name in any folder".
func matchGlob(glob, file string) bool {
	if name, ok := strings.CutPrefix(glob, "**/"); ok {
		glob, file = name, path.Base(file)
	}
	if dir, ok := strings.CutSuffix(glob, "/**"); ok {
		return strings.HasPrefix(file, dir+"/")
	}
	ok, err := path.Match(glob, file)
	return err == nil && ok
}

var branchRE = regexp.MustCompile(`(?i)^(?:claude/)?w-([0-9]+)(-|$)`)

// branchID turns branch w-012-belt-stall into W-012, or "" for other branches.
// Cloud sessions may put claude/ in front.
func branchID(branch string) string {
	if m := branchRE.FindStringSubmatch(branch); m != nil {
		return "W-" + m[1]
	}
	return ""
}

// branch is the branch under test. In a pull-request CI run HEAD is detached
// and GITHUB_HEAD_REF holds the name.
func (a *app) branch() (string, error) {
	if b := os.Getenv("GITHUB_HEAD_REF"); b != "" {
		return b, nil
	}
	return a.git("rev-parse", "--abbrev-ref", "HEAD")
}

// unfenced branches carry setup and gate work Michael asked for by name.
var unfenced = regexp.MustCompile(`^(claude/)?(setup|gate)-`)

// fenceCheck looks at committed and uncommitted changes, so it can be run
// before the commit as well as after.
func (a *app) fenceCheck(args []string) error {
	files, err := a.changedFiles()
	if err != nil {
		return err
	}
	uncommitted, err := a.uncommittedFiles()
	if err != nil {
		return err
	}
	files = append(files, uncommitted...)
	slices.Sort(files)
	files = slices.Compact(files)

	var id string
	if len(args) > 0 {
		if id, err = oneID(args); err != nil {
			return err
		}
	} else {
		b, err := a.branch()
		if err != nil {
			return err
		}
		if id = branchID(b); id == "" {
			if unfenced.MatchString(b) || !slices.ContainsFunc(files, func(f string) bool { return !isDoc(f) }) {
				a.printf("branch %q has no fence to check: docs only, or setup/gate work\n", b)
				return nil
			}
			return fmt.Errorf("branch %q changes code but names no item: call it w-<number>-<name>, or run fence-check <ID>", b)
		}
	}
	data, err := os.ReadFile(filepath.Join(a.dir, ".fences", id))
	if err != nil {
		return fmt.Errorf("no fence for %s: write .fences/%s before editing (%w)", id, id, err)
	}
	f, err := parseFence(string(data))
	if err != nil {
		return fmt.Errorf(".fences/%s: %w", id, err)
	}
	return f.check(id, files)
}

func (f fence) check(id string, files []string) error {
	var outside, code []string
	for _, file := range files {
		if file == ".fences/"+id || file == ".claude/plans/"+id+".md" || file == "NEXT.md" || file == "go.sum" {
			continue
		}
		inside := false
		for _, g := range f.globs {
			inside = inside || matchGlob(g, file)
		}
		if !inside {
			outside = append(outside, file)
		}
		if !isDoc(file) && !isTest(file) {
			code = append(code, file)
		}
	}
	if len(outside) > 0 {
		return fmt.Errorf("outside the fence of %s:\n  %s", id, strings.Join(outside, "\n  "))
	}
	if limit := sizeCaps[f.size]; limit >= 0 && len(code) > limit {
		return fmt.Errorf("%s is size %s (at most %d code files) but changes %d:\n  %s",
			id, f.size, limit, len(code), strings.Join(code, "\n  "))
	}
	return nil
}

// isDoc reports files that can't change behaviour: Markdown anywhere, pictures
// under docs/, and the fence files.
func isDoc(file string) bool {
	switch path.Ext(file) {
	case ".md":
		return true
	case ".png", ".svg", ".jpg":
		return strings.HasPrefix(file, "docs/")
	}
	return strings.HasPrefix(file, ".fences/")
}

// isTest reports files that can't end up in a binary: tests, test data, and the
// shared helpers, which the ratchet stops product code from importing. Other Go
// code in test folders counts as code, because a product package can import it.
func isTest(file string) bool {
	if strings.HasPrefix(file, testHelpers) {
		return true
	}
	if path.Ext(file) == ".go" {
		return strings.HasSuffix(file, "_test.go")
	}
	return strings.Contains("/"+file, "/testdata/")
}

const testHelpers = "internal/testutil/"
