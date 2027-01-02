package lsp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const cursor = "¦"

type session struct {
	t *testing.T
	s *server
	d *document
	p *params
}

func edit(t *testing.T, src string, files map[string]string) session {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	at := strings.Index(src, cursor)
	if at < 0 {
		t.Fatal("no cursor in the source")
	}
	d := &document{uri: fileURI(filepath.Join(dir, "main.lsc"))}
	d.setText(strings.Replace(src, cursor, "", 1))
	p := &params{Position: d.position(at)}
	p.TextDocument.URI = d.uri
	return session{t, &server{docs: map[string]*document{documentKey(d.uri): d}}, d, p}
}

func (e session) slice(r textRange) string { return e.d.text[e.d.offset(r.Start):e.d.offset(r.End)] }

func TestDefinition(t *testing.T) {
	files := map[string]string{
		"lib.lsc":  "local M = {}\n\nfunction M.add(a, b) return a + b end\nM.sub = { deep = function() end }\nreturn M\n",
		"lit.lsc":  "local function go() end\nreturn { go = go }\n",
		"re.lsc":   "local lib = require(\"lib\")\nreturn { add = lib.add, lib = lib }\n",
		"loop.lsc": "return require(\"loop\")\n",
	}
	for name, c := range map[string]struct{ src, want string }{
		"local":              {"local x = 1\nlocal x = x + 1\nprint(¦x)", "main 1:6"},
		"shadowed init":      {"local x = 1\nlocal x = ¦x + 1", "main 0:6"},
		"end of word":        {"local abc = 1\nprint(abc¦)", "main 0:6"},
		"parameter":          {"local function f(a, b)\n  return ¦b\nend", "main 0:20"},
		"recursion":          {"local function f() ¦f() end", "main 0:15"},
		"loop variable":      {"local i = 0\nfor i = 1, 2 do print(¦i) end", "main 1:4"},
		"generic for":        {"for k, v in pairs({}) do print(¦v) end", "main 0:7"},
		"until sees body":    {"local d = 1\nrepeat local d = 2 until ¦d", "main 1:13"},
		"catch":              {"try error(1) catch e do print(¦e) end", "main 0:19"},
		"destructure":        {"local { a, b = c } = t\nprint(¦c)", "main 0:15"},
		"match binding":      {"match x do\n  n: number -> print(¦n)\nend", "main 1:2"},
		"global function":    {"local function g() ¦h() end\nfunction h() end", "main 1:9"},
		"interpolation":      {"local who = 1\nprint(`a {¦who}`)", "main 0:6"},
		"compound":           {"local n = 1\n¦n += 1", "main 0:6"},
		"compound field":     {"local t = { n = 1 }\nt.¦n += 1", "main 0:12"},
		"table field":        {"local t = { go = 1 }\nprint(t.¦go)", "main 0:12"},
		"method":             {"local T = {}\nfunction T:go() end\nT:¦go()", "main 1:11"},
		"self":               {"local T = {}\nfunction T:a() self:¦b() end\nfunction T:b() end", "main 2:11"},
		"type":               {"type Id = number\nlocal x: ¦Id = 1", "main 0:5"},
		"type before":        {"type A = { b: ¦B? }\ntype B = number", "main 1:5"},
		"type parameter":     {"type Box<T> = { v: ¦T }", "main 0:9"},
		"struct":             {"struct P { x: number }\nlocal p = ¦P(1)", "main 0:7"},
		"struct field":       {"struct P { x: number }\nlocal p = P(1)\nprint(p.¦x)", "main 0:11"},
		"impl":               {"struct P { x: number }\nimpl P\nfunction len(self) return self.x end\nend\nlocal function f(p: P) return p:¦len() end", "main 2:9"},
		"enum variant":       {"enum Color Red, Blue end\nprint(Color.¦Blue)", "main 0:16"},
		"beside an error":    {"local x = 1\nlocal = 2\nprint(¦x)", "main 0:6"},
		"builtin":            {"¦print(1)", ""},
		"unknown field":      {"local t = f()\nprint(t.¦x)", ""},
		"nothing":            {"local x = 1 ¦ + 2", ""},
		"module member":      {"local lib = require(\"lib\")\nlib.¦add(1, 2)", "lib 2:11"},
		"nested member":      {"local lib = require(\"lib\")\nlib.sub.¦deep()", "lib 3:10"},
		"direct require":     {"require(\"lib\").¦add(1, 2)", "lib 2:11"},
		"module name":        {"local lib = require(\"¦lib\")", "lib 0:0"},
		"module local":       {"local ¦lib = require(\"lib\")", "lib 0:0"},
		"use of the local":   {"local lib = require(\"lib\")\nprint(¦lib)", "main 0:6"},
		"table of functions": {"require(\"lit\").¦go()", "lit 0:15"},
		"re-exported":        {"local re = require(\"re\")\nre.¦add()", "lib 2:11"},
		"re-exported module": {"local re = require(\"re\")\nre.lib.¦add()", "lib 2:11"},
		"import cycle":       {"require(\"loop\").¦x()", ""},
		"missing module":     {"require(\"¦nowhere\")", ""},
		"destructured":       {"local { add } = require(\"lib\")\n¦add(1)", "main 0:8"},
	} {
		t.Run(name, func(t *testing.T) {
			e := edit(t, c.src, files)
			got := ""
			if l, ok := e.s.definition(e.p).(location); ok {
				b, _ := json.Marshal(l.Range.Start)
				var at struct{ Line, Character int }
				json.Unmarshal(b, &at)
				name := strings.TrimSuffix(l.URI[strings.LastIndexByte(l.URI, '/')+1:], ".lsc")
				got = name + " " + itoa(at.Line) + ":" + itoa(at.Character)
			}
			if got != c.want {
				t.Errorf("definition = %q, want %q", got, c.want)
			}
		})
	}
}

