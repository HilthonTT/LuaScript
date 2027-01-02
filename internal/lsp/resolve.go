package lsp

import (
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
)

type span struct{ start, end int }

func (s span) contains(offset int) bool { return s.start <= offset && offset <= s.end }

type symbolScope int

const (
	scopeLocal symbolScope = iota
	scopeType
	scopeGlobal
	scopeMember
	scopeModule
)

type symbol struct {
	name     string
	scope    symbolScope
	def      *span
	refs     []span
	from, to int

	fn     *ast.FunctionExpression
	method bool

	module  string
	owner   *symbol
	members map[string]*symbol
	same    *symbol
	value   *symbol
}

func (s *symbol) container() *symbol {
	for range 10 {
		if s == nil || s.same == nil {
			break
		}
		s = s.same
	}
	return s
}

type scope struct {
	values, types map[string]*symbol
	end           int
}

type index struct {
	d       *document
	broken  bool
	symbols []*symbol
	globals map[string]*symbol
	modules map[string]*symbol
	imports map[span]string
	result  *symbol

	scopes    []scope
	variants  map[string]*symbol
	seen      map[int]bool
	shorthand map[int]bool
}

func (d *document) index() *index {
	program, errs := parser.New(lexer.New(d.text)).ParseRecovering()
	x := &index{
		d: d, broken: len(errs) > 0,
		globals: map[string]*symbol{}, modules: map[string]*symbol{}, imports: map[span]string{},
		variants: map[string]*symbol{}, seen: map[int]bool{}, shorthand: map[int]bool{},
	}
	x.push(len(d.text))
	x.statements(program.Block)
	if ret := program.Block.Return; ret != nil && len(ret.Values) == 1 {
		x.result = x.ownerOf(ret.Values[0])
	}
	return x
}

func (x *index) at(offset int) (*symbol, span) {
	for _, s := range x.symbols {
		for _, r := range s.refs {
			if r.contains(offset) {
				return s, r
			}
		}
	}
	return nil, span{}
}

func (x *index) visible(name string, offset int) *symbol {
	var best *symbol
	for _, s := range x.symbols {
		if s.name == name && (s.scope == scopeLocal || s.scope == scopeType) &&
			s.from <= offset && offset <= s.to && (best == nil || s.from >= best.from) {
			best = s
		}
	}
	if best == nil {
		best = x.globals[name]
	}
	return best
}

func (x *index) offset(p ast.Pos) int {
	if p.Line < 1 || p.Line > len(x.d.lines) {
		return -1
	}
	line, skip := x.d.line(p.Line-1), 0
	for col := p.Column; col > 1 && skip < len(line); col-- {
		_, size := utf8.DecodeRuneInString(line[skip:])
		skip += size
	}
	return x.d.lines[p.Line-1] + skip
}

func (x *index) lineEnd(line int) int {
	if line < 1 || line >= len(x.d.lines) {
		return len(x.d.text)
	}
	return x.d.lines[line]
}

func (x *index) mark(s *symbol, pos ast.Pos, def bool) {
	start := x.offset(pos)
	if s == nil || start < 0 || !strings.HasPrefix(x.d.text[start:], s.name) || x.seen[start] {
		return
	}
	at := span{start, start + len(s.name)}
	if at.end < len(x.d.text) && isIdentByte(x.d.text[at.end]) {
		return
	}
	x.seen[start] = true
	s.refs = append(s.refs, at)
	if def && s.def == nil {
		s.def = &at
	}
}

func (x *index) add(name string, kind symbolScope) *symbol {
	s := &symbol{name: name, scope: kind}
	x.symbols = append(x.symbols, s)
	return s
}

func (x *index) push(end int) {
	x.scopes = append(x.scopes, scope{map[string]*symbol{}, map[string]*symbol{}, end})
}

func (x *index) pop() { x.scopes = x.scopes[:len(x.scopes)-1] }

func (x *index) define(name string, pos ast.Pos) *symbol {
	s := x.add(name, scopeLocal)
	top := x.scopes[len(x.scopes)-1]
	top.values[name] = s
	s.from, s.to = max(x.offset(pos), 0), top.end
	x.mark(s, pos, true)
	return s
}

