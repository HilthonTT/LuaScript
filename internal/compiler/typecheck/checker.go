package typecheck

import (
	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

type Options struct {
	Strict bool
	REPL   bool
}

func Check(prog *ast.Program, opts Options) []TypeError {
	c := &checker{
		env:          newEnv(),
		opts:         opts,
		taggedEnums:  map[string][]string{},
		classicEnums: map[string][]string{},
		implMembers:  map[string]map[string]*Type{},
	}
	c.installGlobals()
	if prog == nil || prog.Block == nil {
		return nil
	}
	c.preResolveAliases(prog.Block.Statements)
	c.scanMutations(prog.Block)
	c.walkBlock(prog.Block)
	sortByLine(c.errors)
	return c.errors
}

type checker struct {
	env  *env
	opts Options

	errors []TypeError

	returnsStack [][]*Type

	instDepth   int
	instAborted bool

	builtins map[string]*Type

	taggedEnums  map[string][]string
	classicEnums map[string][]string

	implMembers map[string]map[string]*Type

	silent bool

	assignedSomewhere map[string]bool
	upvalMutated      map[string]bool

	chainMemo chainRefinement
	lastCall  callReturns
	// optionalLink is the last checked link of an access chain that has a `?.`.
	optionalLink ast.Expression
}

func (c *checker) builtinInScope(name string) bool {
	t, ok := c.env.lookup(name)
	return ok && t == c.builtins[name]
}

// invalidateCallRefinements forgets what is known about the upvalues that the
// function just called may have assigned to.
func (c *checker) invalidateCallRefinements() { c.widenNames(c.upvalMutated) }

func (c *checker) widenLoopAssigned(b *ast.Block) {
	assigned := map[string]bool{}
	mutationScan{assigned, map[string]bool{}, nil}.block(b)
	c.widenNames(assigned)
}

// widenNames resets refined names to their declared types.
func (c *checker) widenNames(names map[string]bool) {
	for name := range names {
		if !c.env.visiblyRefined(name) {
			continue
		}
		if declared, ok := c.env.lookupDeclared(name); ok {
			c.env.widenRefined(name, declared)
		}
	}
}

// expandRHSExpecting types an expression list adjusted to n values. The
// expected types, one per slot, check table constructors against the
// annotation they are assigned to.
func (c *checker) expandRHSExpecting(values []ast.Expression, n int, expected []*Type) []*Type {
	out := make([]*Type, n)
	for i := range n {
		out[i] = nilT
	}
	if len(values) == 0 {
		return out
	}
	m := len(values)
	for i := 0; i < m-1 && i < n; i++ {
		out[i] = c.typeOfExpressionExpecting(values[i], expectedFor(expected, i))
	}
	last := values[m-1]
	if m-1 < n {
		out[m-1] = c.typeOfExpressionExpecting(last, expectedFor(expected, m-1))
	} else {
		c.walkExpressionDiscard(last)
	}
	switch last.(type) {
	case *ast.CallExpression, *ast.MethodCallExpression, *ast.VarargExpression:
		for i := m; i < n; i++ {
			out[i] = anyT
		}
	}
	return out
}

func (c *checker) installGlobals() {
	g := stdlibGlobals()
	for name, t := range g {
		c.env.define(name, t)
	}
	// os, io and utf8 are globals at runtime (promoteStandardGlobals binds
	// each to its require() table), so they share the require() types.
	natives := nativeModules()
	for _, name := range standardGlobalModules {
		if t, ok := natives[name]; ok {
			c.env.define(name, t)
		}
	}
	c.builtins = map[string]*Type{
		"assert":   g["assert"],
		"error":    g["error"],
		"type":     g["type"],
		"typeof":   g["typeof"],
		"tostring": g["tostring"],
		"require":  g["require"],
	}
}
