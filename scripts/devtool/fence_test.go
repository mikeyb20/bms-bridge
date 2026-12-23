package main

import "testing"

func TestFenceCheckOnABranch(t *testing.T) {
	s := newScratch(t)
	s.must("switch", "--quiet", "-c", "w-012-belt")
	s.commit("work", map[string]string{"a/a.go": "package a\n", "a/a_test.go": "package a\n"})
	wantErr(t, s.fenceCheck(nil), "no fence for W-012")

	s.commit("fence", map[string]string{".fences/W-012": "size: XS\na/a_test.go\n"})
	wantErr(t, s.fenceCheck(nil), "outside the fence", "a/a.go")

	s.commit("amend", map[string]string{".fences/W-012": "size: XS\na/a_test.go\na/a.go # the fix\n"})
	if err := s.fenceCheck(nil); err != nil {
		t.Fatal(err)
	}

	// Moving a file out of the fence shows up as its new path.
	s.must("mv", "a/a.go", "moved.go")
	s.must("commit", "--quiet", "-m", "move")
	wantErr(t, s.fenceCheck(nil), "moved.go")
}

func TestFenceCheckSeesUncommittedWork(t *testing.T) {
	s := newScratch(t)
	s.must("switch", "--quiet", "-c", "claude/W-012-belt")
	s.commit("fence", map[string]string{".fences/W-012": "size: XS\na/a.go\n"})
	if err := s.fenceCheck(nil); err != nil {
		t.Fatal(err)
	}
	s.write(map[string]string{"untracked.go": "package r\n"})
	wantErr(t, s.fenceCheck(nil), "untracked.go")
	s.must("add", "untracked.go")
	wantErr(t, s.fenceCheck(nil), "untracked.go")
}

func TestBranchWithoutAnItem(t *testing.T) {
	s := newScratch(t)
	s.must("switch", "--quiet", "-c", "tidy")
	s.commit("docs", map[string]string{"docs/x.md": "x"})
	if err := s.fenceCheck(nil); err != nil {
		t.Fatalf("docs only: %v", err)
	}
	s.commit("code", map[string]string{"a/a.go": "package a\n"})
	wantErr(t, s.fenceCheck(nil), "names no item")
	s.must("branch", "--quiet", "-m", "gate-pin")
	if err := s.fenceCheck(nil); err != nil {
		t.Fatalf("gate branch: %v", err)
	}
}

func TestFenceRules(t *testing.T) {
	for name, c := range map[string]struct {
		fence string
		files []string
		err   string
	}{
		"no size":            {"a/b.go", nil, "size"},
		"no paths":           {"size: S", nil, "lists no paths"},
		"everything":         {"size: M\n**", nil, "too wide"},
		"whole top folder":   {"size: M\ninternal/**", nil, "too wide"},
		"class wildcard":     {"size: M\n[a-z]*/x.go", nil, "too wide"},
		"narrow folder":      {"size: M\ninternal/alarm/**", []string{"internal/alarm/x/y.go"}, ""},
		"prefix is not in":   {"size: M\ninternal/alarm/**", []string{"internal/alarms/y.go"}, "outside"},
		"star stops at /":    {"size: M\ninternal/alarm/*", []string{"internal/alarm/x/y.go"}, "outside"},
		"over the S cap":     {"size: S\na/b/*", []string{"a/b/1.go", "a/b/2.go", "a/b/3.go", "a/b/4.go"}, "at most 3"},
		"tests, docs free":   {"size: XS\na/b/*", []string{"a/b/1.go", "a/b/1_test.go", "a/b/README.md"}, ""},
		"always allowed":     {"size: XS\na/b/1.go", []string{"NEXT.md", "go.sum", ".fences/W-1", ".claude/plans/W-1.md"}, ""},
		"other item's fence": {"size: XS\na/b/1.go", []string{".fences/W-2"}, "outside"},
	} {
		f, err := parseFence(c.fence)
		if err == nil {
			err = f.check("W-1", c.files)
		}
		if c.err == "" && err != nil {
			t.Errorf("%s: %v", name, err)
		} else if c.err != "" {
			t.Run(name, func(t *testing.T) { wantErr(t, err, c.err) })
		}
	}
}