func (x *index) defineType(name string, pos ast.Pos) *symbol {
	s := x.add(name, scopeType)
	top := x.scopes[len(x.scopes)-1]
	top.types[name] = s
	s.from, s.to = max(x.offset(pos), 0), top.end
	x.mark(s, pos, true)
	return s
}

func (x *index) lookup(name string, types bool) *symbol {
	for i := len(x.scopes) - 1; i >= 0; i-- {
		names := x.scopes[i].values
		if types {
			names = x.scopes[i].types
		}
		if s := names[name]; s != nil {
			return s
		}
	}
	return nil
}

func (x *index) variable(name string) *symbol {
	if s := x.lookup(name, false); s != nil {
		return s
	}
	s := x.globals[name]
	if s == nil {
		s = x.add(name, scopeGlobal)
		x.globals[name] = s
	}
	return s
}

func (x *index) member(owner *symbol, name string) *symbol {
	owner = owner.container()
	if owner == nil {
		return nil
	}
	if s := owner.members[name]; s != nil {
		return s
	}
	s := x.add(name, scopeMember)
	s.owner = owner
	if owner.members == nil {
		owner.members = map[string]*symbol{}
	}
	owner.members[name] = s
	return s
}

func (x *index) ownerOf(e ast.Expression) *symbol {
	switch e := e.(type) {
	case *ast.Identifier:
		if e.Global {
			return nil
		}
		return x.variable(e.Name)
	case *ast.ParenExpression:
		return x.ownerOf(e.Inner)
	case *ast.TypeAssertionExpression:
		return x.ownerOf(e.Expr)
	case *ast.IndexExpression:
		if name, ok := e.Index.(*ast.StringLiteral); ok && e.IsDot {
			return x.member(x.ownerOf(e.Object), name.Value)
		}
	case *ast.CallExpression:
		if name, ok := x.required(e); ok {
			s := x.modules[name]
			if s == nil {
				s = x.add("", scopeModule)
				s.module = name
				x.modules[name] = s
			}
			return s
		}
	case *ast.TableConstructor:
		s := x.add("", scopeModule)
		x.fields(s, e)
		return s
	}
	return nil
}

func (x *index) required(call *ast.CallExpression) (string, bool) {
	fn, ok := call.Func.(*ast.Identifier)
	if !ok || fn.Name != "require" || len(call.Args) != 1 || x.lookup("require", false) != nil {
		return "", false
	}
	name, ok := call.Args[0].(*ast.StringLiteral)
	if !ok {
		return "", false
	}
	return name.Value, true
}

func (x *index) fields(owner *symbol, t *ast.TableConstructor) {
	for _, f := range t.Fields {
		if key, ok := f.Key.(*ast.Identifier); ok && !f.IsBracketed {
			s := x.member(owner, key.Name)
			x.mark(s, ast.PosOf(key.Token), true)
			x.assigned(s, f.Value)
		}
	}
}

func (x *index) assigned(s *symbol, v ast.Expression) {
	if s == nil || v == nil {
		return
	}
	switch v := v.(type) {
	case *ast.FunctionExpression:
		if s.fn == nil {
			s.fn = v
		}
	case *ast.TableConstructor:
		x.fields(s, v)
	case *ast.CallExpression:
		if name, ok := x.required(v); ok {
			s.module = name
		} else if target := x.ownerOf(v.Func); target != nil && target.scope == scopeType && s.same == nil {
			s.same = target
		}
	case *ast.Identifier, *ast.IndexExpression:
		if from := x.ownerOf(v); from != nil && from != s && s.value == nil {
			s.value = from
			s.fn, s.method = from.fn, from.method
		}
	}
}

func (x *index) typed(s *symbol, t ast.TypeNode) {
	if opt, ok := t.(*ast.TypeOptional); ok {
		t = opt.Inner
	}
	if name, ok := t.(*ast.TypeName); ok {
		if target := x.lookup(name.Name, true); target != nil && target != s {
			s.same = target
		}
	}
}

func (x *index) block(b *ast.Block) {
	if b == nil {
		return
	}
	x.push(x.lineEnd(b.End))
	defer x.pop()
	x.statements(b)
}

