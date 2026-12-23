package main

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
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
// because its tests use something this branch adds. Changed test data or a
// changed table of cases proves the change too, when an existing test of its
// package fails on main with it.
func (a *app) proofCheck([]string) error {
	files, err := a.changedFiles()
	if err != nil {
		return err
	}
	if changed, err := a.behaviourChanged(files); err != nil {
		return err
	} else if !changed {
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
		dirs, dataDirs := map[string]bool{}, map[string]bool{}
		for k := range head {
			dirs[k.dir] = true
		}
		for _, f := range files {
			if dir, _, ok := strings.Cut(f, "/testdata/"); ok {
				dataDirs[dir] = true
			}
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
		for _, f := range files {
			if dir := path.Dir(f); strings.HasSuffix(f, "_test.go") && byDir[dir] == nil {
				dataDirs[dir] = true // no test function changed, so a table or a helper did
			}
		}
		if err := overlayTests(a, base, files); err != nil {
			return err
		}
		proven, err := a.proveAll(base, byDir)
		if err != nil {
			return err
		}
		for _, dir := range sortedKeys(dataDirs) {
			ok, err := a.dataProves(base, dir)
			if err != nil {
				return err
			}
			proven = proven || ok
		}
		if !proven {
			return errors.New("code changed but no test was added or changed that fails on main: add one, or waive with a reason in the fence")
		}
		return nil
	})
}

// proveAll reports whether at least one test was proven, and fails if any of
// them proves nothing.
func (a *app) proveAll(base *app, byDir map[string][]string) (bool, error) {
	var bad []string
	for _, dir := range sortedKeys(byDir) {
		names := byDir[dir]
		slices.Sort(names)
		args := []string{"-run", "^(" + strings.Join(names, "|") + ")$", "./" + dir}
		onBase, err := base.goTest("proof-base", args...)
		if err != nil && onBase.crashed && len(names) > 1 {
			// A panic ends the whole binary, which says nothing about the other
			// tests in it, so each gets its own run.
			onBase = testRun{}
			for _, n := range names {
				one, _ := base.goTest("proof-base", "-run", "^"+n+"$", "./"+dir) // a failure is the point
				onBase.passed = append(onBase.passed, one.passed...)
				onBase.failed = append(onBase.failed, one.failed...)
				onBase.skipped = append(onBase.skipped, one.skipped...)
			}
		}
		onHead, err := a.goTest("proof-head", args...)
		if err != nil {
			return false, fmt.Errorf("the new tests fail on this branch: %w", err)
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
			case onBase.buildFailed:
				a.printf("  proven %s.%s: doesn't compile on main, passes here\n", dir, n)
			default:
				bad = append(bad, dir+"."+n+" did not run on main")
			}
		}
	}
	if len(bad) > 0 {
		return false, fmt.Errorf("not proof:\n  %s", strings.Join(bad, "\n  "))
	}
	return len(byDir) > 0, nil
}

// dataProves runs a package's tests on main with this branch's test data, and
// reports whether one fails there. That they pass here is the test job's work.
func (a *app) dataProves(base *app, dir string) (bool, error) {
	onBase, err := base.goTest("proof-base", "./"+dir)
	if err == nil || onBase.buildFailed {
		return false, nil // no news: the data alone changed nothing on main
	}
	for _, t := range onBase.failed {
		a.printf("  proven %s: fails on main with this branch's test files\n", t)
	}
	return len(onBase.failed) > 0, nil
}

// behaviourChanged reports whether code changed, not only its comments.
func (a *app) behaviourChanged(files []string) (bool, error) {
	ref, err := a.baseRef()
	if err != nil {
		return false, err
	}
	sha, err := a.git("merge-base", ref, "HEAD")
	if err != nil {
		return false, err
	}
	for _, f := range files {
		if !isBehaviour(f) {
			continue
		}
		before, errB := output(a.dir, "git", "show", sha+":"+f)
		after, errA := output(a.dir, "git", "show", "HEAD:"+f)
		if errA != nil || errB != nil || path.Ext(f) != ".go" {
			return true, nil // added, deleted, or not Go
		}
		if withoutComments(before) != withoutComments(after) {
			return true, nil
		}
	}
	return false, nil
}

// withoutComments returns the tokens of Go source without its comments, except
// //go: lines, which change how the code is built.
func withoutComments(src string) string {
	fset := token.NewFileSet()
	var s scanner.Scanner
	s.Init(fset.AddFile("", -1, len(src)), []byte(src), nil, scanner.ScanComments)
	var out strings.Builder
	for {
		_, tok, lit := s.Scan()
		switch {
		case tok == token.EOF:
			return out.String()
		case tok == token.COMMENT && !strings.HasPrefix(lit, "//go:"):
			continue
		case tok == token.SEMICOLON:
			lit = "" // written or implied by a line end
		}
		fmt.Fprintf(&out, "%s %s\n", tok, lit)
	}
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
