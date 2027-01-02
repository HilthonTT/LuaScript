package typecheck

import "github.com/hilthontt/luascript/v3/internal/compiler/ast"

func (c *checker) resolveAST(n ast.TypeNode) *Type {
	if n == nil {
		return anyT
	}
	switch t := n.(type) {
	case *ast.TypePrimitive:
		if p, ok := primitiveByName[t.Name]; ok {
			return p
		}
		return anyT
	case *ast.TypeLiteral:
		switch t.Kind {
		case ast.LiteralString:
			return NewStringLiteral(t.Str, t.Raw)
		case ast.LiteralNumber:
			return NewNumberLiteral(t.Num, t.Raw)
		case ast.LiteralBoolean:
			return NewBooleanLiteral(t.Bool, t.Raw)
		}
		return anyT
	case *ast.TypeName:
		resolved := c.lookupAlias(t.Name)
		if resolved == neverT {
			c.errf(n.Line(), "unknown-type", "unknown type %q", t.Name)
		}
		if resolved.AliasName == "" {
			withName := *resolved
			withName.AliasName = t.Name
			return &withName
		}
		return resolved
	case *ast.TypeApplication:
		return c.resolveTypeApplication(t)
	case *ast.TypeOptional:
		inner := c.resolveAST(t.Inner)
		return c.combine(n.Line(), []*Type{inner}, func() *Type { return Optional(inner) })
	case *ast.TypeIntersection:
		members := make([]*Type, len(t.Members))
		for i, m := range t.Members {
			members[i] = c.resolveAST(m)
		}
		return c.combine(n.Line(), members, func() *Type {
			merged := Intersect(members...)
			if merged == nil {
				c.errf(n.Line(), "bad-intersection",
					"only table types can be intersected with '&', got %q", t.String())
				return anyT
			}
			return merged
		})
	case *ast.TypeUnion:
		members := make([]*Type, len(t.Members))
		for i, m := range t.Members {
			members[i] = c.resolveAST(m)
		}
		return c.combine(n.Line(), members, func() *Type { return NewUnion(members...) })
	case *ast.TypeFunction:
		params := make([]*Type, len(t.Params))
		for i, p := range t.Params {
			params[i] = c.resolveAST(p)
		}
		returns := make([]*Type, len(t.Returns))
		for i, r := range t.Returns {
			returns[i] = c.resolveAST(r)
		}
		var va *Type
		if t.IsVararg && t.VarargType != nil {
			va = c.resolveAST(t.VarargType)
		}
		return NewFunction(params, returns, t.IsVararg, va)
	case *ast.TypeTable:
		fields := make([]TableField, len(t.Fields))
		for i, f := range t.Fields {
			fields[i] = TableField{Key: f.Key, Type: c.resolveAST(f.Value)}
		}
		var idx *Indexer
		if t.Indexer != nil {
			idx = &Indexer{
				Key:   c.resolveAST(t.Indexer.Key),
				Value: c.resolveAST(t.Indexer.Value),
			}
		}
		return newDeclaredTable(fields, idx)
	}
	return anyT
}
