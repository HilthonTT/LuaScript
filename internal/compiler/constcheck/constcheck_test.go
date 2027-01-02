package constcheck

import (
	"strings"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
)

func TestCheck(t *testing.T) {
	const x = "local x <const> = 1\n"
	for name, c := range map[string]struct {
		src   string
		lines []int
	}{
		"read":             {x + "print(x) local y = x", nil},
		"assign":           {x + "x = 2", []int{2}},
		"compound":         {x + "x += 1", []int{2}},
		"one of several":   {x + "local y y, x = 1, 2", []int{2}},
		"function":         {x + "function x() end", []int{2}},
		"field":            {"local t <const> = {}\nt.a = 1 t.b += 1 function t.f() end function t:g() end", nil},
		"upvalue":          {x + "local function f()\n  x = 2\nend", []int{3}},
		"close":            {"local c <close> = nil\nc = 1", []int{2}},
		"two errors":       {x + "x = 2\nx = 3", []int{2, 3}},
		"shadowed local":   {x + "local x = 2 x = 3", nil},
		"shadowed param":   {x + "local function f(x) x = 2 end", nil},
		"shadowed loop":    {x + "for x = 1, 2 do x = 3 end for _, x in pairs({}) do x = 3 end", nil},
		"shadow ends":      {x + "do local x = 2 x = 3 end\nx = 4", []int{3}},
		"own initializer":  {"x = 1 local x <const> = x", nil},
		"if and while":     {x + "if x then\n  x = 2\nend\nwhile x do\n  x = 3\nend", []int{3, 6}},
		"repeat condition": {"repeat local x <const> = 1 until (function()\n  x = 2\nend)()", []int{2}},
		"try":              {x + "try\n  x = 2\ncatch x do\n  x = 3\nend", []int{3}},
		"match":            {x + "match 1 do\n  x: number -> x = 2\n  _ -> x = 3\nend", []int{4}},
		"callback":         {x + "pcall(function()\n  x = 2\nend)", []int{3}},
	} {
		t.Run(name, func(t *testing.T) {
			program, perr := parser.New(lexer.New(c.src)).ParseProgram()
			if perr != nil {
				t.Fatal(perr)
			}
			err := Check(program)
			if len(c.lines) == 0 {
				if err != nil {
					t.Errorf("unexpected error: %v", err)
				}
				return
			}
			found, ok := err.(*Errors)
			if !ok || len(found.Issues()) != len(c.lines) {
				t.Fatalf("err = %v, want errors on lines %v", err, c.lines)
			}
			for i, is := range found.Issues() {
				if is.Line != c.lines[i] || !strings.HasPrefix(is.Message, "cannot assign to ") {
					t.Errorf("issue %d = %+v, want line %d", i, is, c.lines[i])
				}
			}
		})
	}
	if err := Check(nil); err != nil {
		t.Errorf("Check(nil) = %v", err)
	}
}
