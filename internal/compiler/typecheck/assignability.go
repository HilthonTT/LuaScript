package typecheck

func (r *relation) assignable(from, to *Type) bool {
	if from == nil || to == nil {
		return true
	}

	if from.Kind == KindAny || to.Kind == KindAny {
		return true
	}

	if from.Kind == KindTypeParam || to.Kind == KindTypeParam {
		if from.Kind == KindTypeParam && to.Kind == KindTypeParam {
			return from.AliasName == to.AliasName
		}
		if from.Kind == KindTypeParam && from.Bound != nil {
			return r.assignable(from.Bound, to)
		}
		return true
	}

	if from.Kind == KindNever {
		return true
	}

	if to.Kind == KindUnknown {
		return true
	}
	if from.Kind == KindUnknown {
		return false
	}

	if from.Kind == KindUnion {
		for _, m := range from.Union {
			if !r.assignable(m, to) {
				return false
			}
		}
		return true
	}

	if to.Kind == KindUnion {
		for _, m := range to.Union {
			if r.assignable(from, m) {
				return true
			}
		}
		return false
	}

	if from.Kind == KindLiteral {
		if to.Kind == KindLiteral {
			return sameLiteral(from.Lit, to.Lit)
		}
		return baseKind(from) == to.Kind
	}
	if to.Kind == KindLiteral {
		return false
	}

	if from.Kind == to.Kind {
		switch from.Kind {
		case KindNumber, KindString, KindBoolean, KindNil:
			return true
		case KindFunction:
			return r.assignableFunction(from.Fn, to.Fn)
		case KindTable:
			return r.assignableTable(from.Table, to.Table)
		}
	}

	return false
}

func (r *relation) assignableFunction(from, to *FunctionShape) bool {
	if from == nil || to == nil || from == to {
		return from == to
	}
	return r.assume(typePair{from, to, true}, func() bool { return r.assignableFunctionShape(from, to) })
}

func (r *relation) assignableFunctionShape(from, to *FunctionShape) bool {
	switch {
	case from.IsVararg:
		if len(from.Params) > len(to.Params) {
			return false
		}
		for i, p := range from.Params {
			if !r.assignable(to.Params[i], p) {
				return false
			}
		}
		va := orAny(from.VarargType)
		for _, p := range to.Params[len(from.Params):] {
			if !r.assignable(p, va) {
				return false
			}
		}
		if to.IsVararg {
			if !r.assignable(orAny(to.VarargType), va) {
				return false
			}
		}
	default:
		// A callback may ignore trailing arguments, but not need extra ones.
		if to.IsVararg {
			return false
		}
		for i, p := range from.Params {
			arg := nilT
			if i < len(to.Params) {
				arg = to.Params[i]
			}
			if !r.assignable(arg, p) {
				return false
			}
		}
	}

	if len(from.Returns) == 0 {
		return true
	}
	if len(from.Returns) < len(to.Returns) {
		return false
	}
	for i, want := range to.Returns {
		if !r.assignable(from.Returns[i], want) {
			return false
		}
	}
	return true
}

func (r *relation) assignableTable(from, to *TableShape) bool {
	if from == nil || to == nil || from == to {
		return from == to
	}
	return r.assume(typePair{from, to, true}, func() bool { return r.assignableTableShape(from, to) })
}

func (r *relation) assignableTableShape(from, to *TableShape) bool {
	fromIdx := make(map[string]*Type, len(from.Fields))
	for _, f := range from.Fields {
		fromIdx[f.Key] = f.Type
	}

	for _, f := range to.Fields {
		got, ok := fromIdx[f.Key]
		if !ok {
			if from.Indexer != nil &&
				r.assignable(stringT, from.Indexer.Key) &&
				r.assignable(from.Indexer.Value, f.Type) {
				continue
			}
			return false
		}
		if !r.same(got, f.Type) {
			return false
		}
	}

	if to.Indexer != nil {
		toFieldNames := make(map[string]bool, len(to.Fields))
		for _, f := range to.Fields {
			toFieldNames[f.Key] = true
		}
		for _, f := range from.Fields {
			if toFieldNames[f.Key] {
				continue
			}
			if !r.assignable(f.Type, to.Indexer.Value) {
				return false
			}
		}
		if from.Indexer != nil {
			if !r.assignable(from.Indexer.Key, to.Indexer.Key) ||
				!r.assignable(from.Indexer.Value, to.Indexer.Value) {
				return false
			}
		}
	}
	return true
}
