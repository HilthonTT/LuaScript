package typecheck

import "github.com/hilthontt/luascript/v3/internal/compiler/ast"

func Export(prog *ast.Program, opts Options) *Type {
	c := check(prog, opts)
	if prog == nil || prog.Block == nil {
		return nil
	}
	ret := prog.Block.Return
	if ret == nil || len(ret.Values) != 1 || returnsEarly(prog.Block.Statements) {
		return nil
	}
	c.silent = true
	e := exporter{c, prog.Block, declarationCounts(prog.Block)}
	t := e.returned(ret.Values[0])
	if t.Kind == KindAny {
		return nil
	}
	return t
}

func (c *checker) importedType(name string, t *Type) *Type {
	if t == nil || t.Kind != KindTable || t.Table == nil || t.AliasName != "" {
		return t
	}
	shape := *t.Table
	if !c.opts.Strict && shape.Indexer == nil {
		shape.Indexer = &Indexer{Key: anyT, Value: anyT}
	}
	return &Type{Kind: KindTable, Table: &shape, AliasName: "module " + name}
}

type exporter struct {
	c        *checker
	block    *ast.Block
	declared map[string]int
}

func (e exporter) returned(v ast.Expression) *Type {
	if id, ok := v.(*ast.Identifier); ok && e.declared[id.Name] == 1 && !e.c.assignedSomewhere[id.Name] {
		if tc := e.tableOf(id.Name); tc != nil {
			return e.table(id.Name, tc)
		}
	}
	return e.value(v)
}

func (e exporter) value(v ast.Expression) *Type {
	switch n := v.(type) {
	case *ast.ParenExpression:
		return e.value(n.Inner)
	case *ast.FunctionExpression:
		return e.c.functionShapeFromExpr(n)
	case *ast.TypeAssertionExpression:
		return e.c.resolveAST(n.Type)
	case *ast.BooleanLiteral, *ast.IntegerLiteral, *ast.FloatLiteral, *ast.StringLiteral:
		return widen(e.c.typeOfExpression(n))
	case *ast.TableConstructor:
		t := &exportedTable{fields: map[string]*Type{}}
		e.constructor(t, n)
		return t.finish()
	case *ast.Identifier:
		return e.variable(n.Name)
	}
	return anyT
}

func (e exporter) variable(name string) *Type {
	if e.declared[name] != 1 {
		return anyT
	}
	if t, ok := e.c.env.lookupDeclared(name); ok && t != nil {
		return t
	}
	return anyT
}

func (e exporter) tableOf(name string) *ast.TableConstructor {
	for _, s := range e.block.Statements {
		local, ok := s.(*ast.LocalStatement)
		if !ok {
			continue
		}
		for i, n := range local.Names {
			if n.Name == name && n.Type == nil && i < len(local.Values) {
				tc, _ := local.Values[i].(*ast.TableConstructor)
				return tc
			}
		}
	}
	return nil
}

type exportedTable struct {
	keys   []string
	fields map[string]*Type
	open   bool
}

func (t *exportedTable) add(key string, typ *Type) {
	if _, ok := t.fields[key]; ok {
		typ = anyT
	} else {
		t.keys = append(t.keys, key)
	}
	t.fields[key] = typ
}

func (t *exportedTable) finish() *Type {
	fields := make([]TableField, len(t.keys))
	for i, key := range t.keys {
		fields[i] = TableField{Key: key, Type: t.fields[key]}
	}
	var idx *Indexer
	if t.open {
		idx = &Indexer{Key: anyT, Value: anyT}
	}
	return NewTable(fields, idx)
}

func (e exporter) constructor(t *exportedTable, tc *ast.TableConstructor) {
	for _, f := range tc.Fields {
		key, ok := literalFieldName(f)
		if !ok {
			t.open = true
			continue
		}
		if _, nested := f.Value.(*ast.TableConstructor); nested {
			t.add(key, anyT)
			continue
		}
		t.add(key, e.value(f.Value))
	}
}