func (x *index) statements(b *ast.Block) {
	for _, s := range b.Statements {
		switch s := s.(type) {
		case *ast.TypeAliasStatement:
			x.defineType(s.Name, s.NamePos)
		case *ast.StructStatement:
			owner := x.defineType(s.Name.Name, ast.PosOf(s.Name.Token))
			for _, f := range s.Fields {
				x.mark(x.member(owner, f.Name), f.Pos, true)
			}
		case *ast.EnumStatement:
			owner := x.defineType(s.Name.Name, ast.PosOf(s.Name.Token))
			for _, v := range s.Variants {
				m := x.member(owner, v.Name)
				x.mark(m, v.Pos, true)
				x.variants[v.Name] = m
			}
		}
	}
	for _, s := range b.Statements {
		x.statement(s)
	}
	if b.Return != nil {
		x.statement(b.Return)
	}
}

func (x *index) statement(s ast.Statement) {
	value := func(list []ast.Expression, i int) ast.Expression {
		if i < len(list) {
			return list[i]
		}
		return nil
	}
	switch s := s.(type) {
	case *ast.Block:
		x.block(s)
	case *ast.LocalStatement:
		x.expressions(s.Values)
		made := make([]*symbol, len(s.Names))
		for i, n := range s.Names {
			x.typeNode(n.Type)
			made[i] = &symbol{}
			x.assigned(made[i], value(s.Values, i))
			x.typed(made[i], n.Type)
		}
		for i, n := range s.Names {
			l := x.define(n.Name, n.Pos)
			l.fn, l.method, l.module, l.same, l.value = made[i].fn, made[i].method, made[i].module, made[i].same, made[i].value
			l.members = made[i].members
			for _, m := range l.members {
				m.owner = l
			}
			if strings.HasPrefix(n.Name, "__caobj_") {
				l.same = x.ownerOf(s.Values[i])
			}
		}
	case *ast.LocalDestructureStatement:
		x.expression(s.Value)
		from := x.ownerOf(s.Value)
		for _, b := range s.Binds {
			x.typeNode(b.Type)
			x.expression(b.Default)
			l := x.define(b.Bind, b.Pos)
			if b.Key != "" && from != nil {
				l.value = x.member(from, b.Key)
			}
			if at := x.offset(b.Pos); b.Key == b.Bind && at >= 0 &&
				!strings.HasSuffix(strings.TrimRight(x.d.text[:at], " \t\r\n"), "=") {
				x.shorthand[at] = true
			}
		}
	case *ast.LocalFunctionStatement:
		l := x.define(s.Name, s.NamePos)
		l.fn = s.Func
		x.function(s.Func, nil)
	case *ast.FunctionDeclaration:
		x.functionDeclaration(s)
	case *ast.AssignStatement:
		x.expressions(s.Values)
		for i, t := range s.Targets {
			x.target(t, value(s.Values, i))
		}
	case *ast.TypeAliasStatement:
		x.push(x.lineEnd(s.Line()))
		x.typeParams(s.TypeParams)
		x.typeNode(s.Target)
		x.pop()
	case *ast.StructStatement:
		x.push(x.lineEnd(s.Line()))
		x.typeParams(s.TypeParams)
		for _, f := range s.Fields {
			x.typeNode(f.Type)
		}
		x.pop()
		x.scopes[len(x.scopes)-1].values[s.Name.Name] = x.lookup(s.Name.Name, true)
	case *ast.EnumStatement:
		for _, v := range s.Variants {
			for _, t := range v.Payload {
				x.typeNode(t)
			}
		}
		x.scopes[len(x.scopes)-1].values[s.Name.Name] = x.lookup(s.Name.Name, true)
	case *ast.ImplStatement:
		owner := x.lookup(s.Target.Name, true)
		if owner == nil {
			owner = x.variable(s.Target.Name)
		}
		x.mark(owner, ast.PosOf(s.Target.Token), false)
		for _, m := range s.Members {
			f := x.member(owner, m.Name)
			x.mark(f, m.Pos, true)
			f.fn = m.Func
			x.function(m.Func, owner)
		}
	case *ast.RepeatStatement:
		if s.Body != nil {
			x.push(x.lineEnd(s.Body.End))
			x.statements(s.Body)
			x.expression(s.Condition)
			x.pop()
		}
	case *ast.NumericForStatement:
		x.expressions([]ast.Expression{s.Start, s.Limit, s.Step})
		x.loop(s.Body, []string{s.Name}, []ast.Pos{s.NamePos})
	case *ast.GenericForStatement:
		x.expressions(s.Exprs)
		x.loop(s.Body, s.Names, s.NamePos)
	case *ast.TryCatchStatement:
		x.block(s.Try)
		if s.CatchVar != nil {
			x.loop(s.Catch, []string{s.CatchVar.Name}, []ast.Pos{ast.PosOf(s.CatchVar.Token)})
		} else {
			x.block(s.Catch)
		}
	case *ast.MatchStatement:
		x.expression(s.Subject)
		for i := range s.Arms {
			x.arm(&s.Arms[i])
		}
	default:
		ast.Children(s, func(e *ast.Expression) { x.expression(*e) }, x.statement)
	}
}

