package typecheck

import (
	"maps"
	"slices"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

// bindTypeParams gives each type parameter the type at its index as its
// meaning, and returns the function that restores what the names meant before.
func (c *checker) bindTypeParams(params []ast.TypeParam, types []*Type) (restore func()) {
	saved := c.env.params
	bound := make(map[string]*Type, len(saved)+len(params))
	maps.Copy(bound, saved)
	for i, tp := range params {
		bound[tp.Name] = types[i]
	}
	c.env.params = bound
	return func() { c.env.params = saved }
}

func (c *checker) pushTypeParams(params []ast.TypeParam) func() {
	types := make([]*Type, len(params))
	for i, tp := range params {
		types[i] = &Type{Kind: KindTypeParam, AliasName: tp.Name}
	}
	restore := c.bindTypeParams(params, types)
	for i, tp := range params {
		if tp.Constraint != nil {
			types[i].Bound = c.resolveAST(tp.Constraint)
		}
	}
	return restore
}

func (c *checker) typeBounds(params []ast.TypeParam) map[string]*Type {
	var out map[string]*Type
	for _, tp := range params {
		if tp.Constraint == nil {
			continue
		}
		if out == nil {
			out = map[string]*Type{}
		}
		out[tp.Name] = c.resolveAST(tp.Constraint)
	}
	return out
}

const maxInstantiationDepth = 64

func (c *checker) resolveTypeApplication(app *ast.TypeApplication) *Type {
	// Once an expansion has hit the depth cap, unwind the whole thing: a type
	// such as `type L<T> = { n: L<L<T>> }` branches at every level, so merely
	// stopping at the cap still left an exponential number of expansions.
	if c.instAborted {
		return anyT
	}
	if c.instDepth >= maxInstantiationDepth {
		c.errf(app.Line(), "recursive-generic",
			"generic type %q expands recursively into ever larger types", app.Name)
		c.instAborted = true
		return anyT
	}
	c.instDepth++
	defer func() {
		c.instDepth--
		if c.instDepth == 0 {
			c.instAborted = false
		}
	}()

	g, ok := c.env.generics[app.Name]
	if !ok {
		if c.lookupAlias(app.Name) != neverT {
			c.errf(app.Line(), "not-generic",
				"type %q is not generic but was given type arguments", app.Name)
		} else {
			c.errf(app.Line(), "unknown-type", "unknown type %q", app.Name)
		}
		return anyT
	}
	if len(app.Args) != len(g.params) {
		c.errf(app.Line(), "generic-arity",
			"generic type %q expects %d type argument(s), got %d",
			app.Name, len(g.params), len(app.Args))
		return anyT
	}

	args := make([]*Type, len(app.Args))
	for i, a := range app.Args {
		args[i] = c.resolveAST(a)
	}
	if t := c.findInstance(app.Name, args); t != nil {
		return t
	}
	for i, tp := range g.params {
		if tp.Constraint == nil {
			continue
		}
		bound := c.resolveAST(tp.Constraint)
		c.whenResolved(func() {
			if !assignable(args[i], bound) {
				c.errf(app.Line(), "constraint",
					"type argument %q does not satisfy the constraint %q on %q",
					args[i].String(), bound.String(), tp.Name)
			}
		})
	}

	t := &Type{Kind: KindAny, AliasName: c.instanceName(app, args), incomplete: true}
	c.res.instances = append(c.res.instances, instance{app.Name, args, t})
	c.res.active++
	outer := c.env.params
	c.env.params = nil
	c.bindTypeParams(g.params, namedArgs(args))
	body := c.resolveAST(g.target)
	if c.instAborted {
		body = anyT
	}
	c.complete(app.Line(), t, body)
	c.env.params = outer
	c.leaveResolve()
	return t
}

func namedArgs(args []*Type) []*Type {
	out := make([]*Type, len(args))
	for i, a := range args {
		out[i] = a
		if a.AliasName == "" && !a.incomplete {
			named := *a
			named.AliasName = a.String()
			out[i] = &named
		}
	}
	return out
}

func (c *checker) inferTypeArgs(line int, fn *FunctionShape, args []*Type) map[string]*Type {
	if len(fn.TypeParams) == 0 {
		return nil
	}
	subst := map[string]*Type{}
	for _, name := range fn.TypeParams {
		subst[name] = nil
	}
	n := min(len(args), len(fn.Params))
	for i := range n {
		unify(fn.Params[i], args[i], subst)
	}
	for name, t := range subst {
		if t == nil {
			subst[name] = anyT
			continue
		}
		if bound, ok := fn.TypeBounds[name]; ok && !assignable(t, bound) {
			c.errf(line, "constraint",
				"type argument %q does not satisfy the constraint %q on %q",
				t.String(), bound.String(), name)
		}
	}
	return subst
}

func unify(declared, actual *Type, subst map[string]*Type) {
	unifier{subst, map[[2]*Type]bool{}}.unify(declared, actual)
}

type unifier struct {
	subst map[string]*Type
	seen  map[[2]*Type]bool
}

func (u unifier) unify(declared, actual *Type) {
	if declared == nil || actual == nil {
		return
	}
	if declared.Kind == KindTypeParam {
		if bound, tracked := u.subst[declared.AliasName]; tracked && bound == nil {
			u.subst[declared.AliasName] = widen(actual)
		}
		return
	}
	if actual.Kind == KindAny || u.seen[[2]*Type{declared, actual}] {
		return
	}
	u.seen[[2]*Type{declared, actual}] = true
	switch declared.Kind {
	case KindFunction:
		if actual.Kind == KindFunction && declared.Fn != nil && actual.Fn != nil {
			m := min(len(declared.Fn.Params), len(actual.Fn.Params))
			for i := range m {
				u.unify(declared.Fn.Params[i], actual.Fn.Params[i])
			}
			r := min(len(declared.Fn.Returns), len(actual.Fn.Returns))
			for i := range r {
				u.unify(declared.Fn.Returns[i], actual.Fn.Returns[i])
			}
		}
	case KindTable:
		if actual.Kind == KindTable && declared.Table != nil && actual.Table != nil {
			actualFields := map[string]*Type{}
			for _, f := range actual.Table.Fields {
				actualFields[f.Key] = f.Type
			}
			for _, f := range declared.Table.Fields {
				if af, ok := actualFields[f.Key]; ok {
					u.unify(f.Type, af)
				}
			}
			if declared.Table.Indexer != nil && actual.Table.Indexer != nil {
				u.unify(declared.Table.Indexer.Value, actual.Table.Indexer.Value)
			}
		}
	}
}

func substitute(t *Type, subst map[string]*Type) *Type {
	if t == nil {
		return nil
	}
	return substitution{subst, map[*Type]*Type{}}.apply(t)
}

type substitution struct {
	subst map[string]*Type
	done  map[*Type]*Type
}

func (s substitution) affects(t *Type, seen map[*Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	anyOf := func(ts []*Type) bool {
		for _, m := range ts {
			if s.affects(m, seen) {
				return true
			}
		}
		return false
	}
	switch {
	case t.Kind == KindTypeParam:
		return s.subst[t.AliasName] != nil
	case t.Kind == KindUnion:
		return anyOf(t.Union)
	case t.Kind == KindFunction && t.Fn != nil:
		return anyOf(t.Fn.Params) || anyOf(t.Fn.Returns) || s.affects(t.Fn.VarargType, seen)
	case t.Kind == KindTable && t.Table != nil:
		for _, f := range t.Table.Fields {
			if s.affects(f.Type, seen) {
				return true
			}
		}
		idx := t.Table.Indexer
		return idx != nil && (s.affects(idx.Key, seen) || s.affects(idx.Value, seen))
	}
	return false
}

func (s substitution) apply(t *Type) *Type {
	if out, ok := s.done[t]; ok {
		return out
	}
	if !s.affects(t, map[*Type]bool{}) {
		return t
	}
	switch t.Kind {
	case KindTypeParam:
		return s.subst[t.AliasName]
	case KindUnion:
		return s.union(t)
	case KindFunction:
		fn := *t.Fn
		out := &Type{Kind: KindFunction, AliasName: t.AliasName, Fn: &fn}
		s.done[t] = out
		fn.Params, fn.Returns = s.all(t.Fn.Params), s.all(t.Fn.Returns)
		if fn.VarargType != nil {
			fn.VarargType = s.apply(fn.VarargType)
		}
		return out
	}
	out := NewTable(make([]TableField, len(t.Table.Fields)), nil)
	out.Table.declared = t.Table.declared
	s.done[t] = out
	for i, f := range t.Table.Fields {
		out.Table.Fields[i] = TableField{Key: f.Key, Type: s.apply(f.Type)}
	}
	if idx := t.Table.Indexer; idx != nil {
		out.Table.Indexer = &Indexer{Key: s.apply(idx.Key), Value: s.apply(idx.Value)}
	}
	return out
}

func (s substitution) union(t *Type) *Type {
	out := &Type{Kind: KindUnion}
	s.done[t] = out
	for _, m := range s.all(t.Union) {
		switch {
		case m.Kind == KindAny:
			*out = *anyT
			return out
		case m.Kind == KindUnion:
			out.Union = append(out.Union, m.Union...)
		default:
			out.Union = append(out.Union, m)
		}
	}
	kept := out.Union[:0]
	for _, m := range out.Union {
		simple := m.Kind != KindTable && m.Kind != KindFunction
		if !slices.ContainsFunc(kept, func(k *Type) bool { return k == m || simple && Same(k, m) }) {
			kept = append(kept, m)
		}
	}
	out.Union = kept
	if len(kept) == 1 {
		*out = *kept[0]
	}
	return out
}

func (s substitution) all(ts []*Type) []*Type {
	out := make([]*Type, len(ts))
	for i, t := range ts {
		out[i] = s.apply(t)
	}
	return out
}
