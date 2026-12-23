package main

import (
	"slices"
	"strings"
	"testing"
)

const fixTest = `package a

import "testing"

func TestW012_Two(t *testing.T) {
	if Two() != 2 {
		t.Fatal("no")
	}
}
`

// onBranch starts an item branch whose fence allows package a.
func onBranch(t *testing.T, fence string) scratch {
	s := newScratch(t)
	s.commit("wrong Two and a test for One", map[string]string{
		"a/two.go":      "package a\n\nfunc Two() int { return 3 }\n",
		"a/one_test.go": "package a\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) {\n\tif One() != 1 {\n\t\tt.Fatal(\"no\")\n\t}\n}\n",
	})
	s.must("push", "--quiet", "origin", "main")
	s.must("switch", "--quiet", "-c", "w-012-two")
	s.commit("fence", map[string]string{".fences/W-012": "size: S\na/two.go\na/two_test.go\na/one_test.go\n" + fence})
	return s
}

var fixTwo = map[string]string{"a/two.go": "package a\n\nfunc Two() int { return 2 }\n"}

func TestProofCheck(t *testing.T) {
	s := onBranch(t, "")
	if err := s.proofCheck(nil); err != nil {
		t.Fatalf("no code changed yet: %v", err)
	}
	s.commit("fix without a test", fixTwo)
	wantErr(t, s.proofCheck(nil), "no test was added or changed")

	s.commit("test", map[string]string{"a/two_test.go": fixTest})
	if err := s.guards(nil); err != nil {
		t.Fatalf("a proven fix: %v\n%s", err, s.log)
	}

	s.commit("a test that proves nothing", map[string]string{
		"a/two_test.go": fixTest + "\nfunc TestAlwaysTrue(t *testing.T) {}\n"})
	wantErr(t, s.proofCheck(nil), "a.TestAlwaysTrue already passes on main")

	s.commit("a test that never runs", map[string]string{
		"a/two_test.go": strings.Replace(fixTest, "if Two", "t.Skip()\n\tif Two", 1)})
	wantErr(t, s.proofCheck(nil), "did not run on this branch")

	// Uses a function main doesn't have: can't compile there, so it proves.
	s.commit("new function", map[string]string{
		"a/two.go":      "package a\n\nfunc Two() int { return 2 }\n\nfunc Three() int { return 3 }\n",
		"a/two_test.go": strings.ReplaceAll(fixTest, "Two() != 2", "Three() != 3")})
	if err := s.proofCheck(nil); err != nil {
		t.Fatalf("test of a new function: %v", err)
	}
	if out := s.must("worktree", "list"); strings.Count(out, "\n") != 0 {
		t.Errorf("temporary worktree left behind:\n%s", out)
	}
}

func TestMovedTestIsNotNew(t *testing.T) {
	s := onBranch(t, "")
	old := s.must("show", "HEAD:a/one_test.go") + "\n"
	s.must("rm", "--quiet", "a/one_test.go")
	s.commit("move", map[string]string{"a/moved_test.go": old, "a/two.go": fixTwo["a/two.go"]})
	wantErr(t, s.proofCheck(nil), "no test was added or changed")
}

func TestCommentOnlyChangeNeedsNoProof(t *testing.T) {
	s := onBranch(t, "")
	s.commit("comment", map[string]string{"a/two.go": "package a\n\n// Two is wrong on purpose.\nfunc Two() int { return 3 }\n"})
	if err := s.proofCheck(nil); err != nil {
		t.Fatal(err)
	}
	s.commit("build line", map[string]string{"a/two.go": "//go:build linux\n\npackage a\n\nfunc Two() int { return 3 }\n"})
	wantErr(t, s.proofCheck(nil), "no test was added")
}

