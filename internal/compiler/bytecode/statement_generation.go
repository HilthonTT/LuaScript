package bytecode

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

// compileBody compiles a block's statements in the current scope.
func (g *Generator) compileBody(is *InstructionSet, block *ast.Block) {
	if block == nil {
		return
	}
	g.compileStatements(is, block.Statements, block.Return == nil)
	if block.Return != nil {
		g.compileReturn(is, block.Return)
	}
}

// compileStatements compiles stmts; last says that nothing follows them in
// their block. A label followed only by void statements ends the block, and
// may then be reached past local declarations, whose scope ends there too.
func (g *Generator) compileStatements(is *InstructionSet, stmts []ast.Statement, last bool) {
	end := len(stmts)
	if last {
		for end > 0 {
			if _, isLabel := stmts[end-1].(*ast.LabelStatement); !isLabel {
				break
			}
			end--
		}
	}
	for i, s := range stmts {
		if label, ok := s.(*ast.LabelStatement); ok {
			g.compileLabel(label, i >= end)
			continue
		}
		g.compileStatement(is, s)
	}
}

func (g *Generator) compileBlock(is *InstructionSet, block *ast.Block) {
	if block == nil {
		return
	}
	g.openScope()
	g.compileBody(is, block)
	g.closeScope(is, block.Line())
}

// compileScopedBlock compiles a block that is not a loop body or function body,
// closing the upvalues of the locals it declares.
func (g *Generator) compileScopedBlock(is *InstructionSet, block *ast.Block, line int) {
	if block == nil {
		return
	}
	base, protos := g.current.locals.nextSlot, len(is.Protos)
	g.openScope()
	g.compileBody(is, block)
	if block.Return != nil {
		g.closeScope(is, line)
		return
	}
	g.closeCapturingScope(is, line, base, protos)
}

// closeCapturingScope is closeScope for a scope that began at slot base with
// protos functions compiled: if closures may have captured its locals, their
// upvalues are closed too.
func (g *Generator) closeCapturingScope(is *InstructionSet, line, base, protos int) {
	declared := g.current.locals.nextSlot > base
	g.closeScope(is, line)
	if declared && len(is.Protos) > protos {
		is.define(CloseUpvalues, line, base)
	}
}

func (g *Generator) compileStatement(is *InstructionSet, stmt ast.Statement) {
	switch s := stmt.(type) {
	case *ast.AssignStatement:
		g.compileAssign(is, s)
	case *ast.LocalStatement:
		g.compileLocal(is, s)
	case *ast.LocalDestructureStatement:
		g.compileLocalDestructure(is, s)
	case *ast.ImplStatement:
		g.compileImplStatement(is, s)
	case *ast.LocalFunctionStatement:
		g.compileLocalFunction(is, s)
	case *ast.FunctionDeclaration:
		g.compileFunctionDecl(is, s)
	case *ast.TypeAliasStatement: // erased
	case *ast.IfStatement:
		g.compileIf(is, s)
	case *ast.WhileStatement:
		g.compileWhile(is, s)
	case *ast.RepeatStatement:
		g.compileRepeat(is, s)
	case *ast.NumericForStatement:
		g.compileNumericFor(is, s)
	case *ast.GenericForStatement:
		g.compileGenericFor(is, s)
	case *ast.DoStatement:
		g.compileScopedBlock(is, s.Body, s.Line())
	case *ast.ReturnStatement:
		g.compileReturn(is, s)
	case *ast.BreakStatement:
		g.compileLoopExit(is, s.Line(), false)
	case *ast.ContinueStatement:
		g.compileLoopExit(is, s.Line(), true)
	case *ast.GotoStatement:
		g.compileGoto(is, s)
	case *ast.LabelStatement:
		g.compileLabel(s, false)
	case *ast.EnumStatement:
		g.compileEnumStatement(is, s)
	case *ast.StructStatement:
		g.compileStructStatement(is, s)
	case *ast.DeferStatement:
		g.compileDefer(is, s)
	case *ast.MatchStatement:
		g.compileMatch(is, s)
	case *ast.TryCatchStatement:
		g.compileTryCatch(is, s)
	case *ast.ThrowStatement:
		g.compileThrow(is, s)
	case *ast.ExpressionStatement:
		switch e := s.Expression.(type) {
		case *ast.CallExpression, *ast.MethodCallExpression:
			g.compileChain(is, e, 0)
		default:
			g.compileExpression(is, s.Expression)
			is.define(Pop, s.Line(), 1)
		}
	default:
		panic(fmt.Sprintf("bytecode: unsupported statement %T", stmt))
	}
}

