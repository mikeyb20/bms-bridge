package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// minDiffCoverage is the share of changed, executable lines the tests must run.
const minDiffCoverage = 80

var hunkRE = regexp.MustCompile(`^@@ -\S+ \+(\d+)(?:,(\d+))? @@`)

// changedLines lists added or changed line numbers per file, from a -U0 diff.
func changedLines(diff string) map[string][]int {
	lines := map[string][]int{}
	file, inHeader := "", true
	for _, l := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(l, "diff --git "):
			file, inHeader = "", true
		case inHeader && strings.HasPrefix(l, "+++ b/"):
			file = strings.TrimPrefix(l, "+++ b/")
		case strings.HasPrefix(l, "@@ "):
			inHeader = false
			m := hunkRE.FindStringSubmatch(l)
			if m == nil || file == "" {
				continue
			}
			start, _ := strconv.Atoi(m[1]) // digits by the pattern
			n := 1
			if m[2] != "" {
				n, _ = strconv.Atoi(m[2])
			}
			for i := range n {
				lines[file] = append(lines[file], start+i)
			}
		}
	}
	return lines
}

// block is one line of a Go cover profile.
type block struct {
	from, to int
	hit      bool
}

var profileRE = regexp.MustCompile(`^(.+):(\d+)\.\d+,(\d+)\.\d+ \d+ (\d+)$`)

func parseProfile(text, module string) map[string][]block {
	blocks := map[string][]block{}
	for _, l := range strings.Split(text, "\n") {
		m := profileRE.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		from, _ := strconv.Atoi(m[2])
		to, _ := strconv.Atoi(m[3])
		file := strings.TrimPrefix(m[1], module+"/")
		blocks[file] = append(blocks[file], block{from, to, m[4] != "0"})
	}
	return blocks
}

// diffCoverage fails when tests run too few of the changed lines.
func (a *app) diffCoverage([]string) error {
	if why, err := a.waived("coverage"); err != nil {
		return err
	} else if why != "" {
		a.printf("waived in the fence: %s\n", why)
		return nil
	}
	base, err := a.baseRef()
	if err != nil {
		return err
	}
	diff, err := output(a.dir, "git", "diff", "-U0", "--no-renames", "--no-color", "--no-ext-diff", base+"...HEAD", "--", "*.go")
	if err != nil {
		return err
	}
	changed := changedLines(diff)
	for f := range changed {
		if isTest(f) {
			delete(changed, f)
		}
	}
	if len(changed) == 0 {
		a.printf("no code lines changed\n")
		return nil
	}
	out, err := a.outDir()
	if err != nil {
		return err
	}
	profile := filepath.Join(out, "cover.out")
	if _, err := a.goTest("coverage", "-coverprofile", profile, "-coverpkg", "./...", "./..."); err != nil {
		return err
	}
	data, err := os.ReadFile(profile)
	if err != nil {
		return err
	}
	module, err := output(a.dir, "go", "list", "-m")
	if err != nil {
		return err
	}
	covered, total, missed := diffCover(changed, parseProfile(string(data), strings.TrimSpace(module)))
	if total == 0 {
		a.printf("no executable lines changed\n")
		return nil
	}
	pct := 100 * covered / total
	a.printf("%d of %d changed lines covered (%d%%, needs %d%%)\n", covered, total, pct, minDiffCoverage)
	if pct < minDiffCoverage {
		return fmt.Errorf("only %d%% of the changed lines are tested; not covered:\n  %s", pct, strings.Join(missed, "\n  "))
	}
	return nil
}

func diffCover(changed map[string][]int, blocks map[string][]block) (covered, total int, missed []string) {
	for _, file := range sortedKeys(changed) {
		for _, line := range changed[file] {
			on := func(b block) bool { return b.from <= line && line <= b.to }
			if !slices.ContainsFunc(blocks[file], on) {
				continue // a comment, a declaration or a blank line
			}
			total++
			if slices.ContainsFunc(blocks[file], func(b block) bool { return on(b) && b.hit }) {
				covered++
			} else {
				missed = append(missed, fmt.Sprintf("%s:%d", file, line))
			}
		}
	}
	return covered, total, missed
}
