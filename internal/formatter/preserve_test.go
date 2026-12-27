package formatter

import "testing"

// Formatting used to drop, move or invent text in each of these.
func TestFormatPreserves(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"long brackets in strings and comments",
			"--[==[ a ]] b\nc ]==]\nprint([=[ -- no ]=])\n--[=[ x ]=] print(2)\n",
			"--[==[ a ]] b\nc ]==]\nprint(\" -- no \")\n--[=[ x ]=]\nprint(2)\n"},
		{"comment marker in an interpolated string",
			"print(`a -- b \" {1}`) -- c1\nprint(2) -- c2\n",
			"print(\"a -- b \\\" \" .. tostring(1)) -- c1\nprint(2) -- c2\n"},
		{"parentheses in types",
			"type U = ((number) -> string) | nil\ntype H = (() -> number)?\ntype A = (number | string)?\n",
			"type U = ((number) -> string) | nil\ntype H = (() -> number)?\ntype A = (number | string)?\n"},
		{"defer",
			"local function f()\n  -- why\n  defer print(1 + 2 * 3)\nend\n",
			"local function f()\n  -- why\n  defer print(1 + 2 * 3)\nend\n"},
		{"comments stay in their block",
			"if x then\n  a() -- one\n  -- two\nend -- three\nfunction g()\n  -- only\nend\n",
			"if x then\n  a() -- one\n  -- two\nend -- three\nfunction g()\n  -- only\nend\n"},
		{"no trailing white space",
			"impl P\n  function a(self)\n  end\n  function b(self)\n  end\nend\n",
			"impl P\n  function a(self)\n  end\n\n  function b(self)\n  end\nend\n"},
		{"separator before a negative pattern",
			"match x do\n  1 -> f();\n  -1 -> g()\nend\n",
			"match x do\n  1 -> f();\n  -1 -> g()\nend\n"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := Format(c.src, Options{})
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
			if again, _ := Format(got, Options{}); again != got {
				t.Errorf("not idempotent:\n%s\nthen:\n%s", got, again)
			}
		})
	}
}