func (x *index) loop(b *ast.Block, names []string, pos []ast.Pos) {
	if b == nil {
		return
	}
	x.push(x.lineEnd(b.End))
	for i, n := range names {
		x.define(n, pos[i])
	}
	x.block(b)
	x.pop()
}

func (x *index) arm(a *ast.MatchStmtArm) {
	p := &a.Pattern
	x.expressions(p.Values)
	if id, ok := p.TagExpr.(*ast.Identifier); ok && x.lookup(id.Name, false) == nil && x.variants[id.Name] != nil {
		x.mark(x.variants[id.Name], ast.PosOf(id.Token), false)
	} else {
		x.expression(p.TagExpr)
	}
	end := x.scopes[len(x.scopes)-1].end
	if b, ok := a.Body.(*ast.Block); ok {
		end = x.lineEnd(b.End)
	}
	x.push(end)
	defer x.pop()
	bind := func(name string, pos ast.Pos) *symbol {
		if name == "" || name == "_" {
			return &symbol{}
		}
		return x.define(name, pos)
	}
	if p.Kind == ast.MatchTyped {
		x.typeNode(p.Type)
		x.typed(bind(p.Bind, p.BindPos), p.Type)
	}
	for i, name := range p.PosBinds {
		bind(name, p.PosBindPos[i])
	}
	for _, b := range p.NamedBinds {
		bind(b.Bind, b.Pos)
	}
	x.expression(a.Guard)
	if a.Body != nil {
		x.statement(a.Body)
	}
}

func (x *index) functionDeclaration(s *ast.FunctionDeclaration) {
	s0 := x.variable(s.Name.Name)
	path := s.DottedFields
	if s.MethodName != "" {
		path = append(path[:len(path):len(path)], s.MethodName)
	}
	x.mark(s0, ast.PosOf(s.Name.Token), len(path) == 0 && s0.scope == scopeGlobal)
	f, owner := s0, (*symbol)(nil)
	for i, name := range path {
		owner = f
		f = x.member(owner, name)
		x.mark(f, s.MemberPos[i], i == len(path)-1)
	}
	f.fn, f.method = s.Func, s.MethodName != ""
	if !f.method {
		owner = nil
	}
	x.function(s.Func, owner)
}

func (x *index) target(t, value ast.Expression) {
	switch t := t.(type) {
	case *ast.Identifier:
		s := x.variable(t.Name)
		x.mark(s, ast.PosOf(t.Token), s.scope == scopeGlobal)
		x.assigned(s, value)
	case *ast.IndexExpression:
		x.expression(t.Object)
		name, ok := t.Index.(*ast.StringLiteral)
		if !ok || !t.IsDot {
			x.expression(t.Index)
			return
		}
		if m := x.member(x.ownerOf(t.Object), name.Value); m != nil {
			x.mark(m, ast.PosOf(name.Token), true)
			x.assigned(m, value)
		}
	default:
		x.expression(t)
	}
}

