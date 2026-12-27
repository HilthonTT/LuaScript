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
	if b != nil {
		m.statement(b)
	}
}

func (m mutationScan) statement(s ast.Statement) {
	switch n := s.(type) {
	case *ast.AssignStatement:
		for _, t := range n.Targets {
			if name, ok := identName(t); ok {
				m.assigned[name] = true
				if m.locals != nil && !m.locals[name] {
					m.upval[name] = true
				}
			}
		}
	case *ast.LocalStatement:
		for _, name := range n.Names {
			m.declare(name.Name)
		}
	case *ast.LocalDestructureStatement:
		for _, b := range n.Binds {
			m.declare(b.Bind)
		}
	case *ast.LocalFunctionStatement:
		m.declare(n.Name)
	}
	ast.Children(s, m.expression, m.statement)
}

func (m mutationScan) expression(e *ast.Expression) {
	if fe, ok := (*e).(*ast.FunctionExpression); ok {
		m.locals = map[string]bool{}
		for _, p := range fe.Params {
			m.declare(p.Name.Name)
		}
	}
	ast.Children(*e, m.expression, m.statement)
}
