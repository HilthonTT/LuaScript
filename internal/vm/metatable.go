package vm

const (
	metaAdd      = "__add"
	metaSub      = "__sub"
	metaMul      = "__mul"
	metaDiv      = "__div"
	metaMod      = "__mod"
	metaPow      = "__pow"
	metaIDiv     = "__idiv"
	metaUnm      = "__unm"
	metaBAnd     = "__band"
	metaBOr      = "__bor"
	metaBXor     = "__bxor"
	metaShl      = "__shl"
	metaShr      = "__shr"
	metaBNot     = "__bnot"
	metaConcat   = "__concat"
	metaLen      = "__len"
	metaEq       = "__eq"
	metaLt       = "__lt"
	metaLe       = "__le"
	metaIndex    = "__index"
	metaNewIndex = "__newindex"
	metaCall     = "__call"
)

func (v *VM) getMetamethod(val Value, event string) Value {
	mt := v.metatableOf(val)
	if mt == nil {
		return nil
	}
	return mt.Get(event)
}

func (v *VM) metatableOf(val Value) *Table {
	switch x := val.(type) {
	case *Table:
		return x.metatable
	case string:
		return v.stringMeta
	}
	return nil
}

func (v *VM) callMM(fn Value, args ...Value) Value {
	results := v.CallValue(fn, args, 1)
	if len(results) == 0 {
		return nil
	}
	return results[0]
}

// binaryMM calls the metamethod event of a, or else of b; ok is false if
// neither has one.
func (v *VM) binaryMM(a, b Value, event string) (r Value, ok bool) {
	mm := v.getMetamethod(a, event)
	if mm == nil {
		mm = v.getMetamethod(b, event)
	}
	if mm == nil {
		return nil, false
	}
	return v.callMM(mm, a, b), true
}

func (v *VM) arithMM(a, b Value, op, event string) Value {
	if r, ok := arith(a, b, op); ok {
		return r
	}
	if r, ok := v.binaryMM(a, b, event); ok {
		return r
	}
	panic(Errorf("attempt to perform arithmetic on a %s value", TypeName(firstNonNumber(a, b))))
}

func (v *VM) negMM(a Value) Value {
	i, f, isInt, ok := ToNumber(a)
	switch {
	case !ok:
		return v.arithMM(a, a, "-", metaUnm)
	case isInt:
		return -i
	}
	return -f
}

func (v *VM) bitwiseMM(a, b Value, op, event string) Value {
	if r, ok := bitwise(a, b, op); ok {
		return r
	}
	if r, ok := v.binaryMM(a, b, event); ok {
		return r
	}
	panic(LuaError("bitwise operand has no integer representation"))
}

func (v *VM) bitNotMM(a Value) Value {
	if i, ok := ToInteger(a); ok {
		return ^i
	}
	return v.bitwiseMM(a, a, "~", metaBNot)
}

func (v *VM) concatMM(a, b Value) Value {
	aok := isStringOrNumber(a)
	if aok && isStringOrNumber(b) {
		return ToString(a) + ToString(b)
	}
	if r, ok := v.binaryMM(a, b, metaConcat); ok {
		return r
	}
	bad := a
	if aok {
		bad = b
	}
	panic(Errorf("attempt to concatenate a %s value", TypeName(bad)))
}

func isStringOrNumber(v Value) bool {
	switch v.(type) {
	case string, int64, float64:
		return true
	}
	return false
}

func (v *VM) lenMM(val Value) Value {
	if s, ok := val.(string); ok {
		return int64(len(s))
	}
	if mm := v.getMetamethod(val, metaLen); mm != nil {
		return v.callMM(mm, val)
	}
	if t, ok := val.(*Table); ok {
		return t.Len()
	}
	panic(Errorf("attempt to get length of a %s value", TypeName(val)))
}

func (v *VM) EqualMM(a, b Value) bool { return v.equalMM(a, b) }

