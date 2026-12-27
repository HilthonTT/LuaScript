package lsp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newDocument(text string) *document {
	d := &document{uri: testURI}
	d.setText(text)
	return d
}

func TestDiagnoseSources(t *testing.T) {
	for _, c := range []struct{ src, source string }{
		{"local function f(\n", "luascript"},
		{"local x: number = \"hello\"\nprint(x)", "luascript-types"},
		{"--!nocheck\nlocal x: number = \"hello\"\nprint(x)", ""},
		{"local x = 1\nprint(x)\n", ""},
		{"local x = 1", "luascript-lint"},
	} {
		got := ""
		newDocument(c.src).diagnose(func(d diagnostic) { got = d.Source })
		if got != c.source {
			t.Errorf("%q: source %q, want %q", c.src, got, c.source)
		}
	}
}

// TestPartialSources runs every feature over parts of the examples, as while
// typing, and over damaged input. None may panic.
func TestPartialSources(t *testing.T) {
	files, _ := filepath.Glob("../../examples/*.lsc")
	if len(files) == 0 {
		t.Fatal("no examples found")
	}
	srcs := []string{"", "\x00", "\r", "é", "local", "x.", "x:", "`{", "[[", "--[[", "'\\", "match", "(((", "{{{",
		strings.Repeat("(", 1e5), strings.Repeat("{", 1e5), "x=" + strings.Repeat("1+", 1e5) + "1"}
	for i, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for n := i % 97; n < len(b); n += 97 + len(b)/20 {
			srcs = append(srcs, string(b[:n]), string(b[n:]))
		}
	}
	for _, src := range srcs {
		d := newDocument(src)
		s := &server{docs: map[string]*document{documentKey(testURI): d}}
		p := &params{Position: d.position(len(d.text))}
		p.TextDocument.URI = testURI
		d.diagnose(func(diagnostic) {})
		s.hover(p)
		s.completion(p)
		s.documentSymbol(p)
	}
}

func TestSymbols(t *testing.T) {
	got := ""
	for _, s := range newDocument("local a = 1\nlocal function f() end\nfunction M.g() end\nfunction M:h() end").symbols() {
		got += s.Name + " "
	}
	if got != "a f M.g M:h " {
		t.Errorf("symbols: %s", got)
	}
}

func TestOffsetAndPosition(t *testing.T) {
	d := newDocument("aé😀b\r\n\n😀")
	for _, c := range []struct {
		line, char uint32
		offset     int
	}{
		{0, 0, 0}, {0, 1, 1}, {0, 2, 3}, {0, 4, 7}, {0, 5, 8}, {1, 0, 10}, {2, 0, 11}, {2, 2, 15},
	} {
		if got := d.offset(position{c.line, c.char}); got != c.offset {
			t.Errorf("offset(%d:%d) = %d, want %d", c.line, c.char, got, c.offset)
		}
		if got := d.position(c.offset); got != (position{c.line, c.char}) {
			t.Errorf("position(%d) = %v, want %d:%d", c.offset, got, c.line, c.char)
		}
	}
	for _, c := range []struct {
		p      position
		offset int
	}{
		{position{0, 3}, 3},  // inside the surrogate pair
		{position{0, 99}, 8}, // past the end of the line, before its \r\n
		{position{9, 0}, 15}, // past the end of the document
		{position{1 << 31, 1 << 31}, 15},
	} {
		if got := d.offset(c.p); got != c.offset {
			t.Errorf("offset(%v) = %d, want %d", c.p, got, c.offset)
		}
	}
}

func TestErrorPosition(t *testing.T) {
	for _, c := range []struct {
		msg       string
		line, col int
	}{
		{"function: expected foo got bar at line 3, column 7.", 3, 7},
		{"some error at line 5.", 5, 0},
		{"no position", 1, 0},
		{`unexpected "at line 9, column 9" at line 2, column 4.`, 2, 4},
	} {
		if line, col := errorPosition(c.msg); line != c.line || col != c.col {
			t.Errorf("%q: %d:%d, want %d:%d", c.msg, line, col, c.line, c.col)
		}
	}
}

func TestWordAt(t *testing.T) {
	for _, c := range []struct {
		src        string
		at         int
		start, end int
	}{{"print(x)", 2, 0, 5}, {"print(x)", 5, 0, 5}, {"123", 1, 0, 0}, {"", 0, 0, 0}, {"()", 1, 1, 1}} {
		if start, end := wordAt(c.src, c.at); start != c.start || end != c.end {
			t.Errorf("wordAt(%q, %d) = %d, %d", c.src, c.at, start, end)
		}
	}
}

func TestNamespaceBefore(t *testing.T) {
	for _, c := range []struct {
		src  string
		at   int
		want string
	}{{"math.", 5, "math"}, {"math.fl", 5, "math"}, {"str:", 4, "str"}, {"print", 0, ""}, {"a.b.c", 4, ""}, {"1.5", 2, ""}} {
		start := identStart(c.src, c.at)
		if got := namespaceBefore(c.src, start); got != c.want {
			t.Errorf("namespaceBefore(%q, %d) = %q, want %q", c.src, start, got, c.want)
		}
	}
}

func TestBuiltins(t *testing.T) {
	c := builtins()
	has := func(items []completionItem, label string) bool {
		for _, it := range items {
			if it.Label == label {
				return true
			}
		}
		return false
	}
	for _, want := range []string{"function", "local", "print", "require", "math", "json"} {
		if !has(c.top, want) {
			t.Errorf("completion lacks %q", want)
		}
	}
	for _, want := range []string{"floor", "ceil", "sqrt", "random", "pi"} {
		if !has(c.members["math"], want) {
			t.Errorf("math completion lacks %q", want)
		}
	}
	for name, want := range map[string]string{"math.floor": "largest integer", "string.format": "printf", "print": "stdout", "function": "function"} {
		if !strings.Contains(c.hover[name], want) {
			t.Errorf("hover for %s: %q", name, c.hover[name])
		}
	}
}
