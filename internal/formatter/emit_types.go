package formatter

import "github.com/hilthontt/luascript/v3/internal/compiler/ast"

func (e *emitter) typeNode(t ast.TypeNode, opts Options) Doc {
	switch v := t.(type) {
	case *ast.TypePrimitive:
		return text(v.Name)
	case *ast.TypeLiteral:
		if v.Kind == ast.LiteralString {
			return text(quoteLua(v.Str))
		}
		return text(v.Raw)
	case *ast.TypeName:
		return text(v.Name)
	case *ast.TypeOptional:
		return concat(e.typeMember(v.Inner, opts), text("?"))
	case *ast.TypeUnion:
		return e.typeMembers("| ", v.Members, opts)
	case *ast.TypeIntersection:
		return e.typeMembers("& ", v.Members, opts)
	case *ast.TypeFunction:
		return e.typeFunc(v, opts)
	case *ast.TypeTable:
		return e.typeTable(v, opts)
	}
	return text(t.String())
}

func (e *emitter) typeMembers(op string, members []ast.TypeNode, opts Options) Doc {
	ms := make([]Doc, len(members))
	for i, m := range members {
		ms[i] = e.typeMember(m, opts)
	}
	return group(join(concat(line(), text(op)), ms...))
}

// typeMember emits a member of a union, intersection or optional. The AST does
// not record parentheses, so put back the ones a compound member needs:
// without them "((a) -> b) | nil" would turn into a function returning "b | nil".
func (e *emitter) typeMember(t ast.TypeNode, opts Options) Doc {
	switch t.(type) {
	case *ast.TypeFunction, *ast.TypeUnion, *ast.TypeIntersection:
		return concat(text("("), e.typeNode(t, opts), text(")"))
	}
	return e.typeNode(t, opts)
}

func (e *emitter) typeFunc(t *ast.TypeFunction, opts Options) Doc {
	var ps []Doc
	for i, p := range t.Params {
		if i < len(t.ParamNames) && t.ParamNames[i] != "" {
			ps = append(ps, concat(text(t.ParamNames[i]), text(": "), e.typeNode(p, opts)))
		} else {
			ps = append(ps, e.typeNode(p, opts))
		}
	}
	if t.IsVararg {
		if t.VarargType != nil {
			ps = append(ps, concat(text("...: "), e.typeNode(t.VarargType, opts)))
		} else {
			ps = append(ps, text("..."))
		}
	}
	params := group(concat(
		text("("),
		nest(opts.indent(), concat(softLine(), join(concat(text(","), line()), ps...))),
		softLine(),
		text(")"),
	))
	var ret Doc
	switch len(t.Returns) {
	case 0:
		ret = text("()")
	case 1:
		ret = e.typeNode(t.Returns[0], opts)
	default:
		rs := make([]Doc, len(t.Returns))
		for i, r := range t.Returns {
			rs[i] = e.typeNode(r, opts)
		}
		ret = concat(text("("), join(text(", "), rs...), text(")"))
	}
	return concat(params, text(" -> "), ret)
}

func (e *emitter) typeTable(t *ast.TypeTable, opts Options) Doc {
	if t.Indexer == nil && len(t.Fields) == 0 {
		return text("{}")
	}
	var parts []Doc
	if t.Indexer != nil {
		parts = append(parts, concat(
			text("["), e.typeNode(t.Indexer.Key, opts), text("]: "),
			e.typeNode(t.Indexer.Value, opts),
		))
	}
	for _, f := range t.Fields {
		parts = append(parts, concat(text(f.Key), text(": "), e.typeNode(f.Value, opts)))
	}
	return group(concat(
		text("{"),
		nest(opts.indent(), concat(line(), join(concat(text(","), line()), parts...))),
		line(),
		text("}"),
	))
}
