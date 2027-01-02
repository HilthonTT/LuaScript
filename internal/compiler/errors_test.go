package compiler

import (
	"os"
	"strings"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/compiler/diag"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
)

func TestErrorsNameTheirFile(t *testing.T) {
	for src, want := range map[string]string{
		"local a = = 1": "f.lsc:1:11: unexpected '=' at start of expression\n       hint: ",
		"\nlocal a: string = 1\nlocal b: number = ''": "f.lsc:2: Type \"number\" could not be converted into \"string\"\nf.lsc:3: Type \"string\"",
		"local x <const> = 1\nx = 2":                  "f.lsc:2: cannot assign to const variable 'x'",
		"goto nowhere":                                "f.lsc:1: no visible label 'nowhere' for goto",
		"local s = `a\nbc{1 +}`":                      "f.lsc:2:7: unexpected end of file",
	} {
		_, err := CompileToInstructions(src, parser.NormalMode)
		got := diag.InFile(err, "f.lsc")
		if got == nil || !strings.HasPrefix(got.Error(), want) {
			t.Errorf("%q:\n got %v\nwant %s", src, got, want)
		}
	}
	if diag.InFile(nil, "f") != nil {
		t.Error("InFile(nil) is not nil")
	}
	if got := diag.InFile(os.ErrNotExist, "f").Error(); got != "f: "+os.ErrNotExist.Error() {
		t.Errorf("plain error = %q", got)
	}
}
