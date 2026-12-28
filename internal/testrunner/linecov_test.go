package testrunner_test

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/testrunner"
)

const coveredModule = `local M = {}

function M.sign(x)
  if x > 0 then
    return "pos"
  elseif x < 0 then
    return "neg"
  end
  return "zero"
end

function M.first(list)
  for _, v in ipairs(list) do
    if v then
      break
    end
  end
  try
    error("boom")
  catch e do
    M.last = e
  end
end

function M.never()
  local a = 1

  return a
end

return M
`

func missed(f testrunner.FileCoverage) []int {
	var out []int
	for _, l := range f.Lines {
		if l.Count == 0 {
			out = append(out, l.Line)
		}
	}
	return out
}

func cover(o *testrunner.Options) { o.Cover = true }

func TestCoverageReportsMissedLines(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, dir, "shapes.lsc", coveredModule)
	write(t, dir, "shapes_test.lsc", `
		local t = require("test")
		local m = require("shapes")
		t.test("sign", function() t.assert_eq(m.sign(1), "pos") end)
		t.test("first", function() m.first({ 1 }) end)
	`)

	sum, out := runIn(t, dir, cover)

	if !sum.OK() || len(sum.Coverage) != 1 {
		t.Fatalf("OK = %v, coverage = %+v\n%s", sum.OK(), sum.Coverage, out)
	}
	f := sum.Coverage[0]
	if f.Path != "shapes.lsc" {
		t.Errorf("Path = %q, want shapes.lsc", f.Path)
	}
	if got, want := missed(f), []int{6, 7, 9, 26, 28}; !reflect.DeepEqual(got, want) {
		t.Errorf("missed = %v, want %v", got, want)
	}
	if !strings.Contains(out, "missed 6-9, 26-28") || !strings.Contains(out, "total") {
		t.Errorf("report:\n%s", out)
	}
}

func TestCoverageMergesFilesAndCoroutines(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "shapes.lsc", coveredModule)
	write(t, dir, "a_test.lsc", `
		local m = require("shapes")
		m.sign(1)
		m.first({ 1 })
	`)
	write(t, dir, "b_test.lsc", `
		local m = require("shapes")
		m.sign(-1)
		m.sign(0)
		coroutine.wrap(function() m.never() end)()
	`)

	sum, out := runIn(t, dir, cover)

	if len(sum.Coverage) != 1 {
		t.Fatalf("coverage = %+v\n%s", sum.Coverage, out)
	}
	if got := missed(sum.Coverage[0]); got != nil {
		t.Errorf("missed = %v, want none", got)
	}
	if !strings.Contains(out, "100.0%") {
		t.Errorf("report:\n%s", out)
	}
}

func TestCoverageSkipsTestsDependenciesAndStrings(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, dir, "lua_modules/dep.lsc", "return 1")
	write(t, dir, "a_test.lsc", `
		require("dep")
		load("return 1", "fake.lsc")()
	`)

	sum, out := runIn(t, dir, cover)

	if len(sum.Coverage) != 0 || !strings.Contains(out, "no modules were loaded") {
		t.Errorf("coverage = %+v\n%s", sum.Coverage, out)
	}
}

func TestCoverProfileIsLCOV(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	write(t, dir, "lib/m.lsc", "local n = 0\nfor i = 1, 3 do\n  n = n + i\nend\nif n < 0 then\n  n = 0\nend\nreturn n\n")
	write(t, dir, "m_test.lsc", `dofile("lib/m.lsc")`)
	profile := filepath.Join(dir, "lcov.info")

	runIn(t, dir, func(o *testrunner.Options) { o.CoverProfile = profile })

	got, err := os.ReadFile(profile)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"SF:lib/m.lsc\n", "DA:3,3\n", "DA:6,0\n", "LF:6\nLH:5\nend_of_record\n"} {
		if !strings.Contains(string(got), want) {
			t.Errorf("profile missing %q:\n%s", want, got)
		}
	}
}

func TestCoverageIsOffByDefaultAndRejectsList(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "pass_test.lsc", passingSuite)

	if sum, out := runIn(t, dir, nil); sum.Coverage != nil || strings.Contains(out, "coverage") {
		t.Errorf("coverage reported without being asked for:\n%s", out)
	}
	_, err := testrunner.Run(testrunner.Options{Paths: []string{dir}, Out: &bytes.Buffer{}, Cover: true, List: true})
	if err == nil {
		t.Error("Cover with List did not fail")
	}
}