func TestPanicOnMainIsNotProofForItsNeighbours(t *testing.T) {
	s := onBranch(t, "")
	s.commit("fix", map[string]string{"a/two.go": fixTwo["a/two.go"], "a/two_test.go": `package a

import "testing"

func TestW012_A(t *testing.T) {
	if Two() != 2 {
		panic("wrong")
	}
}
func TestW012_B(t *testing.T) {}
`})
	wantErr(t, s.proofCheck(nil), "a.TestW012_B already passes on main")

	s.commit("paused when the binary dies", map[string]string{"a/two_test.go": strings.Replace(
		s.must("show", "HEAD:a/two_test.go"), "_B(t *testing.T) {}", "_B(t *testing.T) { t.Parallel() }", 1)})
	wantErr(t, s.proofCheck(nil), "a.TestW012_B already passes on main")
}

func TestTwoPanicsOnMainAreBothProof(t *testing.T) {
	s := onBranch(t, "")
	body := "(t *testing.T) {\n\tif Two() != 2 {\n\t\tpanic(\"wrong\")\n\t}\n}\n"
	s.commit("fix", map[string]string{"a/two.go": fixTwo["a/two.go"],
		"a/two_test.go": "package a\n\nimport \"testing\"\n\nfunc TestW012_A" + body + "\nfunc TestW012_B" + body})
	if err := s.proofCheck(nil); err != nil {
		t.Fatal(err)
	}
}

func TestNewCaseInASharedTableIsProof(t *testing.T) {
	s := newScratch(t)
	table := func(cases string) string {
		return "package c\n\nimport \"testing\"\n\nvar cases = map[string]bool{" + cases + "}\n\nfunc TestOK(t *testing.T) {\n" +
			"\tfor in, want := range cases {\n\t\tif OK(in) != want {\n\t\t\tt.Error(in)\n\t\t}\n\t}\n}\n"
	}
	s.commit("c", map[string]string{"c/c.go": "package c\n\nfunc OK(s string) bool { return s != \"\" }\n", "c/c_test.go": table(`"": false`)})
	s.must("push", "--quiet", "origin", "main")
	s.must("switch", "--quiet", "-c", "w-012-c")
	stricter := "package c\n\nfunc OK(s string) bool { return s != \"\" && s != \"x\" }\n"
	s.commit("no real case", map[string]string{"c/c.go": stricter, "c/c_test.go": table(`"": false, "y": true`)})
	wantErr(t, s.proofCheck(nil), "fails on main")
	s.commit("a real one", map[string]string{"c/c_test.go": table(`"": false, "x": false`)})
	if err := s.proofCheck(nil); err != nil {
		t.Fatal(err)
	}
}

func TestSharedTestHelpers(t *testing.T) {
	s := onBranch(t, "")
	s.commit("helper", map[string]string{"internal/testutil/eq.go": "package testutil\n\nfunc Eq(a, b int) bool { return a == b }\n"})
	if err := s.proofCheck(nil); err != nil {
		t.Errorf("a helper needs no proof: %v", err)
	}
	if err := s.diffCoverage(nil); err != nil {
		t.Errorf("a helper needs no coverage: %v", err)
	}
	s.commit("ship it", map[string]string{"a/use.go": "package a\n\nimport \"example.invalid/r/internal/testutil\"\n\nvar _ = testutil.Eq\n"})
	wantErr(t, s.ratchet(nil), "boundary_violations rose", "a/use.go")
}

func TestChangedTestDataIsProof(t *testing.T) {
	s := newScratch(t)
	files := map[string]string{
		"c/c.go": "package c\n\nfunc OK(s string) bool { return s != \"\" }\n",
		"c/c_test.go": "package c\n\nimport (\n\t\"os\"\n\t\"testing\"\n)\n\nfunc TestBad(t *testing.T) {\n\tb, _ := os.ReadFile(\"testdata/bad\")\n" +
			"\tif OK(string(b)) {\n\t\tt.Fatal(\"accepted\")\n\t}\n}\n",
		"c/testdata/bad": ""}
	s.commit("c", files)
	s.must("push", "--quiet", "origin", "main")
	s.must("switch", "--quiet", "-c", "w-012-c")
	s.commit("stricter", map[string]string{"c/c.go": "package c\n\nfunc OK(s string) bool { return s != \"\" && s != \"x\" }\n", "c/testdata/bad": "x"})
	if err := s.proofCheck(nil); err != nil {
		t.Fatalf("%v\n%s", err, s.log)
	}
	s.commit("data that shows nothing", map[string]string{"c/testdata/bad": "", "c/testdata/other": "y"})
	wantErr(t, s.proofCheck(nil), "fails on main")
}