// emitExplistTo compiles exprs adjusted to exactly target values.
func (g *Generator) emitExplistTo(is *InstructionSet, exprs []ast.Expression, target int, line int) {
	for i, e := range exprs {
		if needed := target - i; i == len(exprs)-1 && needed > 1 {
			g.compileExpressionMulti(is, e, needed)
			return
		}
		g.compileExpression(is, e)
	}
	if n := len(exprs) - target; n > 0 {
		is.define(Pop, line, n)
	} else if n < 0 {
		is.define(LoadNil, line, -n)
	}
}

func (g *Generator) compileAssign(is *InstructionSet, s *ast.AssignStatement) {
	n := len(s.Targets)

	if n == 1 && len(s.Values) == 1 {
		g.compileAssignOne(is, s.Targets[0], s.Values[0], s.Line())
		return
	}

	g.openScope()
	if len(s.Values) == n {
		for i, val := range s.Values {
			g.nameFunc(val, assignTargetName(s.Targets[i]))
		}
	}
	g.emitExplistTo(is, s.Values, n, s.Line())
	tempSlots := make([]int, n)
	for i := 0; i < n; i++ {
		tempSlots[i] = g.current.locals.define("(assign tmp)")
	}
	for i := n - 1; i >= 0; i-- {
		is.define(SetLocal, s.Line(), tempSlots[i])
	}

	type storePlan struct {
		ident   string
		objSlot int
		field   string
		keySlot int
	}
	plans := make([]storePlan, n)
	for i, t := range s.Targets {
		switch tgt := t.(type) {
		case *ast.Identifier:
			plans[i] = storePlan{ident: tgt.Name}
		case *ast.IndexExpression:
			g.compileExpression(is, tgt.Object)
			objSlot := g.current.locals.define("(assign obj)")
			is.define(SetLocal, s.Line(), objSlot)
			p := storePlan{objSlot: objSlot}
			if name, ok := dotName(tgt); ok {
				p.field = name
			} else {
				g.compileExpression(is, tgt.Index)
				p.keySlot = g.current.locals.define("(assign key)")
				is.define(SetLocal, s.Line(), p.keySlot)
			}
			plans[i] = p
		default:
			panic(fmt.Sprintf("bytecode: invalid assignment target %T", t))
		}
	}

	for i := range s.Targets {
		p := plans[i]
		switch {
		case p.ident != "":
			is.define(GetLocal, s.Line(), tempSlots[i])
			g.compileStoreName(is, p.ident, s.Line())
		case p.field != "":
			is.define(GetLocal, s.Line(), p.objSlot)
			is.define(GetLocal, s.Line(), tempSlots[i])
			is.define(SetField, s.Line(), p.field)
		default:
			is.define(GetLocal, s.Line(), p.objSlot)
			is.define(GetLocal, s.Line(), p.keySlot)
			is.define(GetLocal, s.Line(), tempSlots[i])
			is.define(SetTable, s.Line())
		}
	}

	g.closeScope(is, s.Line())
}

