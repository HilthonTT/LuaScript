package vm

import (
	"math"
	"sort"
	"strings"
)

// The table library honours __index, __newindex and __len like Lua 5.4. seqLen,
// geti and seti skip the lookups for the common table without a metatable.

func (v *VM) seqLen(t *Table) int64 {
	if t.metatable == nil {
		return t.Len()
	}
	n, ok := ToInteger(v.lenMM(t))
	if !ok {
		panic(LuaError("object length is not an integer"))
	}
	return n
}

func (v *VM) geti(t *Table, i int64) Value {
	if t.metatable == nil {
		return t.Get(i)
	}
	return v.indexMM(t, i)
}

func (v *VM) seti(t *Table, i int64, val Value) {
	if t.metatable == nil {
		t.Set(i, val)
		return
	}
	v.newIndexMM(t, i, val)
}

func buildTableLibrary() *Table {
	t := NewTable(0, 8)
	add := func(name string, fn func(*VM, []Value) []Value) {
		t.Set(name, &GoFunc{Name: "table." + name, Fn: fn})
	}

	add("insert", func(v *VM, args []Value) []Value {
		tbl := TableArg("table.insert", 1, args)
		switch len(args) {
		case 1:
			panic(LuaError("bad argument to 'table.insert' (value expected)"))
		case 2:
			v.seti(tbl, v.seqLen(tbl)+1, args[1])
		case 3:
			pos := IntArg("table.insert", 2, args)
			n := v.seqLen(tbl)
			if pos < 1 || pos > n+1 {
				panic(LuaError("bad argument #2 to 'table.insert' (position out of bounds)"))
			}
			for i := n; i >= pos; i-- {
				v.seti(tbl, i+1, v.geti(tbl, i))
			}
			v.seti(tbl, pos, args[2])
		default:
			panic(LuaError("wrong number of arguments to 'table.insert'"))
		}
		return nil
	})
	add("remove", func(v *VM, args []Value) []Value {
		tbl := TableArg("table.remove", 1, args)
		n := v.seqLen(tbl)
		pos := OptInt("table.remove", 2, args, n)
		// Lua 5.4 ltablib.c tremove: an explicit pos must lie in [1, n+1]
		// (an empty table therefore also accepts 0).
		if pos != n && uint64(pos)-1 > uint64(n) {
			panic(LuaError("bad argument #2 to 'table.remove' (position out of bounds)"))
		}
		removed := v.geti(tbl, pos)
		for ; pos < n; pos++ {
			v.seti(tbl, pos, v.geti(tbl, pos+1))
		}
		v.seti(tbl, pos, nil)
		return []Value{removed}
	})
	add("concat", func(v *VM, args []Value) []Value {
		tbl := TableArg("table.concat", 1, args)
		sep := OptString("table.concat", 2, args, "")
		lo := OptInt("table.concat", 3, args, 1)
		hi := OptInt("table.concat", 4, args, v.seqLen(tbl))
		if hi >= lo && uint64(hi)-uint64(lo) >= 1<<24 {
			panic(LuaError("too many elements to concat"))
		}
		var b strings.Builder
		for i := lo; i <= hi; i++ {
			if i > lo {
				b.WriteString(sep)
			}
			el := v.geti(tbl, i)
			switch e := el.(type) {
			case string:
				b.WriteString(e)
			case int64, float64:
				b.WriteString(ToString(el))
			default:
				panic(Errorf("invalid value (%s) at index %d in table for 'table.concat'", TypeName(el), i))
			}
			if i == math.MaxInt64 {
				break // i++ would wrap around and never exceed hi
			}
		}
		return []Value{b.String()}
	})
	add("sort", func(v *VM, args []Value) []Value {
		tbl := TableArg("table.sort", 1, args)
		var less func(a, b Value) bool
		if len(args) >= 2 && args[1] != nil {
			cmp := args[1]
			if _, ok := cmp.(*Closure); !ok {
				if _, ok := cmp.(*GoFunc); !ok {
					panic(Errorf("bad argument #2 to 'table.sort' (function expected, got %s)", TypeName(cmp)))
				}
			}
			less = func(a, b Value) bool {
				rs := v.CallValue(cmp, []Value{a, b}, 1)
				return len(rs) > 0 && IsTruthy(rs[0])
			}
		} else {
			less = v.lessMM
		}
		n := v.seqLen(tbl)
		if n >= math.MaxInt32 {
			panic(LuaError("bad argument #1 to 'table.sort' (array too big)"))
		}
		elems := make([]Value, max(n, 0))
		for i := range elems {
			elems[i] = v.geti(tbl, int64(i)+1)
		}
		sort.SliceStable(elems, func(i, j int) bool { return less(elems[i], elems[j]) })
		for i, e := range elems {
			v.seti(tbl, int64(i)+1, e)
		}
		return nil
	})
	add("move", func(v *VM, args []Value) []Value {
		a1 := TableArg("table.move", 1, args)
		f := IntArg("table.move", 2, args)
		e := IntArg("table.move", 3, args)
		d := IntArg("table.move", 4, args)
		a2 := a1
		if len(args) >= 5 && args[4] != nil {
			a2 = TableArg("table.move", 5, args)
		}
		if e >= f {
			if uint64(e)-uint64(f) >= 1<<24 {
				panic(LuaError("too many elements to move"))
			}
			if d > math.MaxInt64-(e-f) {
				panic(LuaError("bad argument #4 to 'table.move' (destination wrap around)"))
			}
			if d > e || d <= f || a1 != a2 {
				for i := int64(0); i <= e-f; i++ {
					v.seti(a2, d+i, v.geti(a1, f+i))
				}
			} else {
				for i := e - f; i >= 0; i-- {
					v.seti(a2, d+i, v.geti(a1, f+i))
				}
			}
		}
		return []Value{a2}
	})
	add("unpack", func(v *VM, args []Value) []Value {
		if len(args) == 0 {
			return nil
		}
		tbl := TableArg("table.unpack", 1, args)
		lo := OptInt("table.unpack", 2, args, 1)
		hi := OptInt("table.unpack", 3, args, v.seqLen(tbl))
		if hi < lo {
			return nil
		}
		if uint64(hi)-uint64(lo) >= 1<<24 {
			panic(LuaError("too many results to unpack"))
		}
		out := make([]Value, hi-lo+1)
		for i := range out {
			out[i] = v.geti(tbl, lo+int64(i))
		}
		return out
	})
	add("pack", func(_ *VM, args []Value) []Value {
		tbl := NewTable(len(args), 1)
		for i, a := range args {
			tbl.Set(int64(i+1), a)
		}
		tbl.Set("n", int64(len(args)))
		return []Value{tbl}
	})
	return t
}
