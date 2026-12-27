// Package numeric defines what LuaScript's arithmetic operators compute. The
// constant folder and the VM both use it, so folding cannot change a result.
package numeric

import (
	"cmp"
	"math"
)

// Int evaluates an operator with an integer result. The caller rules out a zero
// divisor for // and %.
func Int(a, b int64, op string) int64 {
	switch op {
	case "+":
		return a + b
	case "-":
		return a - b
	case "*":
		return a * b
	case "//":
		q := a / b
		if a%b != 0 && (a^b) < 0 {
			q--
		}
		return q
	case "%":
		r := a % b
		if r != 0 && (r^b) < 0 {
			r += b
		}
		return r
	case "&":
		return a & b
	case "|":
		return a | b
	case "~":
		return a ^ b
	case "<<":
		return shiftLeft(a, b)
	case ">>":
		return shiftLeft(a, -b)
	}
	panic("numeric: no integer operator " + op)
}

// Float evaluates an operator with a float result.
func Float(a, b float64, op string) float64 {
	switch op {
	case "+":
		return a + b
	case "-":
		return a - b
	case "*":
		return a * b
	case "/":
		return a / b
	case "//":
		return math.Floor(a / b)
	case "^":
		return math.Pow(a, b)
	case "%":
		r := math.Mod(a, b)
		if r != 0 && (r < 0) != (b < 0) {
			r += b
		}
		return r
	}
	panic("numeric: no float operator " + op)
}

// shiftLeft shifts logically; a negative count shifts right.
func shiftLeft(x, n int64) int64 {
	switch {
	case n >= 64 || n <= -64:
		return 0
	case n >= 0:
		return int64(uint64(x) << uint64(n))
	}
	return int64(uint64(x) >> uint64(-n))
}

// CompareIntFloat compares i with f exactly, unlike converting i to a float.
// ok is false when f is NaN, which is unordered.
func CompareIntFloat(i int64, f float64) (c int, ok bool) {
	const two63 = 1 << 63
	switch {
	case math.IsNaN(f):
		return 0, false
	case f >= two63:
		return -1, true
	case f < -two63:
		return 1, true
	}
	whole := int64(f)
	return cmp.Or(cmp.Compare(i, whole), cmp.Compare(float64(whole), f)), true
}

// Ordered reports whether the comparison op ("<", "<=", ">" or ">=") holds
// for two values that compare as c.
func Ordered(op string, c int) bool {
	switch op {
	case "<":
		return c < 0
	case "<=":
		return c <= 0
	case ">":
		return c > 0
	}
	return c >= 0
}