func itoa(n int) string { b, _ := json.Marshal(n); return string(b) }

func TestDefinitionUsesOpenDocuments(t *testing.T) {
	e := edit(t, "require(\"lib\").¦go()", map[string]string{"lib.lsc": "return {}"})
	open := &document{uri: strings.Replace(e.d.uri, "main", "lib", 1)}
	open.setText("\nreturn { go = 1 }")
	e.s.docs[documentKey(open.uri)] = open
	if l, _ := e.s.definition(e.p).(location); l.URI != open.uri || l.Range.Start.Line != 1 {
		t.Errorf("definition = %+v", l)
	}
}

func TestReferences(t *testing.T) {
	e := edit(t, "local ¦x = 1\nlocal function f(x) return x end\nx += 1\nprint(x, `{x}`)", nil)
	e.p.Context.IncludeDeclaration = true
	if got := e.s.references(e.p).([]location); len(got) != 4 || got[1].Range.Start.Line != 2 {
		t.Errorf("references = %+v", got)
	}
	e.p.Context.IncludeDeclaration = false
	if got := e.s.references(e.p).([]location); len(got) != 3 {
		t.Errorf("without the declaration: %+v", got)
	}
}

func TestRename(t *testing.T) {
	for name, c := range map[string]struct{ src, to, want string }{
		"local":           {"local ¦x = 1\nlocal function f(x) return x end\nx += 1\nprint(x, `é{x}`, t.x)", "y", "local y = 1\nlocal function f(x) return x end\ny += 1\nprint(y, `é{y}`, t.x)"},
		"parameter":       {"local function f(a: number) return ¦a end", "n", "local function f(n: number) return n end"},
		"shorthand":       {"local { ¦a, b } = t print(a)", "z", "local { a = z, b } = t print(z)"},
		"struct":          {"struct P { next: P? }\nimpl P\nfunction z(): P return ¦P(nil) end\nend", "Q", "struct Q { next: Q? }\nimpl Q\nfunction z(): Q return Q(nil) end\nend"},
		"type":            {"type A = number\nlocal A: ¦A = 1\nprint(A)", "B", "type B = number\nlocal A: B = 1\nprint(A)"},
		"same name":       {"local ¦x = 1", "x", "local x = 1"},
		"captured":        {"local ¦x = 1\nlocal y = 2\nprint(x)", "y", "!change what"},
		"captures":        {"local x = 1\ndo local ¦y = 2 print(x) end", "x", "!change what"},
		"hides a global":  {"local ¦x = 1\nprint(x)", "print", "!change what"},
		"keyword":         {"local ¦x = 1", "end", "!not a valid name"},
		"not a name":      {"local ¦x = 1", "a b", "!not a valid name"},
		"global":          {"function ¦f() end", "g", "!only locals"},
		"field":           {"local t = {}\nt.¦f = 1", "g", "!only locals"},
		"nothing":         {"local x = ¦ 1", "g", "!no name"},
		"syntax error":    {"local ¦x = 1\nlocal = 2", "y", "!syntax errors"},
		"implicit self":   {"local T = {}\nfunction T:f() return ¦self end", "me", "!not declared"},
		"interp, comment": {"local ¦a = 1 -- a\nprint(\"a\", a)", "b", "local b = 1 -- a\nprint(\"a\", b)"},
	} {
		t.Run(name, func(t *testing.T) {
			e := edit(t, c.src, nil)
			e.p.NewName = c.to
			result := e.s.rename(e.p)
			if want, refused := strings.CutPrefix(c.want, "!"); refused {
				if err, ok := result.(*rpcError); !ok || !strings.Contains(err.Message, want) {
					t.Errorf("rename = %+v, want the error %q", result, want)
				}
				return
			}
			w, ok := result.(workspaceEdit)
			if !ok {
				t.Fatalf("rename = %+v", result)
			}
			edits := w.Changes[e.d.uri]
			for i := len(edits) - 1; i >= 0; i-- {
				e.d.apply(contentChange{&edits[i].Range, edits[i].NewText})
			}
			if e.d.text != c.want {
				t.Errorf("got  %q\nwant %q", e.d.text, c.want)
			}
		})
	}
	e := edit(t, "local abc = 1\nprint(a¦bc)", nil)
	if r, ok := e.s.prepareRename(e.p).(textRange); !ok || e.slice(r) != "abc" {
		t.Errorf("prepareRename = %v", r)
	}
	e = edit(t, "pri¦nt(1)", nil)
	if r := e.s.prepareRename(e.p); r != nil {
		t.Errorf("prepareRename of a builtin = %v", r)
	}
}

