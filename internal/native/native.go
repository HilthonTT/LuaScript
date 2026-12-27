package native

import (
	"cmp"
	"math"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

// SortableArray copies t's array part, which must hold only numbers or only
// strings. Integers mixed with floats are promoted, so that one order applies.
func SortableArray(site string, t *vm.Table) []vm.Value {
	out := make([]vm.Value, t.Len())
	var ints, floats, strs bool
	for i := range out {
		out[i] = t.Get(int64(i + 1))
		switch out[i].(type) {
		case int64:
			ints = true
		case float64:
			floats = true
		case string:
			strs = true
		case nil:
			panic(vm.Errorf("%s: nil value at index %d", site, i+1))
		default:
			panic(vm.Errorf("%s: unsortable value at index %d", site, i+1))
		}
	}
	if strs && (ints || floats) {
		panic(vm.Errorf("%s: cannot sort array mixing strings with numbers", site))
	}
	if ints && floats {
		for i, v := range out {
			if n, ok := v.(int64); ok {
				out[i] = float64(n)
			}
		}
	}
	return out
}

// Floats copies t's array part, which must hold only numbers.
func Floats(site string, t *vm.Table) []float64 {
	out := make([]float64, t.Len())
	for i := range out {
		switch v := t.Get(int64(i + 1)).(type) {
		case int64:
			out[i] = float64(v)
		case float64:
			out[i] = v
		case nil:
			panic(vm.Errorf("%s: nil value at index %d", site, i+1))
		default:
			panic(vm.Errorf("%s: expected an array of numbers", site))
		}
	}
	return out
}

// Array returns values as a new table.
func Array[T any](values []T) *vm.Table {
	t := vm.NewTable(len(values), 0)
	WriteBack(t, values)
	return t
}

func WriteBack[T any](t *vm.Table, values []T) {
	for i, v := range values {
		t.Set(int64(i+1), v)
	}
}

// MapKey makes equal keys identical for a Go map: 1 and 1.0 are the same key,
// as they are in a table.
func MapKey(v vm.Value) vm.Value {
	if f, ok := v.(float64); ok && f == math.Trunc(f) && f >= math.MinInt64 && f < math.MaxInt64 {
		return int64(f)
	}
	return v
}

// Compare orders two numbers, exactly even where an int64 has no float64, or
// two strings. ok is false for anything else.
func Compare(a, b vm.Value) (order int, ok bool) {
	switch x := a.(type) {
	case string:
		if y, ok := b.(string); ok {
			return cmp.Compare(x, y), true
		}
	case int64:
		switch y := b.(type) {
		case int64:
			return cmp.Compare(x, y), true
		case float64:
			return compareIntFloat(x, y), true
		}
	case float64:
		switch y := b.(type) {
		case int64:
			return -compareIntFloat(y, x), true
		case float64:
			return cmp.Compare(x, y), true
		}
	}
	return 0, false
}

func compareIntFloat(i int64, f float64) int {
	switch {
	case math.IsNaN(f), f < math.MinInt64:
		return 1
	case f >= math.MaxInt64:
		return -1
	}
	floor := math.Floor(f)
	if order := cmp.Compare(i, int64(floor)); order != 0 || floor == f {
		return order
	}
	return -1
}

func Clamp(x, lo, hi float64) float64 {
	if x < lo {
		return lo
	}
	if x > hi {
		return hi
	}
	return x
}

func ClampInt(x, lo, hi int) int { return max(lo, min(x, hi)) }
