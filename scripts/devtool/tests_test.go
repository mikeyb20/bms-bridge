package main

import (
	"regexp"
	"strings"
	"testing"
)

func TestVerifyFailsWhenNoTestCarriesTheID(t *testing.T) {
	s := newScratch(t)
	s.commit("tool", map[string]string{"cmd/x/main.go": "package main\n\nfunc main() {}\n"})
	wantErr(t, s.verify([]string{"W-999"}), "no test for W-999")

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

	// A skipped test ran nothing, so it proves nothing.
	s.write(map[string]string{"a/a_test.go": `package a

import "testing"

func TestW999_One(t *testing.T) { t.Skip("later") }
`})
	wantErr(t, s.verify([]string{"W-999"}), "no test for W-999")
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
}

func TestPatternStopsAtTheNumber(t *testing.T) {
	re := regexp.MustCompile(testPattern("W-01"))
	for name, want := range map[string]bool{"TestW01": true, "TestW01_X": true, "TestW012_X": false, "TestAC01": false} {
		if re.MatchString(name) != want {
			t.Errorf("%s matched = %v, want %v", name, !want, want)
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