func (x *index) function(f *ast.FunctionExpression, self *symbol) {
	if f == nil || f.Body == nil {
		return
	}
	x.push(x.lineEnd(f.Body.End))
	defer x.pop()
	if self != nil {
		s := x.define("self", ast.Pos{})
		s.from, s.same = max(x.offset(ast.PosOf(f.Token)), 0), self
	}
	x.typeParams(f.TypeParams)
	for _, p := range f.Params {
		x.typeNode(p.Type)
		x.expression(p.Default)
		s := x.define(p.Name.Name, ast.PosOf(p.Name.Token))
		x.typed(s, p.Type)
		if p.Name.Name == "self" && self != nil {
			s.same = self
		}
	}
	x.typeNode(f.VarargType)
	for _, t := range f.ReturnTypes {
		x.typeNode(t)
	}
	x.block(f.Body)
}

func (x *index) expressions(list []ast.Expression) {
	for _, e := range list {
		x.expression(e)
	}
}

func (x *index) expression(e ast.Expression) {
	switch e := e.(type) {
	case nil:
	case *ast.Identifier:
		if !e.Global {
			x.mark(x.variable(e.Name), ast.PosOf(e.Token), false)
		}
	case *ast.FunctionExpression:
		x.function(e, nil)
	case *ast.IndexExpression:
		x.expression(e.Object)
		if name, ok := e.Index.(*ast.StringLiteral); ok && e.IsDot {
			x.mark(x.member(x.ownerOf(e.Object), name.Value), ast.PosOf(name.Token), false)
		} else {
			x.expression(e.Index)
		}
	case *ast.MethodCallExpression:
		x.expression(e.Object)
		x.mark(x.member(x.ownerOf(e.Object), e.Method), e.MethodPos, false)
		x.expressions(e.Args)
	case *ast.CallExpression:
		if name, ok := x.required(e); ok {
			x.imported(name, ast.PosOf(e.Args[0].(*ast.StringLiteral).Token))
		}
		x.expression(e.Func)
		x.expressions(e.Args)
	case *ast.TableConstructor:
		for _, f := range e.Fields {
			if f.IsBracketed {
				x.expression(f.Key)
			}
			x.expression(f.Value)
		}
	case *ast.TypeAssertionExpression:
		x.expression(e.Expr)
		x.typeNode(e.Type)
	default:
		ast.Children(e, func(c *ast.Expression) { x.expression(*c) }, x.statement)
	}
}

func (x *index) imported(name string, pos ast.Pos) {
	start := x.offset(pos)
	if start < 0 {
		return
	}
	if at := strings.Index(x.d.text[start:x.lineEnd(pos.Line)], name); at >= 0 {
		x.imports[span{start + at, start + at + len(name)}] = name
	}
}

func (x *index) typeParams(params []ast.TypeParam) {
	for _, p := range params {
		x.defineType(p.Name, p.Pos)
	}
	for _, p := range params {
		x.typeNode(p.Constraint)
	}
}

func (x *index) typeNode(t ast.TypeNode) {
	all := func(list []ast.TypeNode) {
		for _, t := range list {
			x.typeNode(t)
		}
	}
	switch t := t.(type) {
	case *ast.TypeName:
		x.mark(x.lookup(t.Name, true), ast.PosOf(t.Token), false)
	case *ast.TypeApplication:
		x.mark(x.lookup(t.Name, true), ast.PosOf(t.Token), false)
		all(t.Args)
	case *ast.TypeOptional:
		x.typeNode(t.Inner)
	case *ast.TypeUnion:
		all(t.Members)
	case *ast.TypeIntersection:
		all(t.Members)
	case *ast.TypeFunction:
		all(t.Params)
		x.typeNode(t.VarargType)
		all(t.Returns)
	case *ast.TypeTable:
		if t.Indexer != nil {
			x.typeNode(t.Indexer.Key)
			x.typeNode(t.Indexer.Value)
		}
		for _, f := range t.Fields {
			x.typeNode(f.Value)
		}
	}
}

func (x *index) bindings() []int {
	type ref struct{ start, symbol int }
	var refs []ref
	for i, s := range x.symbols {
		for _, r := range s.refs {
			refs = append(refs, ref{r.start, i})
		}
	}
	sort.Slice(refs, func(i, j int) bool { return refs[i].start < refs[j].start })
	first, out := map[int]int{}, make([]int, len(refs))
	for i, r := range refs {
		if _, ok := first[r.symbol]; !ok {
			first[r.symbol] = len(first)
		}
		out[i] = first[r.symbol]
	}
	return out
}
