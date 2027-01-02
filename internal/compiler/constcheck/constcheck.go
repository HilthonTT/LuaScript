package constcheck

import (
	"fmt"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/diag"
)

func Check(prog *ast.Program) error {
	if prog == nil || prog.Block == nil {
		return nil
	}
	c := &checker{}
	c.stmt(prog.Block)
	if len(c.errors) == 0 {
		return nil
	}
	return &Errors{c.errors}
}

type Errors struct {
	list []diag.Issue
}

func (e *Errors) Issues() []diag.Issue { return e.list }

func (e *Errors) Error() string {
	lines := make([]string, len(e.list))
	for i, is := range e.list {
		lines[i] = fmt.Sprintf("%s at line %d.", is.Message, is.Line)
	}
	return strings.Join(lines, "\n")
}

type checker struct {
	scopes []map[string]string
	errors []diag.Issue
}

func (c *checker) pushScope() {
	c.scopes = append(c.scopes, map[string]string{})
}

func (c *checker) popScope() {
	c.scopes = c.scopes[:len(c.scopes)-1]
}

func (c *checker) define(name, attrib string) {
	c.scopes[len(c.scopes)-1][name] = attrib
}

func (c *checker) attribOf(name string) (string, bool) {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if a, ok := c.scopes[i][name]; ok {
			return a, true
		}
	}
	return "", false
}

func (c *checker) checkTarget(name string, line int) {
	if a, ok := c.attribOf(name); ok && a != "" {
		c.errors = append(c.errors, diag.Issue{
			Line: line, Message: fmt.Sprintf("cannot assign to %s variable '%s'", a, name)})
	}
}

// scoped checks body in a new scope that declares names.
func (c *checker) scoped(body ast.Statement, names ...string) {
	c.pushScope()
	for _, name := range names {
		c.define(name, "")
	}
	c.stmt(body)
	c.popScope()
}

func (c *checker) stmt(s ast.Statement) {
	body := c.stmt // how to check the blocks inside s
	switch n := s.(type) {
	case *ast.Block:
		c.pushScope()
		defer c.popScope()
	case *ast.LocalStatement:
		defer func() {
			for _, ln := range n.Names {
				c.define(ln.Name, ln.Attrib)
			}
		}()
	case *ast.LocalDestructureStatement:
		c.expr(&n.Value)
		for i := range n.Binds {
			if b := &n.Binds[i]; b.Default != nil {
				c.expr(&b.Default)
			}
			c.define(n.Binds[i].Bind, "")
		}
		return
	case *ast.LocalFunctionStatement:
		c.define(n.Name, "")
	case *ast.FunctionDeclaration:
		if len(n.DottedFields) == 0 && n.MethodName == "" {
			c.checkTarget(n.Name.Name, n.Line())
		}
	case *ast.AssignStatement:
		for _, t := range n.Targets {
			if id, ok := t.(*ast.Identifier); ok {
				c.checkTarget(id.Name, n.Line())
			}
		}
	case *ast.RepeatStatement: // the condition sees the locals of the body
		c.pushScope()
		defer c.popScope()
		body = func(b ast.Statement) { ast.Children(b, c.expr, c.stmt) }
	case *ast.NumericForStatement:
		body = func(b ast.Statement) { c.scoped(b, n.Name) }
	case *ast.GenericForStatement:
		body = func(b ast.Statement) { c.scoped(b, n.Names...) }
	case *ast.MatchStatement:
		c.expr(&n.Subject)
		for i := range n.Arms {
			arm := &n.Arms[i]
			for j := range arm.Pattern.Values {
				c.expr(&arm.Pattern.Values[j])
			}
			c.pushScope()
			for _, name := range arm.Pattern.Binders() {
				c.define(name, "")
			}
			if arm.Guard != nil {
				c.expr(&arm.Guard)
			}
			c.stmt(arm.Body)
			c.popScope()
		}
		return
	case *ast.TryCatchStatement:
		c.stmt(n.Try)
		if n.CatchVar != nil {
			c.scoped(n.Catch, n.CatchVar.Name)
		} else {
			c.stmt(n.Catch)
		}
		return
	case *ast.EnumStatement:
		if n.Name != nil {
			c.define(n.Name.Name, "")
		}
	case *ast.StructStatement:
		if n.Name != nil {
			c.define(n.Name.Name, "")
		}
	}
	ast.Children(s, c.expr, body)
}

func (c *checker) expr(e *ast.Expression) {
	if fe, ok := (*e).(*ast.FunctionExpression); ok {
		c.pushScope()
		defer c.popScope()
		for _, p := range fe.Params {
			c.define(p.Name.Name, "")
		}
	}
	ast.Children(*e, c.expr, c.stmt)
}
