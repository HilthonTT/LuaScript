package parser

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
)

func TestParseRecovering(t *testing.T) {
	for _, c := range []struct {
		name, src  string
		lines      []int
		statements int
	}{
		{"valid", "local x = 1\nprint(x)", nil, 2},
		{"two statements", "local x =\nlocal y = 2\nlocal z = = 3\nprint(y)", []int{2, 3}, 2},
		{"inside a function", "local function f()\n  local a = \n  local b = 2\n  b b\n  return b\nend\nprint(f())", []int{3, 4}, 2},
		{"broken header", "if x the\n  print(1)\nelse\n  print(2)\nend\nlocal ok = 1", []int{1}, 1},
		{"broken function header", "local function f(a,)\n  return a\nend\nlocal ok = 1", []int{1}, 1},
		{"broken callback header", "run(function(a b)\n  return a\nend)\nlocal ok = 1", []int{1, 3}, 1},
		{"broken return", "local function f()\n  return 1 +\nend\nlocal = 2\nreturn = 3\nlocal ok = 1", []int{3, 4, 5}, 2},
		{"extra end", "local a = 1\nend\nlocal b = 2", []int{2}, 2},
		{"missing end", "local a = 1\nwhile a do\n  a = 2\n", []int{2}, 1},
		{"one line", "local = ) ( = end end", []int{1}, 0},
		{"incomplete call", "local a = 1\nprint(a,\nlocal b = 2", []int{3}, 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			program, errs := New(lexer.New(c.src)).ParseRecovering()
			var lines []int
			for _, e := range errs {
				lines = append(lines, e.Issue.Line)
			}
			if !slices.Equal(lines, c.lines) || len(program.Block.Statements) != c.statements {
				t.Errorf("errors on lines %v, %d statements; want %v, %d\n%v", lines, len(program.Block.Statements), c.lines, c.statements, errs)
			}
		})
	}
}

func TestRecoveryIsBounded(t *testing.T) {
	_, errs := New(lexer.New(strings.Repeat("local = 1\n", 5000))).ParseRecovering()
	if len(errs) != maxRecoveredErrors {
		t.Errorf("%d errors", len(errs))
	}
}

func TestRecoveryAgreesWithParseProgram(t *testing.T) {
	files, _ := filepath.Glob("../../../examples/*.lsc")
	if len(files) < 40 {
		t.Fatalf("found %d examples", len(files))
	}
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		text := string(src)
		for _, cut := range []int{len(text), len(text) / 2, len(text) / 3, len(text) / 5} {
			_, first := New(lexer.New(text[:cut])).ParseProgram()
			_, all := New(lexer.New(text[:cut])).ParseRecovering()
			if (first == nil) != (len(all) == 0) || first != nil && first.Error() != all[0].Error() {
				t.Errorf("%s[:%d]: %v, recovering: %v", f, cut, first, all)
			}
		}
	}
}
