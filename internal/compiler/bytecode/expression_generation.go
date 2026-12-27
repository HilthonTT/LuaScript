package bytecode

import (
	"fmt"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

func (g *Generator) compileExpression(is *InstructionSet, exp ast.Expression) {
	if exp == nil {
		return
	}
	line := exp.Line()
	switch e := exp.(type) {
	case *ast.NilLiteral:
		is.define(LoadNil, line, 1)
	case *ast.BooleanLiteral:
		if e.Value {
			is.define(LoadTrue, line)
		} else {
			is.define(LoadFalse, line)
		}
	case *ast.IntegerLiteral:
		is.define(LoadInt, line, e.Value)
	case *ast.FloatLiteral:
		is.define(LoadFloat, line, e.Value)
	case *ast.StringLiteral:
		is.define(LoadString, line, e.Value)
	case *ast.VarargExpression:
		is.define(LoadVararg, line, 1)
	case *ast.Identifier:
		if e.Global {
			is.define(GetGlobal, line, e.Name)
			return
		}
		g.compileLoadName(is, e.Name, line)
	case *ast.FunctionExpression:
		g.compileFunctionExpression(is, e)
	case *ast.TableConstructor:
		g.compileTableConstructor(is, e)
	case *ast.IndexExpression, *ast.CallExpression, *ast.MethodCallExpression:
		g.compileChain(is, e, 1)
	case *ast.BinaryExpression:
		g.compileBinary(is, e)
	case *ast.UnaryExpression:
		g.compileUnary(is, e)
	case *ast.IfExpression:
		g.compileIfExpression(is, e)
	case *ast.ParenExpression:
		g.compileExpression(is, e.Inner)
	case *ast.TypeAssertionExpression:
		g.compileExpression(is, e.Expr)
	default:
		panic(fmt.Sprintf("bytecode: unsupported expression %T", exp))
	}
}

// compileExpressionMulti leaves nresults values on the stack, or every value
// of a call or `...` when nresults is -1.
func (g *Generator) compileExpressionMulti(is *InstructionSet, exp ast.Expression, nresults int) {
	switch e := exp.(type) {
	case *ast.CallExpression, *ast.MethodCallExpression:
		g.compileChain(is, e, nresults)
	case *ast.VarargExpression:
		is.define(LoadVararg, e.Line(), nresults)
	default:
		g.compileExpression(is, exp)
		if nresults > 1 {
			is.define(LoadNil, exp.Line(), nresults-1)
		}
	}
}

// compileChain compiles an index or call. An optional chain gives exactly one
// value, which is padded or dropped to fit nresults.
func (g *Generator) compileChain(is *InstructionSet, exp ast.Expression, nresults int) {
	if g.chainHasOptional(exp) {
		end := &anchor{}
		g.compileChainLink(is, exp, end)
		end.line = is.count
		if nresults > 1 {
			is.define(LoadNil, exp.Line(), nresults-1)
		} else if nresults == 0 {
			is.define(Pop, exp.Line(), 1)
		}
		return
	}
	switch e := exp.(type) {
	case *ast.IndexExpression:
		g.compileExpression(is, e.Object)
		g.emitIndex(is, e)
	case *ast.CallExpression:
		g.compileExpression(is, e.Func)
		g.emitCall(is, e.Line(), "", e.Args, nresults)
	case *ast.MethodCallExpression:
		g.compileExpression(is, e.Object)
		g.emitCall(is, e.Line(), e.Method, e.Args, nresults)
	}
}

func (g *Generator) compileLoadName(is *InstructionSet, name string, line int) {
	if slot, ok := g.current.locals.lookupLocal(name); ok {
		is.define(GetLocal, line, slot)
		return
	}
	if idx, ok := g.resolveUpvalue(g.current, name); ok {
		is.define(GetUpvalue, line, idx)
		return
	}
	is.define(GetGlobal, line, name)
}

func (g *Generator) compileStoreName(is *InstructionSet, name string, line int) {
	if slot, ok := g.current.locals.lookupLocal(name); ok {
		is.define(SetLocal, line, slot)
		return
	}
	if idx, ok := g.resolveUpvalue(g.current, name); ok {
		is.define(SetUpvalue, line, idx)
		return
	}
	is.define(SetGlobal, line, name)
}

func (g *Generator) resolveUpvalue(ctx *funcCtx, name string) (int, bool) {
	if ctx.parent == nil {
		return 0, false
	}
	if slot, ok := ctx.parent.locals.lookupLocal(name); ok {
		return addUpvalue(ctx, name, true, slot), true
	}
	if parentIdx, ok := g.resolveUpvalue(ctx.parent, name); ok {
		return addUpvalue(ctx, name, false, parentIdx), true
	}
	return 0, false
}

func addUpvalue(ctx *funcCtx, name string, inStack bool, index int) int {
	for i, u := range ctx.upvals {
		if u.Name == name && u.InStack == inStack && u.Index == index {
			return i
		}
	}
	ctx.upvals = append(ctx.upvals, UpvalueDesc{Name: name, InStack: inStack, Index: index})
	return len(ctx.upvals) - 1
}

// emitIndex indexes the object on top of the stack.
func (g *Generator) emitIndex(is *InstructionSet, e *ast.IndexExpression) {
	if name, ok := dotName(e); ok {
		is.define(GetField, e.Line(), name)
		return
	}
	g.compileExpression(is, e.Index)
	is.define(GetTable, e.Line())
}

// dotName returns the constant field name of `t.name`.
func dotName(e *ast.IndexExpression) (string, bool) {
	s, ok := e.Index.(*ast.StringLiteral)
	if !ok || !e.IsDot {
		return "", false
	}
	return s.Value, true
}

// emitCall calls the function on top of the stack, or the method of the object
// there. MarkArgs lets the VM count the values of a multi-value last argument.
func (g *Generator) emitCall(is *InstructionSet, line int, method string, args []ast.Expression, nresults int) {
	nargs := len(args)
	variadic := nargs > 0 && isMultiValue(args[nargs-1])
	if variadic {
		is.define(MarkArgs, line)
	}
	if method != "" {
		is.define(Self, line, method)
		nargs++
	}
	g.compileExpressionList(is, args)
	if variadic {
		nargs = -1
	}
	is.define(Call, line, nargs, nresults)
}

// compileExpressionList compiles each expression to one value, except that a
// multi-value last one keeps all of its values. It reports whether it did.
func (g *Generator) compileExpressionList(is *InstructionSet, list []ast.Expression) bool {
	for i, e := range list {
		if i == len(list)-1 && isMultiValue(e) {
			g.compileExpressionMulti(is, e, -1)
			return true
		}
		g.compileExpression(is, e)
	}
	return false
}

func isMultiValue(e ast.Expression) bool {
	switch e.(type) {
	case *ast.CallExpression, *ast.MethodCallExpression, *ast.VarargExpression:
		return true
	}
	return false
}

func (g *Generator) compileIfExpression(is *InstructionSet, e *ast.IfExpression) {
	endAnchor := &anchor{}
	for _, c := range e.Clauses {
		g.compileExpression(is, c.Condition)
		nextAnchor := &anchor{}
		is.define(JumpIfFalse, e.Line(), nextAnchor)
		g.compileExpression(is, c.Value)
		is.define(Jump, e.Line(), endAnchor)
		nextAnchor.line = is.count
	}
	g.compileExpression(is, e.Else)
	endAnchor.line = is.count
}

func (g *Generator) compileFunctionExpression(is *InstructionSet, e *ast.FunctionExpression) {
	g.compileNamedFunction(is, e, g.funcNames[e])
}

func (g *Generator) compileNamedFunction(is *InstructionSet, e *ast.FunctionExpression, name string) {
	if name == "" {
		name = fmt.Sprintf("anon@%d", e.Line())
	}
	parent := g.pushFunction(name, e.Params, e.IsVararg)
	g.compileParamDefaults(g.current.is, e.Params)
	if e.Body != nil {
		g.compileBlock(g.current.is, e.Body)
	}
	idx := g.popFunction(parent, e.Line())
	is.define(Closure, e.Line(), idx)
}

func (g *Generator) compileParamDefaults(is *InstructionSet, params []ast.TypedParam) {
	for slot, p := range params {
		if p.Default == nil {
			continue
		}
		line := p.Default.Line()
		is.define(GetLocal, line, slot)
		is.define(LoadNil, line, 1)
		is.define(Eq, line)
		skip := &anchor{}
		is.define(JumpIfFalse, line, skip)
		g.compileExpression(is, p.Default)
		is.define(SetLocal, line, slot)
		skip.line = is.count
	}
}

func (g *Generator) compileTableConstructor(is *InstructionSet, t *ast.TableConstructor) {
	if tableHasSpread(t) {
		g.compileSpreadTable(is, t)
		return
	}
	arrayHint, hashHint := 0, 0
	for _, f := range t.Fields {
		if f.Key == nil {
			arrayHint++
		} else {
			hashHint++
		}
	}
	is.define(NewTable, t.Line(), arrayHint, hashHint)

	lastIdx := len(t.Fields) - 1
	arrayIdx := 1
	for i, f := range t.Fields {
		if i == lastIdx && f.Key == nil && isMultiValue(f.Value) {
			is.define(MarkArgs, t.Line())
			g.compileExpressionMulti(is, f.Value, -1)
			is.define(SetList, t.Line(), -1, arrayIdx-1)
			continue
		}
		is.define(Dup, t.Line())
		if f.Key != nil {
			g.emitKeyedField(is, t.Line(), f)
			continue
		}
		is.define(LoadInt, t.Line(), int64(arrayIdx))
		arrayIdx++
		g.compileExpression(is, f.Value)
		is.define(SetTable, t.Line())
	}
}

// emitKeyedField stores `[key] = value` or `name = value` in the table on top
// of the stack, consuming it.
func (g *Generator) emitKeyedField(is *InstructionSet, line int, f ast.TableField) {
	if f.IsBracketed {
		g.compileExpression(is, f.Key)
		g.compileExpression(is, f.Value)
		is.define(SetTable, line)
		return
	}
	g.compileExpression(is, f.Value)
	is.define(SetField, line, f.Key.(*ast.Identifier).Name)
}

func (g *Generator) compileBinary(is *InstructionSet, e *ast.BinaryExpression) {
	switch e.Op {
	case "??":
		g.compileExpression(is, e.Left)
		g.emitNilDefault(is, e.Line(), e.Right)
		return
	case "and", "or":
		g.compileExpression(is, e.Left)
		end := &anchor{}
		op := JumpIfFalseKeep
		if e.Op == "or" {
			op = JumpIfTrueKeep
		}
		is.define(op, e.Line(), end)
		g.compileExpression(is, e.Right)
		end.line = is.count
		return
	}

	g.compileExpression(is, e.Left)
	g.compileExpression(is, e.Right)
	op, ok := binaryOpcodes[e.Op]
	if !ok {
		panic(fmt.Sprintf("bytecode: unknown binary operator %q", e.Op))
	}
	if op == Concat {
		is.define(op, e.Line(), 2)
		return
	}
	is.define(op, e.Line())
}

func (g *Generator) compileUnary(is *InstructionSet, e *ast.UnaryExpression) {
	g.compileExpression(is, e.Operand)
	op, ok := unaryOpcodes[e.Op]
	if !ok {
		panic(fmt.Sprintf("bytecode: unknown unary operator %q", e.Op))
	}
	is.define(op, e.Line())
}

var binaryOpcodes = map[string]uint8{
	"+":  Add,
	"-":  Sub,
	"*":  Mul,
	"/":  Div,
	"//": FloorDiv,
	"%":  Mod,
	"^":  Pow,
	"..": Concat,
	"==": Eq,
	"~=": NotEq,
	"<":  Lt,
	"<=": Le,
	">":  Gt,
	">=": Ge,
	"&":  BitAnd,
	"|":  BitOr,
	"~":  BitXor,
	"<<": Shl,
	">>": Shr,
}

var unaryOpcodes = map[string]uint8{
	"-":   Neg,
	"not": Not,
	"#":   Len,
	"~":   BitNot,
}