func (g *Generator) compileAssignOne(is *InstructionSet, target, value ast.Expression, line int) {
	g.nameFunc(value, assignTargetName(target))

	switch tgt := target.(type) {
	case *ast.Identifier:
		g.compileExpression(is, value)
		g.compileStoreName(is, tgt.Name, line)
	case *ast.IndexExpression:
		g.compileExpression(is, tgt.Object)
		if name, ok := dotName(tgt); ok {
			g.compileExpression(is, value)
			is.define(SetField, line, name)
			return
		}
		g.compileExpression(is, tgt.Index)
		g.compileExpression(is, value)
		is.define(SetTable, line)
	default:
		panic(fmt.Sprintf("bytecode: invalid assignment target %T", target))
	}
}

func (g *Generator) compileLocal(is *InstructionSet, s *ast.LocalStatement) {
	n := len(s.Names)
	if len(s.Values) == n {
		for i, val := range s.Values {
			g.nameFunc(val, s.Names[i].Name)
		}
	}
	g.emitExplistTo(is, s.Values, n, s.Line())

	if g.isReplTopLevel() {
		for i := n - 1; i >= 0; i-- {
			is.define(SetGlobal, s.Line(), s.Names[i].Name)
		}
		return
	}

	slots := make([]int, n)
	for i, ln := range s.Names {
		slots[i] = g.current.locals.define(ln.Name)
	}
	for i := n - 1; i >= 0; i-- {
		is.define(SetLocal, s.Line(), slots[i])
	}
	// A `<close>` variable is registered with the frame once its value is in
	// place; the matching CloseTBC is emitted when the enclosing block ends.
	for i, ln := range s.Names {
		if ln.Attrib == "close" {
			is.define(MarkTBC, s.Line(), slots[i], ln.Name)
			g.current.tbcDepth++
		}
	}
}

func (g *Generator) compileLocalFunction(is *InstructionSet, s *ast.LocalFunctionStatement) {
	if g.isReplTopLevel() {
		g.compileNamedFunction(is, s.Func, s.Name)
		is.define(SetGlobal, s.Line(), s.Name)
		return
	}

	slot := g.current.locals.define(s.Name)
	g.compileNamedFunction(is, s.Func, s.Name)
	is.define(SetLocal, s.Line(), slot)
}

func (g *Generator) isReplTopLevel() bool {
	return g.REPL &&
		g.current.parent == nil &&
		len(g.current.locals.scopes) == 1
}

func (g *Generator) compileFunctionDecl(is *InstructionSet, s *ast.FunctionDeclaration) {
	fn, path, name := s.Func, s.DottedFields, strings.Join(append([]string{s.Name.Name}, s.DottedFields...), ".")
	if s.MethodName != "" {
		self := ast.TypedParam{
			Name: &ast.Identifier{BaseNode: ast.BaseNode{Token: fn.Token}, Name: "self"},
		}
		fn = &ast.FunctionExpression{
			BaseNode: fn.BaseNode,
			Params:   append([]ast.TypedParam{self}, fn.Params...),
			IsVararg: fn.IsVararg,
			Body:     fn.Body,
		}
		path = append(slices.Clone(path), s.MethodName)
		name += ":" + s.MethodName
	}
	if len(path) == 0 {
		g.compileNamedFunction(is, fn, name)
		g.compileStoreName(is, name, s.Line())
		return
	}
	g.compileLoadName(is, s.Name.Name, s.Line())
	last := len(path) - 1
	for _, f := range path[:last] {
		is.define(GetField, s.Line(), f)
	}
	g.compileNamedFunction(is, fn, name)
	is.define(SetField, s.Line(), path[last])
}

// assignTargetName names a function after the variable or field it is stored in.
func assignTargetName(t ast.Expression) string {
	switch tgt := t.(type) {
	case *ast.Identifier:
		return tgt.Name
	case *ast.IndexExpression:
		field, ok := dotName(tgt)
		if obj := assignTargetName(tgt.Object); ok && obj != "" {
			return obj + "." + field
		}
		return field
	}
	return ""
}
