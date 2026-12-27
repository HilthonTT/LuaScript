package typecheck

import "github.com/hilthontt/luascript/v3/internal/compiler/ast"

func (c *checker) blockTerminates(b *ast.Block) bool {
	return b != nil && !containsGoto(b) && c.blockTerminatesNoGoto(b)
}

func (c *checker) blockTerminatesNoGoto(b *ast.Block) bool {
	if b == nil {
		return false
	}
	if b.Return != nil {
		return true
	}
	if len(b.Statements) == 0 {
		return false
	}
	return c.statementTerminates(b.Statements[len(b.Statements)-1])
}

func (c *checker) statementTerminates(s ast.Statement) bool {
	switch n := s.(type) {
	case *ast.ReturnStatement, *ast.BreakStatement, *ast.ContinueStatement,
		*ast.ThrowStatement:
		return true
	case *ast.ExpressionStatement:
		return c.isErrorCall(n.Expression)
	case *ast.DoStatement:
		return c.blockTerminatesNoGoto(n.Body)
	case *ast.IfStatement:
		if n.Else == nil || !c.blockTerminatesNoGoto(n.Else) {
			return false
		}
		for _, cl := range n.Clauses {
			if !c.blockTerminatesNoGoto(cl.Body) {
				return false
			}
		}
		return true
	}
	return false
}

func (c *checker) isErrorCall(e ast.Expression) bool {
	call, ok := e.(*ast.CallExpression)
	if !ok {
		return false
	}
	fn, ok := call.Func.(*ast.Identifier)
	return ok && fn.Name == "error" && c.builtinInScope("error")
}

func containsGoto(s ast.Statement) bool {
	if _, ok := s.(*ast.GotoStatement); ok {
		return true
	}
	found := false
	ast.Children(s, nil, func(child ast.Statement) { found = found || containsGoto(child) })
	return found
}

// hasDirectContinue reports a `continue` in s that belongs to the loop around it.
func hasDirectContinue(s ast.Statement) bool {
	switch s.(type) {
	case *ast.ContinueStatement:
		return true
	case *ast.WhileStatement, *ast.RepeatStatement, *ast.NumericForStatement, *ast.GenericForStatement:
		return false
	}
	found := false
	ast.Children(s, nil, func(child ast.Statement) { found = found || hasDirectContinue(child) })
	return found
}

func assertCondition(e ast.Expression) (ast.Expression, bool) {
	call, ok := e.(*ast.CallExpression)
	if !ok || len(call.Args) < 1 {
		return nil, false
	}
	fn, ok := call.Func.(*ast.Identifier)
	if !ok || fn.Name != "assert" {
		return nil, false
	}
	return call.Args[0], true
}
