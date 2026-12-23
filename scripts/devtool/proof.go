package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// testKey names one top-level test: package directory and function.
type testKey struct{ dir, name string }

// proofCheck runs every test this branch adds or changes against main's code.
// Each must fail there: a test that already passes proves nothing about the
// change. A package that doesn't compile against main counts as failing,
// because its tests use something this branch adds.
func (a *app) proofCheck([]string) error {
	files, err := a.changedFiles()
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(files, isBehaviour) {
		a.printf("no Go or SQL code changed, so there is nothing to prove\n")
		return nil
	}
	if why, err := a.waived("proof"); err != nil {
		return err
	} else if why != "" {
		a.printf("waived in the fence: %s\n", why)
		return nil
	}
	head, err := testFuncs(a.dir, files)
	if err != nil {
		return err
	}
	return a.atBase(func(base *app) error {
		dirs := map[string]bool{}
		for k := range head {
			dirs[k.dir] = true
		}
		before, err := testFuncsIn(base.dir, dirs)
		if err != nil {
			return err
		}
		byDir := map[string][]string{}
		for k, src := range head {
			if before[k] != src {
				byDir[k.dir] = append(byDir[k.dir], k.name)
			}
		}
		if len(byDir) == 0 {
			return fmt.Errorf("code changed but no test was added or changed: add one that fails on main, or waive with a reason in the fence")
		}
		if err := overlayTests(a, base, files); err != nil {
			return err
		}
		return a.proveAll(base, byDir)
	})
}

func (a *app) proveAll(base *app, byDir map[string][]string) error {
	var bad []string
	for _, dir := range sortedKeys(byDir) {
		names := byDir[dir]
		slices.Sort(names)
		args := []string{"-run", "^(" + strings.Join(names, "|") + ")$", "./" + dir}
		onBase, baseErr := base.goTest("proof-base", args...)
		onHead, err := a.goTest("proof-head", args...)
		if err != nil {
			return fmt.Errorf("the new tests fail on this branch: %w", err)
		}
		for _, n := range names {
			has := func(list []string) bool {
				return slices.ContainsFunc(list, func(t string) bool { return strings.HasSuffix(t, "."+n) })
			}
			switch {
			case !has(onHead.passed):
				bad = append(bad, dir+"."+n+" did not run on this branch")
			case has(onBase.passed):
				bad = append(bad, dir+"."+n+" already passes on main")
			case has(onBase.skipped):
				bad = append(bad, dir+"."+n+" is skipped on main")
			case has(onBase.failed):
				a.printf("  proven %s.%s: fails on main, passes here\n", dir, n)
			case baseErr != nil:
				a.printf("  proven %s.%s: doesn't compile on main, passes here\n", dir, n)
			default:
				bad = append(bad, dir+"."+n+" did not run on main")
			}
		}
	}
	if len(bad) > 0 {
		return fmt.Errorf("not proof:\n  %s", strings.Join(bad, "\n  "))
	}
	return nil
}

// isBehaviour reports files whose change needs a test: product and tool code.
func isBehaviour(file string) bool {
	ext := path.Ext(file)
	return (ext == ".go" || ext == ".sql") && !isTest(file)
}

var testNameRE = regexp.MustCompile(`^(Test|Fuzz)([^a-z]|$)`)

// testFuncs returns the source of each test function in the given files.
// Files that no longer exist are skipped: they were deleted.
func testFuncs(root string, files []string) (map[testKey]string, error) {
	out := map[testKey]string{}
	for _, file := range files {
		if !strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(filepath.Join(root, file))
		if os.IsNotExist(err) {
			continue
		} else if err != nil {
			return nil, err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, file, src, 0)
		if err != nil {
			return nil, err
		}
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if ok && fn.Recv == nil && testNameRE.MatchString(fn.Name.Name) && fn.Name.Name != "TestMain" {
				out[testKey{path.Dir(file), fn.Name.Name}] = string(src[fset.Position(fn.Pos()).Offset:fset.Position(fn.End()).Offset])
			}
		}
	}
	return out, nil
}

// testFuncsIn reads every test file of the given package directories, so a
// test that only moved between files doesn't count as new.
func testFuncsIn(root string, dirs map[string]bool) (map[testKey]string, error) {
	var files []string
	for dir := range dirs {
		names, err := filepath.Glob(filepath.Join(root, dir, "*_test.go"))
		if err != nil {
			return nil, err
		}
		for _, n := range names {
			files = append(files, path.Join(dir, filepath.Base(n)))
		}
	}
	return testFuncs(root, files)
}

// overlayTests puts this branch's version of every changed test file into the
// base tree, deletions included.
func overlayTests(a, base *app, files []string) error {
	for _, file := range files {
		if !isTest(file) {
			continue
		}
		dst := filepath.Join(base.dir, file)
		data, err := os.ReadFile(filepath.Join(a.dir, file))
		if os.IsNotExist(err) {
			if err := os.Remove(dst); err != nil && !os.IsNotExist(err) {
				return err
			}
			continue
		} else if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(dst, data, 0o644); err != nil {
			return err
		}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