func TestSignatureHelp(t *testing.T) {
	files := map[string]string{"lib.lsc": "local M = {}\nfunction M.add(a: number, b: number): number return a + b end\nfunction M:go(x) end\nreturn M"}
	for name, c := range map[string]struct{ src, want string }{
		"function":          {"local function f(a: number, b = 2): string end\nf(1, ¦)", "f(a: number, [b = 2]): string"},
		"unclosed":          {"local function f(a, b) end\nf(¦", "f([a], b)"},
		"nested":            {"local function f(a, b) end\nlocal function g(c) end\nf(g(1), ¦)", "f(a, [b])"},
		"inner":             {"local function f(a, b) end\nlocal function g(c) end\nf(1, g(¦))", "g([c])"},
		"table argument":    {"local function f(a, b) end\nf({ 1, 2, ¦ })", "f([a], b)"},
		"after a function":  {"local function f(a, b) end\nf(function(x, y) if x then return 1, 2 end end, ¦)", "f(a, [b])"},
		"if expression":     {"local function f(a, b) end\nf(if x then 1 else 2, ¦)", "f(a, [b])"},
		"vararg":            {"local function f(a, ...) end\nf(1, 2, 3, ¦)", "f(a, [...])"},
		"parameter":         {"local function f(a) end\nlocal function g(f) f(¦) end", ""},
		"method":            {"local T = {}\nfunction T:go(x, y) end\nT:go(1, ¦)", "T:go(x, [y])"},
		"method with a dot": {"local T = {}\nfunction T:go(x) end\nT.go(¦)", "T.go([self], x)"},
		"self":              {"local T = {}\nfunction T:a(x) end\nfunction T:b()\n  self:a(¦)\nend", "self:a([x])"},
		"module":            {"local lib = require(\"lib\")\nlib.add(1, ¦)", "lib.add(a: number, [b: number]): number"},
		"builtin":           {"tonumber(\"1\", ¦)", "tonumber(v [, [base]]): number?"},
		"library":           {"math.floor(¦)", "math.floor([x]): number"},
		"native module":     {"local j = require(\"json\")\nj.encode(¦)", "json.encode("},
		"shadowed builtin":  {"local print = 1\nprint(¦)", ""},
		"declaration":       {"local function f(a, ¦) end", ""},
		"body of argument":  {"print(function() local x = ¦ end)", ""},
		"plain parentheses": {"local x = (1 + ¦)", ""},
		"in a string":       {"print(\"a, b¦", "print([...])"},
		"past the end":      {"local function f(a) end\nf(1, 2, ¦)", "f(a)"},
	} {
		t.Run(name, func(t *testing.T) {
			e := edit(t, c.src, files)
			got := ""
			if h, ok := e.s.signatureHelp(e.p).(signatureHelp); ok {
				sig := h.Signatures[0]
				got = sig.Label
				if h.ActiveParameter < len(sig.Parameters) {
					l := sig.Parameters[h.ActiveParameter].Label
					got = got[:l[0]] + "[" + got[l[0]:l[1]] + "]" + got[l[1]:]
				}
			}
			if got != c.want && !(strings.HasSuffix(c.want, "(") && strings.HasPrefix(got, c.want)) {
				t.Errorf("signature = %q, want %q", got, c.want)
			}
		})
	}
}

