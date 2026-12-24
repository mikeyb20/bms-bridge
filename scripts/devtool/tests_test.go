package main

import (
	"regexp"
	"strings"
	"testing"
)

func TestVerifyFailsWhenNoTestCarriesTheID(t *testing.T) {
	s := newScratch(t)
	s.commit("tool", map[string]string{"cmd/x/main.go": "package main\n\nfunc main() {}\n"})
	wantErr(t, s.verify([]string{"W-999"}), "no test carries W-999")

	s.write(map[string]string{"a/a_test.go": `package a

import "testing"

func TestW999_One(t *testing.T) { if One() != 1 { t.Fatal("no") } }
`})
	if err := s.verify([]string{"w-999"}); err != nil {
		t.Fatalf("verify with a matching test: %v\n%s", err, s.log)
	}
	if !strings.Contains(s.log.String(), "WARN the tree is dirty") {
		t.Error("verify did not warn about the uncommitted test")
	}

	// A skipped test ran nothing, so it proves nothing, even next to one that passed.
	s.write(map[string]string{"a/a_test.go": `package a

import "testing"

func TestW999_One(t *testing.T) {}
func TestW999_Two(t *testing.T) { t.Run("case", func(t *testing.T) { t.Skip("later") }) }
`})
	wantErr(t, s.verify([]string{"W-999"}), "not proven", "TestW999_Two/case")
}

func TestGoTestReportsFailuresAndBuildErrors(t *testing.T) {
	s := newScratch(t)
	s.write(map[string]string{"a/a_test.go": `package a

import "testing"

func TestBad(t *testing.T) { t.Fatal("the reason") }
`})
	run, err := s.goTest("x", "./...")
	wantErr(t, err, "go test")
	if len(run.failed) != 1 || !strings.Contains(s.log.String(), "the reason") {
		t.Errorf("failed = %v, log = %s", run.failed, s.log)
	}
	s.log.Reset()
	s.write(map[string]string{"a/a_test.go": "package a\n\nvar x int = \"no\"\n"})
	_, err = s.goTest("x", "./...")
	wantErr(t, err, "go test")
	if !strings.Contains(s.log.String(), "a_test.go:3") {
		t.Errorf("build error not shown: %s", s.log)
	}
	// A binary that dies mid-test never reports that test; its output is the reason.
	s.log.Reset()
	s.write(map[string]string{"a/a_test.go": `package a

import ("log"; "testing")

func TestDies(t *testing.T) { log.Fatal("the cause") }
`})
	run, err = s.goTest("x", "./...")
	wantErr(t, err, "go test")
	if len(run.failed) != 1 || !strings.Contains(s.log.String(), "the cause") {
		t.Errorf("failed = %v, log = %s", run.failed, s.log)
	}
}

func TestPatternStopsAtTheNumber(t *testing.T) {
	for _, c := range []struct {
		id, name string
		want     bool
	}{
		{"W-01", "TestW01", true}, {"W-01", "TestW01_X", true}, {"W-01", "FuzzW01", true},
		{"W-01", "TestLink_W01", true}, {"W-01", "TestW012_X", false}, {"W-01", "TestAC01", false},
		{"F-13", "TestNF13_X", false},
	} {
		if got := regexp.MustCompile(testPattern(c.id)).MatchString(c.name); got != c.want {
			t.Errorf("%s matches %s = %v, want %v", c.id, c.name, got, c.want)
		}
	}
}

func TestDispatch(t *testing.T) {
	s := newScratch(t)
	for _, c := range []struct {
		args []string
		code int
		says string
	}{
		{nil, 0, "fence-check"},
		{[]string{"nope"}, 2, "unknown command"},
		{[]string{"verify"}, 1, "needs an ID"},
		{[]string{"verify", "12"}, 1, "is not an ID"},
		{[]string{"fence-check"}, 0, "ok   fence-check"},
	} {
		s.log.Reset()
		if code := s.dispatch(c.args); code != c.code || !strings.Contains(s.log.String(), c.says) {
			t.Errorf("dev %v: exit %d, output %q; want exit %d mentioning %q", c.args, code, s.log, c.code, c.says)
		}
	}
}
