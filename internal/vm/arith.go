package vm

import (
	"cmp"
	"fmt"

	"github.com/hilthontt/luascript/v3/internal/compiler/numeric"
)

type LuaError string

func (e LuaError) Error() string {
	return string(e)
}

func Errorf(format string, args ...any) LuaError {
	return LuaError(fmt.Sprintf(format, args...))
}

// arith evaluates an arithmetic operator on numbers and numeric strings; ok is
// false for other operands.
func arith(a, b Value, op string) (r Value, ok bool) {
	ai, af, aIsInt, aOk := ToNumber(a)
	bi, bf, bIsInt, bOk := ToNumber(b)
	if !aOk || !bOk {
		return nil, false
	}
	if aIsInt && bIsInt && op != "/" && op != "^" {
		return intArith(ai, bi, op), true
	}
	if aIsInt {
		af = float64(ai)
	}
	if bIsInt {
		bf = float64(bi)
	}
	return numeric.Float(af, bf, op), true
}

func intArith(a, b int64, op string) Value {
	if b == 0 && (op == "//" || op == "%") {
		panic(LuaError("attempt to perform 'n" + op + "0'"))
	}
	return internInt(numeric.Int(a, b, op))
}

// bitwise is arith for the bitwise operators, which want integral operands.
func bitwise(a, b Value, op string) (r Value, ok bool) {
	x, aOk := ToInteger(a)
	y, bOk := ToInteger(b)
	if !aOk || !bOk {
		return nil, false
	}
	return internInt(numeric.Int(x, y, op)), true
}

// compare orders two numbers or two strings. ok is false for other operands;
// ordered is false when one of the numbers is NaN.
func compare(a, b Value) (c int, ordered, ok bool) {
	switch x := a.(type) {
	case int64:
		switch y := b.(type) {
		case int64:
			return cmp.Compare(x, y), true, true
		case float64:
			c, ordered = numeric.CompareIntFloat(x, y)
			return c, ordered, true
		}
	case float64:
		switch y := b.(type) {
		case int64:
			c, ordered = numeric.CompareIntFloat(y, x)
			return -c, ordered, true
		case float64:
			return cmp.Compare(x, y), x == x && y == y, true
		}
	case string:
		if y, isString := b.(string); isString {
			return cmp.Compare(x, y), true, true
		}
	}
	return 0, false, false
}

func less(a, b Value) bool {
	c, ordered, ok := compare(a, b)
	if !ok {
		panic(compareError(a, b))
	}
	return ordered && c < 0
}

func compareError(a, b Value) LuaError {
	return Errorf("attempt to compare %s with %s", TypeName(a), TypeName(b))
}

func firstNonNumber(a, b Value) Value {
	if _, _, _, ok := ToNumber(a); !ok {
		return a
	}
	return b
}