func TestWaivers(t *testing.T) {
	s := onBranch(t, "waive: proof - refactor\nwaive: coverage - refactor\nwaive: ratchet - test moved to W-013\n")
	s.must("rm", "--quiet", "a/one_test.go")
	s.commit("fix", fixTwo)
	if err := s.guards(nil); err != nil {
		t.Fatalf("everything waived: %v\n%s", err, s.log)
	}
	for _, bad := range []string{"waive: proof", "waive: fence - no", "waive: proof - "} {
		if _, err := parseFence("size: S\na/b.go\n" + bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDiffCoverage(t *testing.T) {
	s := onBranch(t, "")
	s.commit("untested", map[string]string{"a/two.go": "package a\n\nfunc Two() int { return 2 }\n\nfunc Dead() int {\n\tx := 1\n\tx++\n\treturn x\n}\n",
		"a/two_test.go": fixTest})
	wantErr(t, s.diffCoverage(nil), "not covered:\n  a/two.go:")
	s.commit("tested", map[string]string{"a/two_test.go": fixTest + "\nfunc TestDead(t *testing.T) { Dead() }\n"})
	if err := s.diffCoverage(nil); err != nil {
		t.Fatal(err)
	}
}

func TestCoverageCantBeHidden(t *testing.T) {
	const dead = "\n\nfunc Dead() int {\n\tx := 1\n\tx++\n\treturn x\n}\n"
	s := onBranch(t, "")
	s.commit("attributes", map[string]string{"a/.gitattributes": "*.go -diff\n", "a/two.go": "package a" + dead})
	wantErr(t, s.diffCoverage(nil), "a/two.go:")
	s.commit("test folder", map[string]string{"a/two.go": "package a\n", "a/testdata/eng/eng.go": "package eng" + dead})
	wantErr(t, s.diffCoverage(nil), "a/testdata/eng/eng.go", "move the code")
	wantErr(t, s.proofCheck(nil), "no test was added")
}

func TestChangedLines(t *testing.T) {
	got := changedLines("diff --git a/x.go b/x.go\n--- a/x.go\n+++ b/x.go\n@@ -1 +1,2 @@ func\n+a\n+++ b/fake.go\n@@ -9,2 +10,0 @@\n-gone\n@@ -20 +21 @@\n+z\n" +
		"diff --git a/y.go b/y.go\n--- a/y.go\n+++ /dev/null\n@@ -1,3 +0,0 @@\n-gone\n")
	if len(got) != 1 || !slices.Equal(got["x.go"], []int{1, 2, 21}) {
		t.Errorf("changed lines = %v", got)
	}
}

func TestSimCheck(t *testing.T) {
	s := newScratch(t)
	// Written with @ for a colon and ~ for a dot, or sim-check would refuse
	// this very file.
	real := strings.NewReplacer("@", ":", "~", ".").Replace
	ok := "endpoint:\n  address: \"faultbox:1502\"\npoints:\n  - {source: {table: input, address: 100}}\n"
	s.commit("demo", map[string]string{"configs/demo/ahu.yaml": ok, "docs/x.md": real("10~0~0~7@502"),
		"configs/demo/ok.yaml": "at: 12:30:45\nmac: 00:1b:44:11:3a:b7\nv6: \"[::1]:502\"\ndoc: 2001:db8::7\n"})
	if err := s.simCheck(nil); err != nil {
		t.Fatal(err)
	}
	for file, body := range map[string]string{
		"configs/demo/real.yaml":  "endpoint: {address: 192~168~1~20@5020}\n",
		"a/testdata/x.yaml":       "address: 'plc.building.lan@502'\n",
		"a/dial_test.go":          "package a\n\nvar addr = \"10~1~2~3@47808\"\n",
		"docker-compose.demo.yml": "command: [-route, \":1502=chiller-7@502\"]\n",
		"compose.yaml":            "command: [-route, \":1502=chiller-7@502\"]\n",
		"configs/demo/under.yaml": "endpoint: {address: plant_gw@502}\n",
		"configs/demo/json.yaml":  "\"address\": \"plant@5020\"\n",
		"configs/demo/v6.yaml":    "host: \"[fd00@@5]\"\n",
		"configs/demo/v6b.yaml":   "host: fd00@@5\n",
		"b/v6_test.go":            "package b\n\nvar ip = \"fe80@@1@2\"\n",
		"b/struct_test.go":        "package b\n\nvar e = E{Address: \"plc-7~lan@5020\"}\n",
		"b/join_test.go":          "package b\n\nvar host, port = \"10~1~2~3\", \"502\"\n",
		"internal/testutil/x.go":  "package testutil\n\nconst a = \"10~1~2~3@5020\"\n",
	} {
		s.write(map[string]string{file: real(body)}) // not even committed
		wantErr(t, s.simCheck(nil), file)
		s.must("clean", "--quiet", "-f", "-d", "--", file)
	}
}

func TestRatchet(t *testing.T) {
	s := onBranch(t, "")
	if err := s.ratchet(nil); err != nil {
		t.Fatal(err)
	}
	s.must("rm", "--quiet", "a/one_test.go")
	s.commit("lose a test", nil)
	wantErr(t, s.ratchet(nil), "test_count fell", "TestOne")

	s.commit("swap it for a skipped one", map[string]string{"a/one_test.go": "package a\n\nimport \"testing\"\n\nfunc TestOne(t *testing.T) { t.Skip(\"flaky\") }\n"})
	wantErr(t, s.ratchet(nil), "skipped_tests rose")
}

func TestSwitchedOffTestCountsAsLost(t *testing.T) {
	s := onBranch(t, "")
	src := s.must("show", "HEAD:a/one_test.go") + "\n"
	s.commit("switch it off", map[string]string{"a/one_test.go": "//go:build never\n\n" + src})
	wantErr(t, s.ratchet(nil), "test_count fell")
}

func TestMeasureDebt(t *testing.T) {
	s := newScratch(t)
	body := strings.Repeat("\tx = x*3 + 1\n", 2) + "\ty := x\n\tz := y\n\tx += z\n\tx -= 2\n\tx *= 5\n\ty--\n\tz++\n\tx = y + z\n\treturn x\n"
	fn := func(name string) string { return "func " + name + "(x int) int {\n" + body + "}\n" }
	s.commit("debt", map[string]string{
		"cmms/api/x.go": "package api\n\nimport _ \"github.com/mikeyb20/bms-bridge/internal/driver/modbus\"\n\n" + fn("helper"),
		"b/b.go":        "package b\n\n" + fn("helper"),
		"b/long.go":     "package b\n\n// TODO split this\n// TODO(W-012) tracked\nfunc Long() {\n" + strings.Repeat("\n", longFunction) + "}\n",
	})
	d, err := measureDebt(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	for metric, want := range map[string]int{"dup_private_names": 1, "boundary_violations": 1, "long_functions": 1,
		"untracked_todos": 1, "skipped_tests": 0, testCount: 0} {
		if len(d[metric]) != want {
			t.Errorf("%s = %v, want %d", metric, d[metric], want)
		}
	}
	if len(d["dup_windows"]) == 0 {
		t.Error("the copied function body was not found")
	}
}
