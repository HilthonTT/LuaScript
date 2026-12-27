package compiler_test

import (
	"testing"

	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
)

func TestLabelScopeRules(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"goto into a local's scope", "goto x\nlocal a = 1\n::x::\nprint(a)",
			"line 1: 'goto x' jumps into the scope of local 'a'"},
		{"repeat condition sees the locals", "repeat goto c; local z = 1; ::c:: until z",
			"line 1: 'goto c' jumps into the scope of local 'z'"},
		{"label visible twice", "::a::\ndo ::a:: end", "line 2: label 'a' already defined on line 1"},
		{"label at the end of its block", "do goto e; local x = 1; ::e:: end", ""},
		{"backward goto", "do ::top:: local x = 1; if x > 1 then goto top end end", ""},
		{"same label in sibling blocks", "do ::a:: end do ::a:: end", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := compiler.CompileToInstructions(c.src, parser.NormalMode)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != c.want {
				t.Errorf("error = %q, want %q", got, c.want)
			}
		})
	}
}
