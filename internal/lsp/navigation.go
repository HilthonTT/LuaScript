package lsp

import (
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
	"github.com/hilthontt/luascript/v3/internal/compiler/token"
)

func (d *document) path() string {
	rest, ok := strings.CutPrefix(documentKey(d.uri), "file://")
	if !ok {
		return ""
	}
	if len(rest) > 2 && rest[0] == '/' && rest[2] == ':' {
		rest = rest[1:]
	}
	return filepath.FromSlash(rest)
}

func fileURI(path string) string {
	path = filepath.ToSlash(path)
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	return (&url.URL{Scheme: "file", Path: path}).String()
}

func samePath(a, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	return a == b || runtime.GOOS == "windows" && strings.EqualFold(a, b)
}

func (s *server) openFile(path string) *document {
	for _, d := range s.docs {
		if p := d.path(); p != "" && samePath(p, path) {
			return d
		}
	}
	return nil
}

func (s *server) modules(d *document) *compiler.Modules {
	dir := ""
	if p := d.path(); p != "" {
		dir = filepath.Dir(p)
	}
	m := compiler.FileModules(dir)
	m.Read = func(path string) ([]byte, error) {
		if open := s.openFile(path); open != nil {
			return []byte(open.text), nil
		}
		return os.ReadFile(path)
	}
	return m
}

func (s *server) moduleDocument(from *document, name string) *document {
	m := s.modules(from)
	path := m.Search(name)
	if path == "" {
		return nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if open := s.openFile(path); open != nil {
		return open
	}
	src, err := m.Read(path)
	if err != nil {
		return nil
	}
	d := &document{uri: fileURI(path)}
	d.setText(string(src))
	return d
}

func (s *server) target(x *index, sym *symbol, depth int) (*index, *symbol) {
	if sym == nil || depth > 10 {
		return x, nil
	}
	if sym.def == nil && sym.owner != nil {
		if y, owner := s.contents(x, sym.owner, depth+1); owner != nil && owner != sym.owner {
			if m := owner.members[sym.name]; m != nil {
				return s.target(y, m, depth+1)
			}
		}
	}
	if sym.value != nil && sym.scope == scopeMember {
		if y, t := s.target(x, sym.value, depth+1); t != nil && t.def != nil {
			return y, t
		}
	}
	return x, sym
}

func (s *server) contents(x *index, sym *symbol, depth int) (*index, *symbol) {
	if sym = sym.container(); sym == nil || depth > 10 {
		return x, nil
	}
	if sym.module != "" {
		d := s.moduleDocument(x.d, sym.module)
		if d == nil {
			return x, nil
		}
		y := d.index()
		if y.result == nil {
			return y, nil
		}
		return s.contents(y, y.result, depth+1)
	}
	if sym.owner != nil && sym.def == nil {
		if y, t := s.target(x, sym, depth+1); t != sym {
			return s.contents(y, t, depth+1)
		}
	}
	if sym.value != nil && len(sym.members) == 0 {
		return s.contents(x, sym.value, depth+1)
	}
	return x, sym
}

func (x *index) location(at span) location {
	return location{x.d.uri, textRange{x.d.position(at.start), x.d.position(at.end)}}
}

func (s *server) definition(p *params) any {
	d := s.doc(p)
	if d == nil {
		return nil
	}
	x, offset := d.index(), d.offset(p.Position)
	sym, at := x.at(offset)
	module := ""
	for where, name := range x.imports {
		if where.contains(offset) {
			module = name
		}
	}
	if sym != nil && sym.def != nil && *sym.def == at {
		module = sym.module
	}
	if module != "" {
		if m := s.moduleDocument(d, module); m != nil {
			return location{URI: m.uri}
		}
	}
	if y, t := s.target(x, sym, 0); t != nil && t.def != nil {
		return y.location(*t.def)
	}
	return nil
}

func (s *server) references(p *params) any {
	d := s.doc(p)
	if d == nil {
		return nil
	}
	x := d.index()
	sym, _ := x.at(d.offset(p.Position))
	if sym == nil {
		return nil
	}
	out := []location{}
	for _, r := range sym.sortedRefs() {
		if p.Context.IncludeDeclaration || sym.def == nil || r != *sym.def {
			out = append(out, x.location(r))
		}
	}
	return out
}

func (s *symbol) sortedRefs() []span {
	refs := slices.Clone(s.refs)
	slices.SortFunc(refs, func(a, b span) int { return a.start - b.start })
	return refs
}

func renameProblem(x *index, sym *symbol) string {
	switch {
	case sym == nil:
		return "there is no name to rename here"
	case sym.scope != scopeLocal && sym.scope != scopeType:
		return "only locals, parameters and types of this file can be renamed: other files may use '" + sym.name + "'"
	case sym.def == nil:
		return "'" + sym.name + "' is not declared in this file"
	case x.broken:
		return "fix the syntax errors in this file first"
	}
	return ""
}

func (s *server) prepareRename(p *params) any {
	d := s.doc(p)
	if d == nil {
		return nil
	}
	x := d.index()
	sym, at := x.at(d.offset(p.Position))
	if renameProblem(x, sym) != "" {
		return nil
	}
	return x.location(at).Range
}

func isName(s string) bool {
	l := lexer.New(s)
	t := l.NextToken()
	return t.Type == token.Ident && t.Literal == s && l.NextToken().Type == token.EOF
}

func (s *server) rename(p *params) any {
	d := s.doc(p)
	if d == nil {
		return nil
	}
	x := d.index()
	sym, _ := x.at(d.offset(p.Position))
	if problem := renameProblem(x, sym); problem != "" {
		return &rpcError{codeRequestFailed, problem}
	}
	if !isName(p.NewName) {
		return &rpcError{codeRequestFailed, "'" + p.NewName + "' is not a valid name"}
	}
	edits := []textEdit{}
	var text strings.Builder
	done := 0
	for _, r := range sym.sortedRefs() {
		name := p.NewName
		if x.shorthand[r.start] && name != sym.name {
			name = sym.name + " = " + name
		}
		edits = append(edits, textEdit{x.location(r).Range, name})
		text.WriteString(d.text[done:r.start] + name)
		done = r.end
	}
	text.WriteString(d.text[done:])

	after := &document{uri: d.uri}
	after.setText(text.String())
	if y := after.index(); y.broken || !slices.Equal(x.bindings(), y.bindings()) {
		return &rpcError{codeRequestFailed, "renaming '" + sym.name + "' to '" + p.NewName +
			"' would change what a name refers to"}
	}
	return workspaceEdit{map[string][]textEdit{d.uri: edits}}
}
