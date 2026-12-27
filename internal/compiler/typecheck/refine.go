package typecheck

import (
	"maps"
	"slices"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

type refinement map[string]*Type

// maxRefineDepth caps how far refine descends into a condition, so a
// pathologically nested condition costs bounded work; past the cap a
// sub-condition simply contributes no narrowing.
const maxRefineDepth = 4096

// chainRefinement remembers the refinement typeOfBinary derived for the
// `and`/`or` node it last finished, so that the parent in a left-deep chain
// (a and b and c ...) reuses it instead of re-walking the whole chain, which
// made checking such chains quadratic.
type chainRefinement struct {
	node     *ast.BinaryExpression
	positive bool
	r        refinement
}

// refineOperand is refine for the left operand of an `and`/`or` whose type
// was just computed.
func (c *checker) refineOperand(left ast.Expression, positive bool) refinement {
	inner := left
	for {
		p, ok := inner.(*ast.ParenExpression)
		if !ok {
			break
		}
		inner = p.Inner
	}
	if m := c.chainMemo; m.node != nil && ast.Expression(m.node) == inner && m.positive == positive {
		c.chainMemo = chainRefinement{}
		return m.r
	}
	return c.refine(left, positive)
}

func (c *checker) refine(cond ast.Expression, positive bool) refinement {
	return c.refineAt(cond, positive, 0)
}

func (c *checker) refineAt(cond ast.Expression, positive bool, depth int) refinement {
	if depth > maxRefineDepth {
		return nil
	}
	switch n := cond.(type) {
	case *ast.ParenExpression:
		return c.refineAt(n.Inner, positive, depth+1)

	case *ast.UnaryExpression:
		if n.Op == "not" {
			return c.refineAt(n.Operand, !positive, depth+1)
		}

	case *ast.Identifier:
		return c.refineTruthiness(n.Name, positive)

	case *ast.BinaryExpression:
		return c.refineBinary(n, positive, depth)
	}
	return nil
}

func (c *checker) refineTruthiness(name string, positive bool) refinement {
	t, ok := c.env.lookup(name)
	if !ok || t == nil {
		return nil
	}
	if positive {
		nt := removeKind(t, KindNil)
		if Same(nt, t) {
			return nil
		}
		return refinement{name: nt}
	}
	falsy := keepKinds(t, KindNil, KindBoolean)
	if falsy.Kind == KindNever || Same(falsy, t) {
		return nil
	}
	return refinement{name: falsy}
}

func (c *checker) refineBinary(n *ast.BinaryExpression, positive bool, depth int) refinement {
	switch n.Op {
	case "and":
		if positive {
			return mergeRefine(c.refineAt(n.Left, true, depth+1), c.refineAt(n.Right, true, depth+1))
		}
		return nil

	case "or":
		if !positive {
			return mergeRefine(c.refineAt(n.Left, false, depth+1), c.refineAt(n.Right, false, depth+1))
		}
		return nil

	case "==", "~=":
		eq := (n.Op == "==") == positive
		return c.refineEquality(n.Left, n.Right, eq)
	}
	return nil
}

func (c *checker) refineEquality(a, b ast.Expression, eq bool) refinement {
	for range 2 { // either operand may be the one that is tested
		if name, guard, ok := typeGuardTarget(a); ok && c.builtinInScope(guard) {
			if lit, ok := stringLitValue(b); ok {
				if k, ok := kindForTypeString(lit); ok {
					return c.refineKind(name, k, eq)
				}
				return nil
			}
		}
		if name, ok := identName(a); ok {
			if isNilLiteral(b) {
				return c.refineKind(name, KindNil, eq)
			}
			if lit := c.staticLiteralType(b); lit != nil {
				return c.refineLiteral(name, lit, eq)
			}
		}
		a, b = b, a
	}
	return nil
}

func (c *checker) staticLiteralType(e ast.Expression) *Type {
	switch n := e.(type) {
	case *ast.ParenExpression:
		return c.staticLiteralType(n.Inner)
	case *ast.StringLiteral:
		return NewStringLiteral(n.Value, "")
	case *ast.IntegerLiteral:
		return NewNumberLiteral(float64(n.Value), "")
	case *ast.FloatLiteral:
		return NewNumberLiteral(n.Value, "")
	case *ast.BooleanLiteral:
		return NewBooleanLiteral(n.Value, "")
	case *ast.IndexExpression:
		base, ok := n.Object.(*ast.Identifier)
		if !ok {
			return nil
		}
		name, ok := staticIndexName(n)
		if !ok {
			return nil
		}
		bt, ok := c.env.lookup(base.Name)
		if !ok || bt == nil || bt.Kind != KindTable || bt.Table == nil {
			return nil
		}
		for _, f := range bt.Table.Fields {
			if f.Key == name && f.Type != nil && f.Type.Kind == KindLiteral {
				return f.Type
			}
		}
	}
	return nil
}

func narrowToLiteral(t, lit *Type) *Type {
	if t == nil || lit == nil {
		return nil
	}
	switch t.Kind {
	case KindAny, KindUnknown:
		return lit
	case KindUnion:
		kept := make([]*Type, 0, 1)
		for _, m := range t.Union {
			if Same(m, lit) || (m.Kind != KindLiteral && m.Kind == baseKind(lit)) {
				kept = append(kept, lit)
				break
			}
		}
		return NewUnion(kept...)
	}
	if Same(t, lit) {
		return t
	}
	if t.Kind == baseKind(lit) {
		return lit
	}
	return neverT
}

func removeLiteral(t, lit *Type) *Type {
	return keepMembers(t, func(m *Type) bool { return !Same(m, lit) })
}

// narrowed is the refinement that gives name the type narrow makes of its current
// one, or nil when that says nothing new.
func (c *checker) narrowed(name string, narrow func(*Type) *Type) refinement {
	t, ok := c.env.lookup(name)
	if !ok || t == nil {
		return nil
	}
	nt := narrow(t)
	if Same(nt, t) {
		return nil
	}
	return refinement{name: nt}
}

func (c *checker) refineKind(name string, k Kind, eq bool) refinement {
	return c.narrowed(name, func(t *Type) *Type {
		if eq {
			return narrowToKind(t, k)
		}
		return removeKind(t, k)
	})
}

func (c *checker) refineLiteral(name string, lit *Type, eq bool) refinement {
	return c.narrowed(name, func(t *Type) *Type {
		if eq {
			return narrowToLiteral(t, lit)
		}
		return removeLiteral(t, lit)
	})
}

func (c *checker) applyRefinement(r refinement) {
	for name, t := range r {
		c.env.defineRefined(name, t)
	}
}

func mergeRefine(a, b refinement) refinement {
	switch {
	case len(a) == 0:
		return b
	case len(b) == 0:
		return a
	}
	out := make(refinement, len(a)+len(b))
	maps.Copy(out, a)
	maps.Copy(out, b)
	return out
}

// keepMembers returns the members of t, a union or a single type, that keep accepts.
func keepMembers(t *Type, keep func(*Type) bool) *Type {
	if t.Kind == KindUnion {
		kept := make([]*Type, 0, len(t.Union))
		for _, m := range t.Union {
			if keep(m) {
				kept = append(kept, m)
			}
		}
		return NewUnion(kept...)
	}
	if keep(t) {
		return t
	}
	return neverT
}

func isDynamic(t *Type) bool { return t == nil || t.Kind == KindAny || t.Kind == KindUnknown }

func narrowToKind(t *Type, k Kind) *Type {
	if isDynamic(t) {
		if p := primitiveForKind(k); t != nil && p != nil {
			return p
		}
		return t
	}
	return keepMembers(t, func(m *Type) bool { return baseKind(m) == k })
}

func removeKind(t *Type, k Kind) *Type {
	if isDynamic(t) {
		return t
	}
	return keepMembers(t, func(m *Type) bool { return baseKind(m) != k })
}

func keepKinds(t *Type, kinds ...Kind) *Type {
	if isDynamic(t) {
		return t
	}
	return keepMembers(t, func(m *Type) bool { return slices.Contains(kinds, baseKind(m)) })
}

func primitiveForKind(k Kind) *Type {
	switch k {
	case KindNumber:
		return numberT
	case KindString:
		return stringT
	case KindBoolean:
		return booleanT
	case KindNil:
		return nilT
	}
	return nil
}

func kindForTypeString(s string) (Kind, bool) {
	switch s {
	case "number":
		return KindNumber, true
	case "string":
		return KindString, true
	case "boolean":
		return KindBoolean, true
	case "nil":
		return KindNil, true
	case "table":
		return KindTable, true
	case "function":
		return KindFunction, true
	}
	return 0, false
}

func typeGuardTarget(e ast.Expression) (target, guardFn string, ok bool) {
	call, isCall := e.(*ast.CallExpression)
	if !isCall || len(call.Args) != 1 {
		return "", "", false
	}
	fn, isIdent := call.Func.(*ast.Identifier)
	if !isIdent || (fn.Name != "type" && fn.Name != "typeof") {
		return "", "", false
	}
	target, ok = identName(call.Args[0])
	return target, fn.Name, ok
}

func identName(e ast.Expression) (string, bool) {
	if p, ok := e.(*ast.ParenExpression); ok {
		return identName(p.Inner)
	}
	if id, ok := e.(*ast.Identifier); ok {
		return id.Name, true
	}
	return "", false
}

func stringLitValue(e ast.Expression) (string, bool) {
	if p, ok := e.(*ast.ParenExpression); ok {
		return stringLitValue(p.Inner)
	}
	if s, ok := e.(*ast.StringLiteral); ok {
		return s.Value, true
	}
	return "", false
}

func isNilLiteral(e ast.Expression) bool {
	if p, ok := e.(*ast.ParenExpression); ok {
		return isNilLiteral(p.Inner)
	}
	_, ok := e.(*ast.NilLiteral)
	return ok
}
