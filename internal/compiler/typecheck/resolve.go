package typecheck

import (
	"slices"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

type declaredType struct {
	line    int
	resolve func() *Type
}

type instance struct {
	name string
	args []*Type
	t    *Type
}

type fixup struct {
	line   int
	target *Type
	deps   []*Type
	build  func() *Type
}

type resolver struct {
	declared  map[string]declaredType
	instances []instance
	fixups    []fixup
	checks    []func()
	active    int
}

func (c *checker) declareType(name string, line int, resolve func() *Type) {
	c.res.declared[name] = declaredType{line, resolve}
}

func (c *checker) lookupAlias(name string) *Type {
	if t, ok := c.env.params[name]; ok {
		return t
	}
	c.resolveDeclared(name)
	return c.env.alias(name)
}

func (c *checker) resolveDeclared(name string) {
	d, ok := c.res.declared[name]
	if !ok {
		return
	}
	delete(c.res.declared, name)
	t := &Type{Kind: KindAny, AliasName: name, incomplete: true}
	c.env.aliases[name] = t

	params := c.env.params
	c.env.params = nil
	c.res.active++
	c.complete(d.line, t, d.resolve())
	c.env.params = params
	c.leaveResolve()
}

func (c *checker) leaveResolve() {
	c.res.active--
	if c.res.active == 0 {
		c.settle()
	}
}

func (c *checker) complete(line int, target, t *Type) {
	f := fixup{line, target, []*Type{t}, func() *Type { return t }}
	if t.incomplete {
		c.res.fixups = append(c.res.fixups, f)
		return
	}
	f.run()
}

func (f *fixup) run() {
	name := f.target.AliasName
	*f.target = *f.build()
	if f.target.AliasName == "" {
		f.target.AliasName = name
	}
}

func isIncomplete(t *Type) bool { return t != nil && t.incomplete }

func (c *checker) combine(line int, deps []*Type, build func() *Type) *Type {
	if !slices.ContainsFunc(deps, isIncomplete) {
		return build()
	}
	t := &Type{Kind: KindAny, incomplete: true}
	c.res.fixups = append(c.res.fixups, fixup{line, t, deps, build})
	return t
}

func (c *checker) whenResolved(check func()) {
	if c.res.active == 0 {
		check()
		return
	}
	c.res.checks = append(c.res.checks, check)
}

func (c *checker) settle() {
	for len(c.res.fixups) > 0 {
		var waiting []fixup
		for _, f := range c.res.fixups {
			if slices.ContainsFunc(f.deps, isIncomplete) {
				waiting = append(waiting, f)
				continue
			}
			f.run()
		}
		if len(waiting) == len(c.res.fixups) {
			c.breakCycle(waiting)
			waiting = nil
		}
		c.res.fixups = waiting
	}
	c.res.instances = nil
	checks := c.res.checks
	c.res.checks = nil
	for _, check := range checks {
		check()
	}
}

func (c *checker) breakCycle(waiting []fixup) {
	for _, f := range waiting {
		name := f.target.AliasName
		*f.target = Type{Kind: KindAny, AliasName: name}
		if name != "" {
			c.errf(f.line, "recursive-alias",
				"type %q is defined only in terms of itself — put the reference inside a table or function type", name)
		}
	}
}

func (c *checker) findInstance(name string, args []*Type) *Type {
	for _, inst := range c.res.instances {
		if inst.name == name && slices.EqualFunc(inst.args, args, Same) {
			return inst.t
		}
	}
	return nil
}

func (c *checker) instanceName(app *ast.TypeApplication, args []*Type) string {
	if len(c.env.params) == 0 {
		return app.String()
	}
	names := make([]string, len(args))
	for i, a := range args {
		names[i] = a.String()
	}
	return app.Name + "<" + strings.Join(names, ", ") + ">"
}
