package typecheck

import "github.com/hilthontt/luascript/v3/internal/compiler/ast"

// mutationScan finds the names a chunk assigns to anywhere, and those that a
// function assigns to although it does not declare them.
type mutationScan struct {
	assigned, upval map[string]bool
	locals          map[string]bool // of the enclosing function, nil at the top
}

func (c *checker) scanMutations(b *ast.Block) {
	c.assignedSomewhere = map[string]bool{}
	c.upvalMutated = map[string]bool{}
	mutationScan{c.assignedSomewhere, c.upvalMutated, nil}.block(b)
}

func (m mutationScan) declare(name string) {
	if m.locals != nil {
		m.locals[name] = true
	}
}

func (m mutationScan) block(b *ast.Block) {
	if b == nil {
		return
	}
	for _, s := range b.Statements {
		m.statement(s)
	}
	if b.Return != nil {
		m.statement(b.Return)
	}
}

func (m mutationScan) statement(s ast.Statement) {
	switch n := s.(type) {
	case *ast.AssignStatement:
		for _, t := range n.Targets {
			name, ok := identName(t)
			if !ok {
				m.exprs(t)
				continue
			}
			m.assigned[name] = true
			if m.locals != nil && !m.locals[name] {
				m.upval[name] = true
			}
		}
		m.exprs(n.Values...)
	case *ast.LocalStatement:
		for _, name := range n.Names {
			m.declare(name.Name)
		}
		m.exprs(n.Values...)
	case *ast.LocalDestructureStatement:
		m.exprs(n.Value)
		for _, b := range n.Binds {
			m.exprs(b.Default)
			m.declare(b.Bind)
		}
	case *ast.LocalFunctionStatement:
		m.declare(n.Name)
		m.function(n.Func)
	case *ast.FunctionDeclaration:
		m.function(n.Func)
	case *ast.ImplStatement:
		for _, member := range n.Members {
			m.function(member.Func)
		}
	case *ast.ExpressionStatement:
		m.exprs(n.Expression)
	case *ast.ReturnStatement:
		m.exprs(n.Values...)
	case *ast.DoStatement:
		m.block(n.Body)
	case *ast.WhileStatement:
		m.exprs(n.Condition)
		m.block(n.Body)
	case *ast.RepeatStatement:
		m.block(n.Body)
		m.exprs(n.Condition)
	case *ast.NumericForStatement:
		m.exprs(n.Start, n.Limit, n.Step)
		m.block(n.Body)
	case *ast.GenericForStatement:
		m.exprs(n.Exprs...)
		m.block(n.Body)
	case *ast.IfStatement:
		for _, cl := range n.Clauses {
			m.exprs(cl.Condition)
			m.block(cl.Body)
		}
		m.block(n.Else)
	case *ast.MatchStatement:
		m.exprs(n.Subject)
		for i := range n.Arms {
			arm := &n.Arms[i]
			m.exprs(arm.Pattern.Values...)
			m.exprs(arm.Guard)
			m.statement(arm.Body)
		}
	case *ast.TryCatchStatement:
		m.block(n.Try)
		m.block(n.Catch)
	case *ast.ThrowStatement:
		m.exprs(n.Value)
	case *ast.DeferStatement:
		m.exprs(n.Call)
	}
}

func (m mutationScan) function(fe *ast.FunctionExpression) {
	if fe == nil {
		return
	}
	m.locals = map[string]bool{}
	for _, p := range fe.Params {
		m.declare(p.Name.Name)
		m.exprs(p.Default)
	}
	m.block(fe.Body)
}

func (m mutationScan) exprs(es ...ast.Expression) {
	for _, e := range es {
		switch n := e.(type) {
		case *ast.FunctionExpression:
			m.function(n)
		case *ast.ParenExpression:
			m.exprs(n.Inner)
		case *ast.UnaryExpression:
			m.exprs(n.Operand)
		case *ast.BinaryExpression:
			m.exprs(n.Left, n.Right)
		case *ast.CallExpression:
			m.exprs(n.Func)
			m.exprs(n.Args...)
		case *ast.MethodCallExpression:
			m.exprs(n.Object)
			m.exprs(n.Args...)
		case *ast.IndexExpression:
			m.exprs(n.Object, n.Index)
		case *ast.TableConstructor:
			for _, f := range n.Fields {
				m.exprs(f.Key, f.Value)
			}
		case *ast.IfExpression:
			for _, cl := range n.Clauses {
				m.exprs(cl.Condition, cl.Value)
			}
			m.exprs(n.Else)
		case *ast.TypeAssertionExpression:
			m.exprs(n.Expr)
		}
	}
}