func (v *VM) equalMM(a, b Value) bool {
	if Equal(a, b) {
		return true
	}
	_, aIsTable := a.(*Table)
	_, bIsTable := b.(*Table)
	if !aIsTable || !bIsTable {
		return false
	}
	r, ok := v.binaryMM(a, b, metaEq)
	return ok && IsTruthy(r)
}

func (v *VM) lessMM(a, b Value) bool {
	if c, ordered, ok := compare(a, b); ok {
		return ordered && c < 0
	}
	return v.compareMM(a, b, metaLt)
}

func (v *VM) lessOrEqualMM(a, b Value) bool {
	if c, ordered, ok := compare(a, b); ok {
		return ordered && c <= 0
	}
	return v.compareMM(a, b, metaLe)
}

func (v *VM) compareMM(a, b Value, event string) bool {
	r, ok := v.binaryMM(a, b, event)
	if !ok {
		panic(compareError(a, b))
	}
	return IsTruthy(r)
}

func (v *VM) indexMM(obj, key Value) Value {
	if t, ok := obj.(*Table); ok {
		if raw := t.Get(key); raw != nil || t.metatable == nil {
			return raw
		}
	}
	if mm := v.getMetamethod(obj, metaIndex); mm != nil {
		return v.indexViaMetamethod(obj, key, mm)
	}
	if _, ok := obj.(*Table); ok {
		return nil
	}
	panic(Errorf("attempt to index a %s value", TypeName(obj)))
}

const maxMetaChain = 2000

func (v *VM) indexViaMetamethod(obj, key, mm Value) Value {
	for depth := 0; ; depth++ {
		m, ok := mm.(*Table)
		if !ok {
			return v.callMM(mm, obj, key)
		}
		raw := m.Get(key)
		if raw != nil {
			return raw
		}
		next := v.getMetamethod(m, metaIndex)
		if next == nil {
			return nil
		}
		if depth >= maxMetaChain {
			panic(LuaError("'__index' chain too long; possible loop"))
		}
		obj, mm = m, next
	}
}

func (v *VM) newIndexMM(obj, key, val Value) {
	for depth := 0; ; depth++ {
		if depth >= maxMetaChain {
			panic(LuaError("'__newindex' chain too long; possible loop"))
		}
		t, ok := obj.(*Table)
		if !ok {
			mm := v.getMetamethod(obj, metaNewIndex)
			if mm == nil {
				panic(Errorf("attempt to index a %s value", TypeName(obj)))
			}
			v.callMM(mm, obj, key, val)
			return
		}
		if t.Get(key) != nil {
			t.Set(key, val)
			return
		}
		mm := v.getMetamethod(obj, metaNewIndex)
		if mm == nil {
			t.Set(key, val)
			return
		}
		if m, isTable := mm.(*Table); isTable {
			obj = m
			continue
		}
		v.callMM(mm, obj, key, val)
		return
	}
}

func (v *VM) callMMIfNotFunction(fn Value, args []Value, nresults int) ([]Value, bool) {
	mm := v.getMetamethod(fn, metaCall)
	if mm == nil {
		return nil, false
	}
	full := append([]Value{fn}, args...)
	// A __call handler may itself be a callable table (Lua 5.4 follows the
	// chain). Walk it iteratively and bound it: recursing through CallValue
	// on a self-referencing __call never terminates and exhausts the Go stack.
	for depth := 0; ; depth++ {
		switch mm.(type) {
		case *Closure, *GoFunc:
			return v.CallValue(mm, full, nresults), true
		}
		next := v.getMetamethod(mm, metaCall)
		if next == nil {
			panic(Errorf("attempt to call a %s value", TypeName(mm)))
		}
		if depth >= maxMetaChain {
			panic(LuaError("'__call' chain too long; possible loop"))
		}
		full = append([]Value{mm}, full...)
		mm = next
	}
}
