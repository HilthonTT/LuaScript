package typecheck

import "github.com/hilthontt/luascript/v3/internal/compiler/ast"

// mutationScan finds the names and fields a chunk assigns to anywhere, the
// names that a function assigns to although it does not declare them, and the
// fields that a function assigns to.
type mutationScan struct {
	assigned, upval     map[string]bool
	fields, upvalFields map[string]bool
	locals              map[string]bool // of the enclosing function, nil at the top
}

func newMutationScan() mutationScan {
	return mutationScan{map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}, nil}
}

func (c *checker) scanMutations(b *ast.Block) {
	m := newMutationScan()
	m.block(b)
	c.assignedSomewhere, c.upvalMutated = m.assigned, m.upval
	c.assignedFields, c.upvalFields = m.fields, m.upvalFields
}

func (m mutationScan) field(name string) {
	m.fields[name] = true
	if m.locals != nil {
		m.upvalFields[name] = true
	}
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
			if idx, ok := t.(*ast.IndexExpression); ok {
				if name, ok := staticIndexName(idx); ok {
					m.field(name)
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
	case *ast.FunctionDeclaration:
		if n.MethodName != "" {
			m.field(n.MethodName)
		} else if len(n.DottedFields) > 0 {
			m.field(n.DottedFields[len(n.DottedFields)-1])
		}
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