func TestDiagnosticsSeeModulesAndEveryError(t *testing.T) {
	collect := func(e session) (out []string) {
		e.d.diagnose(e.s.modules(e.d), func(x diagnostic) {
			if x.Severity == severityError {
				out = append(out, x.Message)
			}
		})
		return out
	}
	files := map[string]string{"lib.lsc": "local M = {}\nfunction M.f(): number return 1 end\nreturn M"}
	if got := collect(edit(t, "local s: string = require(\"lib\").f()¦", files)); len(got) != 1 || !strings.Contains(got[0], `"number" could not be converted`) {
		t.Errorf("module types: %q", got)
	}
	if got := collect(edit(t, "local = 1\nlocal x = 2\nlocal = 3¦", nil)); len(got) != 2 {
		t.Errorf("syntax errors: %q", got)
	}
}

func TestNavigationOfExamples(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*.lsc")
	total := 0
	for _, f := range files {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		d := &document{uri: "file:///x.lsc"}
		d.setText(string(src))
		x := d.index()
		for _, s := range x.symbols {
			for _, r := range s.refs {
				if d.text[r.start:r.end] != s.name {
					t.Fatalf("%s: %q is not %q", f, d.text[r.start:r.end], s.name)
				}
			}
			if s.scope == scopeLocal && s.name != "self" && !strings.HasPrefix(s.name, "__") && s.def == nil {
				t.Errorf("%s: no position for the local %q", f, s.name)
			}
			total += len(s.refs)
		}
	}
	if total < 5000 {
		t.Errorf("only %d names in %d examples", total, len(files))
	}
}

func TestNavigationOnTheWire(t *testing.T) {
	w := open(t)
	w.didOpen("local function f(a) return a end\nprint(f(1))\n")
	with := func(extra string) string { return strings.TrimSuffix(at(1, 6), "}") + extra + "}" }
	w.wantCall("textDocument/definition", at(1, 6), `{"uri":"`+testURI+`","range":`+rng(0, 15, 0, 16)+`}`)
	w.wantCall("textDocument/references", with(`,"context":{"includeDeclaration":false}`), `[{"uri":"`+testURI+`","range":`+rng(1, 6, 1, 7)+`}]`)
	w.wantCall("textDocument/prepareRename", at(1, 6), rng(1, 6, 1, 7))
	w.wantCall("textDocument/rename", with(`,"newName":"g"`), `{"changes":{"`+testURI+`":[{"range":`+rng(0, 15, 0, 16)+
		`,"newText":"g"},{"range":`+rng(1, 6, 1, 7)+`,"newText":"g"}]}}`)
	wantError(t, w.call("textDocument/rename", with(`,"newName":"end"`)), codeRequestFailed)
	w.wantCall("textDocument/signatureHelp", at(1, 8),
		`{"signatures":[{"label":"f(a)","parameters":[{"label":[2,3]}]}],"activeSignature":0,"activeParameter":0}`)
}
