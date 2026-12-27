package bytecode

import "github.com/hilthontt/luascript/v3/internal/compiler/ast"

const matchSubjectName = "(match subject)"

func (g *Generator) compileMatch(is *InstructionSet, s *ast.MatchStatement) {
	line := s.Line()
	protosBefore := len(is.Protos)
	base := g.current.locals.nextSlot

	g.openScope()

	g.compileExpression(is, s.Subject)
	subjSlot := g.current.locals.define(matchSubjectName)
	is.define(SetLocal, line, subjSlot)

	endAnchor := &anchor{}
	for i := range s.Arms {
		arm := &s.Arms[i]
		armLine := arm.Line()
		nextAnchor := &anchor{}

		g.openScope()

		require := func(test ast.Expression) {
			g.compileExpression(is, test)
			is.define(JumpIfFalse, armLine, nextAnchor)
		}
		for _, test := range matchTests(arm) {
			require(test)
		}
		for _, bind := range matchBindings(arm) {
			g.compileStatement(is, bind)
		}
		if arm.Guard != nil {
			require(arm.Guard)
		}

		g.compileStatement(is, arm.Body)
		g.closeScope(is, armLine)

		if i < len(s.Arms)-1 {
			is.define(Jump, armLine, endAnchor)
		}
		nextAnchor.line = is.count
	}

	endAnchor.line = is.count
	g.closeCapturingScope(is, line, base, protosBefore)
}

// matchTests returns the conditions that the subject must meet for arm.
func matchTests(arm *ast.MatchStmtArm) []ast.Expression {
	p := &arm.Pattern
	at := ast.BaseNode{Token: arm.Token}

	switch p.Kind {
	case ast.MatchValue:
		var cond ast.Expression
		for _, v := range p.Values {
			eq := matchBinary(at, "==", matchSubject(at), v)
			if cond != nil {
				eq = matchBinary(at, "or", cond, eq)
			}
			cond = eq
		}
		if cond != nil {
			return []ast.Expression{cond}
		}
	case ast.MatchTyped:
		if t := matchTypeTest(at, p.Type); t != nil {
			return []ast.Expression{t}
		}
	case ast.MatchDestructurePos:
		return []ast.Expression{
			matchTypeIs(at, "type", "table"),
			matchBinary(at, "==", matchField(at, "__tag"), matchString(at, p.Tag)),
		}
	case ast.MatchDestructureNamed:
		return []ast.Expression{matchTypeIs(at, "typeof", p.Tag)}
	}
	return nil
}

// matchBindings returns the local declarations for the names that arm binds.
func matchBindings(arm *ast.MatchStmtArm) []ast.Statement {
	p := &arm.Pattern
	at := ast.BaseNode{Token: arm.Token}

	var out []ast.Statement
	bind := func(name string, value ast.Expression) {
		if name != "" && name != "_" {
			out = append(out, &ast.LocalStatement{
				BaseNode: at,
				Names:    []ast.LocalName{{Name: name}},
				Values:   []ast.Expression{value},
			})
		}
	}
	switch p.Kind {
	case ast.MatchTyped:
		bind(p.Bind, matchSubject(at))
	case ast.MatchDestructurePos:
		for i, name := range p.PosBinds {
			bind(name, &ast.IndexExpression{
				BaseNode: at,
				Object:   matchSubject(at),
				Index:    &ast.IntegerLiteral{BaseNode: at, Value: int64(i + 1)},
			})
		}
	case ast.MatchDestructureNamed:
		for _, nb := range p.NamedBinds {
			bind(nb.Bind, matchField(at, nb.Field))
		}
	}
	return out
}

func matchTypeTest(at ast.BaseNode, ty ast.TypeNode) ast.Expression {
	switch t := ty.(type) {
	case *ast.TypePrimitive:
		switch t.Name {
		case "any", "unknown":
			return nil
		case "nil":
			return matchBinary(at, "==", matchSubject(at), &ast.NilLiteral{BaseNode: at})
		}
		return matchTypeIs(at, "type", t.Name)
	case *ast.TypeName:
		return matchTypeIs(at, "typeof", t.Name)
	}
	return nil
}

// matchTypeIs is `fn(subject) == name`. fn is looked up as a global, so a local
// of the same name does not get in the way.
func matchTypeIs(at ast.BaseNode, fn, name string) ast.Expression {
	call := &ast.CallExpression{
		BaseNode: at,
		Func:     &ast.Identifier{BaseNode: at, Name: fn, Global: true},
		Args:     []ast.Expression{matchSubject(at)},
	}
	return matchBinary(at, "==", call, matchString(at, name))
}

func matchSubject(at ast.BaseNode) ast.Expression {
	return &ast.Identifier{BaseNode: at, Name: matchSubjectName}
}

func matchField(at ast.BaseNode, name string) ast.Expression {
	return &ast.IndexExpression{BaseNode: at, Object: matchSubject(at), Index: matchString(at, name), IsDot: true}
}

func matchString(at ast.BaseNode, s string) ast.Expression {
	return &ast.StringLiteral{BaseNode: at, Value: s}
}

func matchBinary(at ast.BaseNode, op string, left, right ast.Expression) ast.Expression {
	return &ast.BinaryExpression{BaseNode: at, Op: op, Left: left, Right: right}
}
