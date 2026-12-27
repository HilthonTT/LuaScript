package bytecode

import (
	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

const (
	spreadGlobal     = "__tbl_spread"
	pushGlobal       = "__tbl_push"
	restArrayGlobal  = "__rest_array"
	restRecordGlobal = "__rest_record"
)

// chainHasOptional is ast.HasOptionalLink for the generator's recursive descent.
// Compiling a.b.c... visits every suffix of the chain, and re-walking the
// rest of the chain at each step made long chains quadratic. A chain with no
// optional link has none in its base either, so the base is remembered and
// answered without a walk when the generator reaches it next.
func (g *Generator) chainHasOptional(e ast.Expression) bool {
	if e == nil {
		return false
	}
	if e != g.plainChain && ast.HasOptionalLink(e) {
		return true
	}
	switch n := e.(type) {
	case *ast.IndexExpression:
		g.plainChain = n.Object
	case *ast.MethodCallExpression:
		g.plainChain = n.Object
	case *ast.CallExpression:
		g.plainChain = n.Func
	}
	return false
}

// compileChainLink compiles one link of an optional chain; a nil at a `?.`
// jumps to end, leaving that nil as the value of the whole chain.
func (g *Generator) compileChainLink(is *InstructionSet, e ast.Expression, end *anchor) {
	guard := func(optional bool) {
		if optional {
			is.define(JumpIfNil, e.Line(), end)
		}
	}
	switch n := e.(type) {
	case *ast.IndexExpression:
		g.compileChainLink(is, n.Object, end)
		guard(n.Optional)
		g.emitIndex(is, n)
	case *ast.MethodCallExpression:
		g.compileChainLink(is, n.Object, end)
		guard(n.Optional)
		g.emitCall(is, n.Line(), n.Method, n.Args, 1)
	case *ast.CallExpression:
		g.compileChainLink(is, n.Func, end)
		g.emitCall(is, n.Line(), "", n.Args, 1)
	default:
		g.compileExpression(is, e)
	}
}

func tableHasSpread(t *ast.TableConstructor) bool {
	for _, f := range t.Fields {
		if f.IsSpread {
			return true
		}
	}
	return false
}

func (g *Generator) compileSpreadTable(is *InstructionSet, t *ast.TableConstructor) {
	line := t.Line()
	is.define(NewTable, line, len(t.Fields), 0)
	slot := g.current.locals.define("(table spread)")
	is.define(SetLocal, line, slot)
	is.define(LoadInt, line, int64(0))
	posSlot := g.current.locals.define("(table spread pos)")
	is.define(SetLocal, line, posSlot)

	lastIdx := len(t.Fields) - 1
	for i, f := range t.Fields {
		switch {
		case f.IsSpread:
			g.emitMergeCall(is, line, spreadGlobal, slot, posSlot, f.Value, false)
		case f.Key == nil:
			multi := i == lastIdx && isMultiValue(f.Value)
			g.emitMergeCall(is, line, pushGlobal, slot, posSlot, f.Value, multi)
		default:
			is.define(GetLocal, line, slot)
			g.emitKeyedField(is, line, f)
		}
	}
	is.define(GetLocal, line, slot)
}

func (g *Generator) emitMergeCall(is *InstructionSet, line int, global string, slot, posSlot int, value ast.Expression, multi bool) {
	is.define(GetGlobal, line, global)
	if multi {
		is.define(MarkArgs, line)
	}
	is.define(GetLocal, line, slot)
	is.define(GetLocal, line, posSlot)
	nargs, nresults := 3, 1
	if multi {
		nargs, nresults = -1, -1
	}
	g.compileExpressionMulti(is, value, nresults)
	is.define(Call, line, nargs, 1)
	is.define(SetLocal, line, posSlot)
}

func (g *Generator) compileLocalDestructure(is *InstructionSet, s *ast.LocalDestructureStatement) {
	line := s.Line()
	g.compileExpression(is, s.Value)
	srcSlot := g.current.locals.define("(destructure src)")
	is.define(SetLocal, line, srcSlot)

	for _, b := range s.Binds {
		switch {
		case b.Rest && s.IsArray:
			is.define(GetGlobal, line, restArrayGlobal)
			is.define(GetLocal, line, srcSlot)
			is.define(LoadInt, line, int64(b.Index))
			is.define(Call, line, 2, 1)
		case b.Rest:
			is.define(GetGlobal, line, restRecordGlobal)
			is.define(GetLocal, line, srcSlot)
			g.emitKeyList(is, line, s.Binds)
			is.define(Call, line, 2, 1)
		case s.IsArray:
			is.define(GetLocal, line, srcSlot)
			is.define(LoadInt, line, int64(b.Index))
			is.define(GetTable, line)
		default:
			is.define(GetLocal, line, srcSlot)
			is.define(GetField, line, b.Key)
		}

		if b.Default != nil {
			g.emitNilDefault(is, line, b.Default)
		}

		g.bindName(is, line, b.Bind)
	}
}

func (g *Generator) emitKeyList(is *InstructionSet, line int, binds []ast.DestructureBind) {
	is.define(NewTable, line, len(binds), 0)
	idx := int64(0)
	for _, b := range binds {
		if b.Rest {
			continue
		}
		idx++
		is.define(Dup, line)
		is.define(LoadInt, line, idx)
		is.define(LoadString, line, b.Key)
		is.define(SetTable, line)
	}
}

// emitNilDefault replaces a nil on top of the stack with the value of def.
func (g *Generator) emitNilDefault(is *InstructionSet, line int, def ast.Expression) {
	useDefault := &anchor{}
	is.define(JumpIfNil, line, useDefault)
	end := &anchor{}
	is.define(Jump, line, end)
	useDefault.line = is.count
	is.define(Pop, line, 1)
	g.compileExpression(is, def)
	end.line = is.count
}

func (g *Generator) compileImplStatement(is *InstructionSet, s *ast.ImplStatement) {
	if s.Target == nil {
		return
	}
	for _, m := range s.Members {
		g.compileLoadName(is, s.Target.Name, s.Line())
		g.compileNamedFunction(is, m.Func, s.Target.Name+"."+m.Name)
		is.define(SetField, s.Line(), m.Name)
	}
}
