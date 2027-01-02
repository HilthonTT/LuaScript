package typecheck

import (
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

const pathSep = "\x00"

const maxPathFields = 8

func refKey(e ast.Expression) (string, bool) {
	var fields []string
	for {
		switch n := e.(type) {
		case *ast.ParenExpression:
			e = n.Inner
			continue
		case *ast.Identifier:
			if n.Global {
				return "", false
			}
			key := n.Name
			for i := len(fields) - 1; i >= 0; i-- {
				key += pathSep + fields[i]
			}
			return key, true
		case *ast.IndexExpression:
			name, ok := staticIndexName(n)
			if !ok || n.Optional || len(fields) == maxPathFields {
				return "", false
			}
			fields = append(fields, name)
			e = n.Object
			continue
		}
		return "", false
	}
}

func (c *checker) refType(e ast.Expression) *Type {
	switch n := e.(type) {
	case *ast.ParenExpression:
		return c.refType(n.Inner)
	case *ast.Identifier:
		t, _ := c.env.lookup(n.Name)
		return t
	case *ast.IndexExpression:
		if t := c.narrowedField(n); t != nil {
			return t
		}
		base := boundOf(c.refType(n.Object))
		name, _ := staticIndexName(n)
		if base == nil || base.Kind != KindTable || base.Table == nil {
			return nil
		}
		for _, f := range base.Table.Fields {
			if f.Key == name {
				return f.Type
			}
		}
	}
	return nil
}

func (c *checker) narrowedField(e *ast.IndexExpression) *Type {
	if !c.env.hasPaths {
		return nil
	}
	key, ok := refKey(e)
	if !ok {
		return nil
	}
	return c.env.lookupPath(key)
}

func (c *checker) fieldAssigned(target *ast.IndexExpression, value ast.Expression, got, declared *Type) {
	name, static := staticIndexName(target)
	if !static {
		if !assignable(c.typeOfExpression(target.Index), numberT) {
			c.env.dropPaths(func(string, []string) bool { return true })
		}
		return
	}
	c.env.dropFields(map[string]bool{name: true})
	_, isTable := value.(*ast.TableConstructor)
	if isDynamic(declared) || !isTable && (isDynamic(got) || !Same(removeKind(got, KindNil), got)) {
		return
	}
	if key, ok := refKey(target); ok {
		if nonNil := removeKind(declared, KindNil); !Same(nonNil, declared) {
			c.env.definePath(key, nonNil)
		}
	}
}

func (e *env) definePath(key string, t *Type) {
	f := e.top()
	if f.paths == nil {
		f.paths = map[string]*Type{}
	}
	f.paths[key] = t
	e.hasPaths = true
}

func splitPath(key string) (root string, fields []string) {
	parts := strings.Split(key, pathSep)
	return parts[0], parts[1:]
}

func (e *env) lookupPath(key string) *Type {
	root, fields := splitPath(key)
	for i := len(e.frames) - 1; i >= 0; i-- {
		f := e.frames[i]
		if t, ok := f.paths[key]; ok {
			return t
		}
		if _, ok := f.bindings[root]; ok && !f.refined[root] {
			return nil
		}
		if f.stale != nil && f.stale(root, fields) {
			return nil
		}
	}
	return nil
}

func (e *env) dropPaths(drop func(root string, fields []string) bool) {
	if !e.hasPaths {
		return
	}
	for i := range e.frames {
		for key := range e.frames[i].paths {
			if drop(splitPath(key)) {
				delete(e.frames[i].paths, key)
			}
		}
	}
}

func (e *env) dropFields(names map[string]bool) {
	if len(names) > 0 {
		e.dropPaths(func(_ string, fields []string) bool { return containsAny(names, fields) })
	}
}

func (e *env) dropRoots(names map[string]bool) {
	if len(names) > 0 {
		e.dropPaths(func(root string, _ []string) bool { return names[root] })
	}
}

func containsAny(set map[string]bool, names []string) bool {
	for _, name := range names {
		if set[name] {
			return true
		}
	}
	return false
}
