package typecheck

import (
	"math"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

func (c *checker) walkExpressionDiscard(e ast.Expression) {
	if e == nil {
		return
	}
	_ = c.typeOfExpression(e)
}

func (c *checker) typeOfExpression(e ast.Expression) *Type {
	if e == nil {
		return nilT
	}
	switch n := e.(type) {
	case *ast.NilLiteral:
		return nilT
	case *ast.BooleanLiteral:
		return NewBooleanLiteral(n.Value, "")
	case *ast.IntegerLiteral:
		return NewNumberLiteral(float64(n.Value), "")
	case *ast.FloatLiteral:
		return NewNumberLiteral(n.Value, "")
	case *ast.StringLiteral:
		return NewStringLiteral(n.Value, "")
	case *ast.VarargExpression:
		return anyT
	case *ast.Identifier:
		if n.Global {
			return c.builtins[n.Name]
		}
		if t, ok := c.env.lookup(n.Name); ok {
			return t
		}
		return anyT
	case *ast.ParenExpression:
		return c.typeOfExpression(n.Inner)
	case *ast.TypeAssertionExpression:
		_ = c.typeOfExpression(n.Expr)
		return c.resolveAST(n.Type)
	case *ast.FunctionExpression:
		shape := c.functionShapeFromExpr(n)
		c.walkFunctionBody(n, shape.Fn)
		return shape
	case *ast.TableConstructor:
		return c.typeOfTableConstructor(n)
	case *ast.IndexExpression:
		return c.typeOfIndex(n)
	case *ast.CallExpression:
		return c.typeOfCall(n)
	case *ast.MethodCallExpression:
		return c.typeOfMethodCall(n)
	case *ast.BinaryExpression:
		return c.typeOfBinary(n)
	case *ast.UnaryExpression:
		return c.typeOfUnary(n)
	case *ast.IfExpression:
		return c.typeOfIfExpression(n)
	}
	return anyT
}

func (c *checker) typeOfIfExpression(e *ast.IfExpression) *Type {
	c.env.push()
	defer c.env.pop()

	arms := make([]*Type, 0, len(e.Clauses)+1)
	for _, cl := range e.Clauses {
		c.walkExpressionDiscard(cl.Condition)

		c.env.push()
		c.applyRefinement(c.refine(cl.Condition, true))
		arms = append(arms, c.typeOfExpression(cl.Value))
		c.env.pop()

		c.applyRefinement(c.refine(cl.Condition, false))
	}
	arms = append(arms, c.typeOfExpression(e.Else))
	return NewUnion(arms...)
}

func (c *checker) typeOfTableConstructor(t *ast.TableConstructor) *Type {
	for _, f := range t.Fields {
		if f.Key != nil {
			c.walkExpressionDiscard(f.Key)
		}
		if f.IsSpread {
			spread := boundOf(c.typeOfExpression(f.Value))
			if spread.Kind != KindAny && spread.Kind != KindTable && spread.Kind != KindUnknown {
				c.errf(f.Value.Line(), "spread-non-table",
					"cannot spread a value of type %q into a table", spread.String())
			}
			continue
		}
		c.walkExpressionDiscard(f.Value)
	}
	return anyT
}

func (c *checker) typeOfIndex(e *ast.IndexExpression) *Type {
	base := c.typeOfExpression(e.Object)
	inOptionalChain := c.chainLink(e, e.Object, e.Optional)
	if inOptionalChain {
		if base.Kind == KindNil {
			return nilT
		}
		base = removeKind(base, KindNil)
	}
	base = boundOf(base)
	if base.Kind == KindAny {
		return anyT
	}
	if base.Kind == KindFunction && base.Fn != nil && base.Fn.Struct != nil {
		if name, ok := staticIndexName(e); ok {
			if t, found := c.implMembers[base.Fn.Struct.Name][name]; found {
				return optionalResult(inOptionalChain, t)
			}
			c.errf(e.Line(), "missing-field",
				"struct %q has no static member %q", base.Fn.Struct.Name, name)
			return anyT
		}
		return anyT
	}
	if base.Kind != KindTable {
		c.errf(e.Line(), "index-non-table",
			"cannot index a value of type %q", base.String())
		return anyT
	}
	if name, ok := staticIndexName(e); ok {
		for _, f := range base.Table.Fields {
			if f.Key == name {
				return optionalResult(inOptionalChain, f.Type)
			}
		}
		if base.Table.Indexer != nil && assignable(stringT, base.Table.Indexer.Key) {
			return optionalResult(inOptionalChain, base.Table.Indexer.Value)
		}
		c.errf(e.Line(), "missing-field",
			"type %q has no field %q", base.String(), name)
		return anyT
	}
	if base.Table.Indexer != nil {
		return optionalResult(inOptionalChain, base.Table.Indexer.Value)
	}
	return anyT
}

// chainLink reports whether the access chain ending in link, whose object was
// just checked, has a `?.` in it: a nil there makes the whole chain nil.
// It remembers the answer for the next link, which keeps long chains linear.
func (c *checker) chainLink(link, object ast.Expression, optional bool) bool {
	optional = optional || c.optionalLink == object
	if optional {
		c.optionalLink = link
	}
	return optional
}

func optionalResult(optional bool, t *Type) *Type {
	if !optional {
		return t
	}
	return Optional(t)
}

func staticIndexName(e *ast.IndexExpression) (string, bool) {
	if id, ok := e.Index.(*ast.StringLiteral); ok {
		return id.Value, true
	}
	if id, ok := e.Index.(*ast.Identifier); ok && e.IsDot {
		return id.Name, true
	}
	return "", false
}

func (c *checker) typeOfCall(call *ast.CallExpression) *Type {
	callee := c.typeOfExpression(call.Func)
	if c.chainLink(call, call.Func, false) {
		defer func() { c.optionalLink = call }() // the arguments may replace it
	}
	fn := callableShape(callee)
	args := make([]*Type, len(call.Args))
	for i, a := range call.Args {
		args[i] = c.typeOfExpressionExpecting(a, contextualParam(fn, i))
	}
	c.invalidateCallRefinements()
	if fn == nil {
		if callee.Kind == KindAny {
			return anyT
		}
		c.errf(call.Line(), "call-non-function",
			"cannot call a value of type %q", callee.String())
		return anyT
	}
	if fn.Struct != nil && c.isNamedStructCall(call) {
		c.checkNamedStructCall(call, fn.Struct)
		return fn.Returns[0]
	}
	c.checkCallArgs(call.Line(), fn, args, c.valueCount(call.Args))
	c.lastCall = callReturns{call, len(fn.Returns)}
	if t := c.requireModuleType(call); t != nil {
		return t
	}
	if len(fn.Returns) == 0 {
		return anyT
	}
	if len(fn.TypeParams) > 0 {
		return c.instantiateCall(call.Line(), fn, args)[0]
	}
	return fn.Returns[0]
}

func callableShape(t *Type) *FunctionShape {
	if t == nil {
		return nil
	}
	if t.Kind == KindFunction {
		return t.Fn
	}
	if t.Kind == KindUnion {
		for _, m := range t.Union {
			if m.Kind == KindFunction {
				return m.Fn
			}
		}
	}
	return nil
}

func (c *checker) typeOfMethodCall(call *ast.MethodCallExpression) *Type {
	recv := c.typeOfExpression(call.Object)
	inOptionalChain := c.chainLink(call, call.Object, call.Optional)
	for _, a := range call.Args {
		c.walkExpressionDiscard(a)
	}
	c.invalidateCallRefinements()

	if inOptionalChain {
		defer func() { c.optionalLink = call }()
		if recv.Kind == KindNil {
			return nilT
		}
		recv = removeKind(recv, KindNil)
	}
	recv = boundOf(recv)
	if recv.Kind != KindTable || recv.Table == nil {
		return anyT
	}
	for _, f := range recv.Table.Fields {
		if f.Key != call.Method {
			continue
		}
		fn := callableShape(f.Type)
		if fn == nil || len(fn.Returns) == 0 {
			return anyT
		}
		return optionalResult(inOptionalChain, fn.Returns[0])
	}
	return anyT
}

// callReturns remembers how many values the call checked last is declared to
// return.
type callReturns struct {
	call    ast.Expression
	returns int
}

// valueCount returns the most values that list, whose last expression was just
// checked, can produce: a trailing `...` or call expands to all of its values.
func (c *checker) valueCount(list []ast.Expression) int {
	if len(list) == 0 {
		return 0
	}
	switch last := list[len(list)-1].(type) {
	case *ast.CallExpression:
		if c.lastCall.call == ast.Expression(last) && c.lastCall.returns > 0 {
			return len(list) - 1 + c.lastCall.returns
		}
		return math.MaxInt
	case *ast.MethodCallExpression, *ast.VarargExpression:
		return math.MaxInt
	}
	return len(list)
}

// checkCallArgs checks args, the types of the argument expressions, which
// produce up to supplied values.
func (c *checker) checkCallArgs(line int, fn *FunctionShape, args []*Type, supplied int) {
	required := 0
	for i, p := range fn.Params {
		if !assignable(nilT, p) {
			required = i + 1
		}
	}

	switch {
	case fn.IsVararg:
		if supplied < required {
			c.errf(line, "arity",
				"call passes %d args, function expects at least %d",
				len(args), required)
			return
		}
		bound := min(len(args), len(fn.Params))
		for i := 0; i < bound; i++ {
			if !assignable(args[i], fn.Params[i]) {
				c.errAssign(line, args[i], fn.Params[i])
			}
		}
		if fn.VarargType != nil && len(args) > len(fn.Params) {
			for _, a := range args[len(fn.Params):] {
				if !assignable(a, fn.VarargType) {
					c.errAssign(line, a, fn.VarargType)
				}
			}
		}
	default:
		if supplied < required {
			c.errf(line, "arity",
				"call passes %d args, function expects at least %d",
				len(args), required)
			return
		}
		if len(args) > len(fn.Params) {
			c.errf(line, "arity",
				"call passes %d args, function expects at most %d",
				len(args), len(fn.Params))
			return
		}
		for i, a := range args {
			if !assignable(a, fn.Params[i]) {
				c.errAssign(line, a, fn.Params[i])
			}
		}
	}
}

func (c *checker) isNamedStructCall(call *ast.CallExpression) bool {
	if len(call.Args) != 1 {
		return false
	}
	_, ok := call.Args[0].(*ast.TableConstructor)
	return ok
}

func (c *checker) checkNamedStructCall(call *ast.CallExpression, sc *StructCtor) {
	lit := call.Args[0].(*ast.TableConstructor)

	declared := make(map[string]*Type, len(sc.Shape.Fields))
	for _, f := range sc.Shape.Fields {
		declared[f.Key] = f.Type
	}

	provided := map[string]bool{}
	for _, f := range lit.Fields {
		id, ok := f.Key.(*ast.Identifier)
		if !ok || f.IsBracketed {
			c.errf(call.Line(), "struct-bad-field",
				"struct %q is constructed with named fields (`%s{ field = value }`)",
				sc.Name, sc.Name)
			continue
		}
		want, known := declared[id.Name]
		if !known {
			c.errf(call.Line(), "struct-unknown-field",
				"struct %q has no field %q", sc.Name, id.Name)
			continue
		}
		provided[id.Name] = true
		got := c.typeOfExpressionExpecting(f.Value, want)
		if !assignable(got, want) {
			c.errAssign(call.Line(), got, want)
		}
	}
	for _, f := range sc.Shape.Fields {
		if provided[f.Key] {
			continue
		}
		if !assignable(nilT, f.Type) {
			c.errf(call.Line(), "struct-missing-field",
				"struct %q is missing required field %q", sc.Name, f.Key)
		}
	}
}

func (c *checker) typeOfBinary(e *ast.BinaryExpression) *Type {
	left := c.typeOfExpression(e.Left)

	var right *Type
	switch e.Op {
	case "??":
		right = c.typeOfExpression(e.Right)
	case "and", "or":
		positive := e.Op == "and"
		leftR := c.refineOperand(e.Left, positive)
		c.env.push()
		c.applyRefinement(leftR)
		right = c.typeOfExpression(e.Right)
		c.env.pop()
		c.chainMemo = chainRefinement{
			node:     e,
			positive: positive,
			r:        mergeRefine(leftR, c.refine(e.Right, positive)),
		}
	default:
		right = c.typeOfExpression(e.Right)
	}

	switch e.Op {
	case "??":
		lhs := removeKind(left, KindNil)
		if lhs.Kind == KindNever {
			return right
		}
		return NewUnion(lhs, right)
	case "+", "-", "*", "/", "//", "%", "^", "&", "|", "~", "<<", ">>":
		c.requireNumber(e.Line(), left, right)
		if left.Kind == KindAny || right.Kind == KindAny {
			return anyT
		}
		return numberT
	case "..":
		c.requireStringLike(e.Line(), left)
		c.requireStringLike(e.Line(), right)
		if left.Kind == KindAny || right.Kind == KindAny {
			return anyT
		}
		return stringT
	case "==", "~=":
		return booleanT
	case "<", "<=", ">", ">=":
		if !sameOrderable(left, right) {
			c.errf(e.Line(), "compare-mismatch",
				"cannot compare %q with %q", left.String(), right.String())
		}
		return booleanT
	case "and":
		falsy := falsyPart(left)
		if falsy.Kind == KindNever {
			return right
		}
		return NewUnion(falsy, right)
	case "or":
		truthy := truthyPart(left)
		if truthy.Kind == KindNever {
			return right
		}
		return NewUnion(truthy, right)
	}
	return anyT
}

func (c *checker) typeOfUnary(e *ast.UnaryExpression) *Type {
	t := c.typeOfExpression(e.Operand)
	switch e.Op {
	case "-", "~":
		if !assignable(t, numberT) {
			c.errAssign(e.Line(), t, numberT)
		}
		if e.Op == "-" && t.Kind == KindLiteral && t.Lit != nil && t.Lit.Base == KindNumber {
			return NewNumberLiteral(-t.Lit.Num, "")
		}
		return numberT
	case "not":
		return booleanT
	case "#":
		if !(assignable(t, stringT) || t.Kind == KindTable || t.Kind == KindAny) {
			c.errf(e.Line(), "length-bad-operand",
				"the # operator expects a string or table, got %q", t.String())
		}
		return numberT
	}
	return anyT
}

func (c *checker) requireNumber(line int, ts ...*Type) {
	for _, t := range ts {
		if !assignable(t, numberT) {
			c.errAssign(line, t, numberT)
		}
	}
}

func (c *checker) requireStringLike(line int, t *Type) {
	if assignable(t, stringT) || assignable(t, numberT) {
		return
	}
	c.errf(line, "concat-bad-operand",
		"the .. operator expects string or number, got %q", t.String())
}

func sameOrderable(a, b *Type) bool {
	if a.Kind == KindAny || b.Kind == KindAny {
		return true
	}
	return (assignable(a, numberT) && assignable(b, numberT)) ||
		(assignable(a, stringT) && assignable(b, stringT))
}

// falsyPart is what `x and y` can yield from x: its nil and false members
// (a plain boolean can only pass through as false).
func falsyPart(t *Type) *Type {
	t = keepKinds(t, KindNil, KindBoolean)
	if t == nil || t.Kind == KindAny || t.Kind == KindUnknown {
		return t
	}
	members := []*Type{t}
	if t.Kind == KindUnion {
		members = t.Union
	}
	out := make([]*Type, 0, len(members))
	for _, m := range members {
		switch {
		case m.Kind == KindBoolean:
			out = append(out, NewBooleanLiteral(false, ""))
		case m.Kind == KindLiteral && m.Lit != nil && m.Lit.Base == KindBoolean && m.Lit.Bool:
			// true never short-circuits an `and`.
		default:
			out = append(out, m)
		}
	}
	return NewUnion(out...)
}

// truthyPart is what `x or y` can yield from x: everything but nil and the
// literal false.
func truthyPart(t *Type) *Type {
	t = removeKind(t, KindNil)
	if t == nil || t.Kind == KindAny || t.Kind == KindUnknown {
		return t
	}
	members := []*Type{t}
	if t.Kind == KindUnion {
		members = t.Union
	}
	out := make([]*Type, 0, len(members))
	for _, m := range members {
		if m.Kind == KindLiteral && m.Lit != nil && m.Lit.Base == KindBoolean && !m.Lit.Bool {
			continue
		}
		out = append(out, m)
	}
	return NewUnion(out...)
}
