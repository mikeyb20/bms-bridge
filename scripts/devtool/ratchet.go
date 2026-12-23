package main

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

const (
	longFunction = 100 // lines
	dupWindow    = 10  // consecutive code lines
)

// layerRules are the import edges the architecture forbids: the bridge and
// cmms-mock share only small helpers, and drivers know nothing of what uses them.
var layerRules = []struct{ from, to, why string }{
	{"cmms/", "cmd/", "libraries never import commands"},
	{"internal/", "cmd/", "libraries never import commands"},
	{"internal/", "cmms/", "the bridge talks to the CMMS over HTTP only"},
	{"cmms/", "internal/driver", "the CMMS never touches equipment"},
	{"cmms/", "internal/config", "the CMMS knows nothing of device maps"},
	{"cmms/", "internal/poller", "the CMMS never touches equipment"},
	{"cmms/", "internal/pointstore", "the CMMS sees webhooks, not points"},
	{"internal/driver", "internal/config", "drivers sit below configuration"},
	{"internal/driver", "internal/poller", "drivers sit below polling"},
	{"internal/driver", "internal/pointstore", "drivers sit below the point store"},
}

// debt maps each metric to where it occurs. All are caps except test_count.
type debt map[string][]string

const testCount = "test_count"

var debtMetrics = []string{"dup_windows", "dup_private_names", "boundary_violations",
	"long_functions", "untracked_todos", "skipped_tests", testCount}

var (
	todoRE    = regexp.MustCompile(`\b(TODO|FIXME)\b`)
	trackedRE = regexp.MustCompile(`\b(W|ER|M|Q|D)-[A-Z0-9-]*\d`)
	skipCalls = map[string]bool{"Skip": true, "Skipf": true, "SkipNow": true}
)

// ratchet compares this branch's debt with main's. Nothing may get worse: old
// debt is frozen, and every improvement becomes the new limit when it merges.
func (a *app) ratchet([]string) error {
	now, err := measureDebt(a.dir)
	if err != nil {
		return err
	}
	return a.atBase(func(base *app) error {
		before, err := measureDebt(base.dir)
		if err != nil {
			return err
		}
		for _, m := range debtMetrics {
			a.printf("  %-20s %4d (main %d)\n", m, len(now[m]), len(before[m]))
		}
		worse := compareDebt(before, now)
		if len(worse) == 0 {
			return nil
		}
		if why, err := a.waived("ratchet"); err != nil {
			return err
		} else if why != "" {
			a.printf("worse, but waived in the fence: %s\n", why)
			return nil
		}
		return fmt.Errorf("worse than main:\n  %s", strings.Join(worse, "\n  "))
	})
}

func compareDebt(before, now debt) []string {
	var worse []string
	for _, m := range debtMetrics {
		more, fewer := minus(now[m], before[m]), minus(before[m], now[m])
		switch {
		case m == testCount && len(now[m]) < len(before[m]):
			worse = append(worse, "test_count fell; gone: "+strings.Join(fewer, ", "))
		case m != testCount && len(now[m]) > len(before[m]):
			worse = append(worse, m+" rose; new: "+strings.Join(more, ", "))
		}
	}
	return worse
}

func minus(a, b []string) []string {
	return slices.DeleteFunc(slices.Clone(a), func(s string) bool { return slices.Contains(b, s) })
}

func measureDebt(root string) (debt, error) {
	d := debt{}
	windows := map[string][]string{}
	private := map[string][]string{} // package-level private functions by name
	out, err := output(root, "git", "ls-files", "-z", "--cached", "--others", "--exclude-standard", "--", "*.go")
	if err != nil {
		return nil, err
	}
	for _, file := range splitNUL(out) {
		src, err := os.ReadFile(filepath.Join(root, file))
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		if err := measureFile(root, d, windows, private, file, src); err != nil {
			return nil, err
		}
	}
	for _, where := range windows {
		if len(where) > 1 {
			d["dup_windows"] = append(d["dup_windows"], strings.Join(where, " = "))
		}
	}
	for name, files := range private {
		if len(files) > 1 {
			d["dup_private_names"] = append(d["dup_private_names"], name+" in "+strings.Join(files, " and "))
		}
	}
	for _, list := range d {
		slices.Sort(list)
	}
	return d, nil
}

func measureFile(root string, d debt, windows, private map[string][]string, file string, src []byte) error {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, file, src, parser.ParseComments)
	if err != nil {
		return err
	}
	add := func(metric, what string) { d[metric] = append(d[metric], file+": "+what) }
	for _, im := range f.Imports {
		_, to, inModule := strings.Cut(strings.Trim(im.Path.Value, `"`), "bms-bridge/")
		for _, r := range layerRules {
			if inModule && strings.HasPrefix(file, r.from) && strings.HasPrefix(to, r.to) {
				add("boundary_violations", "imports "+to+" ("+r.why+")")
			}
		}
	}
	// Product code that imports the test helpers would ship code the other
	// guards treat as a test.
	if !isTest(file) && slices.ContainsFunc(f.Imports, func(im *ast.ImportSpec) bool {
		return strings.Contains(strings.Trim(im.Path.Value, `"`)+"/", "/"+testHelpers)
	}) {
		add("boundary_violations", "imports test helpers")
	}
	for _, group := range f.Comments {
		for _, c := range group.List {
			if todoRE.MatchString(c.Text) && !trackedRE.MatchString(c.Text) {
				add("untracked_todos", c.Text)
			}
		}
	}
	isTestFile := strings.HasSuffix(file, "_test.go")
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && isTestFile {
			if sel, ok := call.Fun.(*ast.SelectorExpr); ok && skipCalls[sel.Sel.Name] {
				add("skipped_tests", fmt.Sprintf("line %d", fset.Position(call.Pos()).Line))
			}
		}
		return true
	})
	compiled, err := build.Default.MatchFile(filepath.Join(root, path.Dir(file)), path.Base(file))
	if err != nil {
		return err
	}
	for _, decl := range f.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok {
			continue
		}
		name := fn.Name.Name
		if fset.Position(fn.End()).Line-fset.Position(fn.Pos()).Line+1 > longFunction {
			add("long_functions", name)
		}
		if isTestFile {
			// A build tag or an odd file name can switch a test off silently.
			if compiled && !ignoredDir(file) && fn.Recv == nil && testNameRE.MatchString(name) && name != "TestMain" {
				add(testCount, name)
			}
		} else if fn.Recv == nil && !fn.Name.IsExported() && name != "main" && name != "init" {
			private[name] = append(private[name], file)
		}
	}
	var code []string // lines without comments, blanks and lone brackets
	var at []int
	for i, line := range strings.Split(string(src), "\n") {
		line, _, _ = strings.Cut(line, "//")
		if line = strings.TrimSpace(line); strings.Trim(line, "{}(), ") != "" {
			code, at = append(code, line), append(at, i+1)
		}
	}
	if isTestFile {
		return nil // test tables repeat on purpose
	}
	for i := 0; i+dupWindow <= len(code); i++ {
		w := strings.Join(code[i:i+dupWindow], "\n")
		windows[w] = append(windows[w], fmt.Sprintf("%s:%d", file, at[i]))
	}
	return nil
}

// ignoredDir reports folders `go test ./...` never looks into.
func ignoredDir(file string) bool {
	for _, seg := range strings.Split(path.Dir(file), "/") {
		if seg == "testdata" || (seg != "." && (seg[0] == '.' || seg[0] == '_')) {
			return true
		}
	}
	return false
}