func (e exporter) table(name string, tc *ast.TableConstructor) *Type {
	t := &exportedTable{fields: map[string]*Type{}}
	e.constructor(t, tc)
	for _, s := range e.block.Statements {
		switch n := s.(type) {
		case *ast.AssignStatement:
			e.assignment(t, name, n)
		case *ast.FunctionDeclaration:
			if n.Name.Name == name {
				e.function(t, n)
			}
			e.uses(t, name, n.Func)
		default:
			e.uses(t, name, s)
		}
	}
	return t.finish()
}

func (e exporter) assignment(t *exportedTable, name string, s *ast.AssignStatement) {
	for i, target := range s.Targets {
		field, ok := fieldOf(target, name)
		if !ok {
			e.uses(t, name, &ast.ExpressionStatement{Expression: target})
			continue
		}
		typ := anyT
		if len(s.Targets) == len(s.Values) {
			if _, nested := s.Values[i].(*ast.TableConstructor); !nested {
				typ = e.value(s.Values[i])
			}
		}
		t.add(field, typ)
	}
	for _, v := range s.Values {
		e.uses(t, name, &ast.ExpressionStatement{Expression: v})
	}
}

func (e exporter) function(t *exportedTable, n *ast.FunctionDeclaration) {
	switch {
	case n.MethodName != "" && len(n.DottedFields) == 0:
		shape := *e.c.functionShapeFromExpr(n.Func).Fn
		shape.Params = append([]*Type{anyT}, shape.Params...)
		t.add(n.MethodName, &Type{Kind: KindFunction, Fn: &shape})
	case n.MethodName == "" && len(n.DottedFields) == 1:
		t.add(n.DottedFields[0], e.c.functionShapeFromExpr(n.Func))
	}
}

func (e exporter) uses(t *exportedTable, name string, n ast.Node) {
	var expr func(*ast.Expression)
	var stmt func(ast.Statement)
	expr = func(x *ast.Expression) {
		if id, ok := (*x).(*ast.Identifier); ok && id.Name == name {
			t.open = true
		}
		if _, ok := fieldOf(*x, name); ok {
			return
		}
		ast.Children(*x, expr, stmt)
	}
	stmt = func(s ast.Statement) {
		switch n := s.(type) {
		case *ast.AssignStatement:
			for _, target := range n.Targets {
				if field, ok := fieldOf(target, name); ok {
					t.add(field, anyT)
				}
			}
		case *ast.FunctionDeclaration:
			if n.Name.Name == name {
				t.open = true
			}
		}
		ast.Children(s, expr, stmt)
	}
	if s, ok := n.(ast.Statement); ok {
		stmt(s)
		return
	}
	ast.Children(n, expr, stmt)
}

func fieldOf(e ast.Expression, name string) (string, bool) {
	idx, ok := e.(*ast.IndexExpression)
	if !ok {
		return "", false
	}
	if id, ok := idx.Object.(*ast.Identifier); !ok || id.Name != name {
		return "", false
	}
	return staticIndexName(idx)
}

func declarationCounts(b *ast.Block) map[string]int {
	counts := map[string]int{}
	for _, s := range b.Statements {
		switch n := s.(type) {
		case *ast.LocalStatement:
			for _, ln := range n.Names {
				counts[ln.Name]++
			}
		case *ast.LocalDestructureStatement:
			for _, bind := range n.Binds {
				counts[bind.Bind]++
			}
		case *ast.LocalFunctionStatement:
			counts[n.Name]++
		case *ast.FunctionDeclaration:
			if len(n.DottedFields) == 0 && n.MethodName == "" {
				counts[n.Name.Name]++
			}
		case *ast.EnumStatement:
			if n.Name != nil {
				counts[n.Name.Name]++
			}
		case *ast.StructStatement:
			if n.Name != nil {
				counts[n.Name.Name]++
			}
		}
	}
	return counts
}

func returnsEarly(stmts []ast.Statement) bool {
	found := false
	var visit func(ast.Statement)
	visit = func(s ast.Statement) {
		if _, ok := s.(*ast.ReturnStatement); ok {
			found = true
		}
		ast.Children(s, nil, visit)
	}
	for _, s := range stmts {
		visit(s)
	}
	return found
}
