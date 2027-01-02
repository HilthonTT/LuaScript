package compiler

import (
	"os"
	"strings"
	"testing"
)

func modulesOf(files map[string]string) *Modules {
	return &Modules{
		Search: func(name string) string {
			if _, ok := files[name]; ok {
				return name
			}
			return ""
		},
		Read: func(path string) ([]byte, error) {
			if src, ok := files[path]; ok {
				return []byte(src), nil
			}
			return nil, os.ErrNotExist
		},
	}
}

var library = map[string]string{
	"mod": `
		local M = { VERSION = "1", scale = 2 }
		local hidden: string = "x"
		function M.add(a: number, b: number): number return a + b end
		function M:name(prefix: string): string return prefix end
		M.greet = function(who: string): string return hidden .. who end
		function M.setup() M.cfg = { 1 } end
		function M.untyped(x) return x end
		return M`,
	"literal": `
		local function add(a: number, b: number): number return a + b end
		return { add = add, nested = { x = 1 } }`,
	"fn":     `return function(n: number): string return "x" end`,
	"class":  `local C = {} C.__index = C function C.new(n: number): any return setmetatable({}, C) end return C`,
	"struct": "struct P { x: number, next: P? }\nimpl P function len(self): number return 1 end function zero(): P return P(0, nil) end end\nlocal M = { P = P }\nfunction M.use(p: P): number return p.x end\nreturn M",
	"a":      `local b = require("b") local M = {} function M.f(): number return b.g() end return M`,
	"b":      `local a = require("a") local M = {} function M.g(): number return 1 end return M`,
	"reexport": `
		local mod = require("mod")
		return { add = mod.add, whole = mod }`,
	"unchecked": "--!nocheck\nlocal M = {} function M.f(): number return 1 end return M",
	"early":     `if x then return { f = 1 } end return { g = 1 }`,
	"broken":    `local = `,
}

func TestRequiredModulesAreTyped(t *testing.T) {
	for name, tc := range map[string]struct{ src, want string }{
		"result":          {`local s: string = require("mod").add(1, 2)`, `"number" could not be converted into "string" at line 1`},
		"argument":        {`require("mod").add("x", 2)`, `"string" could not be converted into "number"`},
		"assigned fn":     {`local n: number = require("mod").greet("x")`, `"string" could not be converted into "number"`},
		"method result":   {"local m = require(\"mod\")\nlocal n: number = m:name(\"x\")", `at line 2`},
		"value":           {`local n: number = require("mod").VERSION`, `"string" could not be converted`},
		"literal module":  {`local s: string = require("literal").add(1, 2)`, `"number" could not be converted`},
		"function module": {`local n: number = require("fn")(1)`, `"string" could not be converted`},
		"strict typo":     {"--!strict\nlocal m = require(\"mod\")\nprint(m.ad)", `type "module mod" has no field "ad" at line 3`},
		"struct":          {`local m = require("struct") local s: string = m.use(m.P(1, nil))`, `"number" could not be converted`},
		"cycle":           {`local s: string = require("a").f()`, `"number" could not be converted`},

		"good calls": {`
			local m = require("mod")
			local n: number = m.add(1, 2)
			local s: string = m.greet("x") .. m.VERSION
			print(m.cfg, m.untyped(1), m.untyped("x"), m:name("a"))`, ""},
		"unknown field":        {`print(require("mod").nope)`, ""},
		"field set elsewhere":  {"--!strict\nprint(require(\"mod\").cfg)", ""},
		"open table":           {"--!strict\nprint(require(\"class\").anything)", ""},
		"impl":                 {"--!strict\nlocal m = require(\"struct\")\nlocal p = m.P.zero()\nprint(m.use({ x = 1 }), p)", ""},
		"nocheck module":       {`local s: string = require("unchecked").f()`, ""},
		"several returns":      {`print(require("early").f)`, ""},
		"module with an error": {`local s: string = require("broken")`, ""},
		"missing module":       {`local s: string = require("nowhere")`, ""},
		"shadowed require":     {`local function require(x: string): any return x end local s: string = require("mod").add(1, 2)`, ""},
		"re-exported":          {`local n: number = require("reexport").whole`, `"module mod" could not be converted`},
		"extension":            {`local m = require("mod") m.extra = 1 print(m.extra)`, ""},
	} {
		t.Run(name, func(t *testing.T) {
			_, _, err := CompileFile(tc.src, modulesOf(library))
			switch {
			case tc.want == "" && err != nil:
				t.Errorf("unexpected error: %v", err)
			case tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)):
				t.Errorf("err = %v, want %q", err, tc.want)
			}
		})
	}
}

func TestDependenciesAreTransitiveAndChecked(t *testing.T) {
	files := map[string]string{
		"top": `local low = require("low") return { f = low.f }`,
		"low": `local M = {} function M.f(): number return 1 end return M`,
	}
	_, deps, err := CompileFile(`require("top") require("later")`, modulesOf(files))
	if err != nil {
		t.Fatal(err)
	}
	if len(deps) != 3 {
		t.Fatalf("deps = %+v, want top, low and the missing later", deps)
	}
	if !modulesOf(files).Current(deps) {
		t.Error("unchanged dependencies are not current")
	}
	files["low"] += " "
	if modulesOf(files).Current(deps) {
		t.Error("a changed transitive dependency is still current")
	}
	files["low"] = strings.TrimSpace(files["low"])
	files["later"] = "return 1"
	if modulesOf(files).Current(deps) {
		t.Error("a module that appeared is not noticed")
	}
	if (*Modules)(nil).Current(deps) || !(*Modules)(nil).Current(nil) {
		t.Error("without modules only an entry without dependencies is current")
	}
}
