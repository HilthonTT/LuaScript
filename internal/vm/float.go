package vm

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

func formatFloat(x float64) string {
	if math.IsNaN(x) {
		return "-nan"
	}
	if math.IsInf(x, 1) {
		return "inf"
	}
	if math.IsInf(x, -1) {
		return "-inf"
	}
	s := strconv.FormatFloat(x, 'g', 14, 64)
	if !strings.ContainsAny(s, ".eEnN") {
		s += ".0"
	}
	return s
}

func floatToInt(f float64) (int64, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false
	}
	if f != math.Trunc(f) {
		return 0, false
	}
	if f < -9.2233720368547758e+18 || f >= 9.2233720368547758e+18 {
		return 0, false
	}
	return int64(f), true
}

func parseNumber(s string) (int64, float64, bool, bool) {
	if s == "" {
		return 0, 0, false, false
	}
	// strconv follows Go literal syntax, which Lua does not: "_" digit
	// separators and "inf"/"nan" spellings must not convert.
	if strings.ContainsAny(s, "nN_") {
		return 0, 0, false, false
	}
	lower := strings.ToLower(s)
	if strings.HasPrefix(lower, "0x") || strings.HasPrefix(lower, "-0x") || strings.HasPrefix(lower, "+0x") {
		if i, ok := parseHexInt(lower); ok {
			return i, 0, true, true
		}
		// Go insists on a binary exponent in hex floats; Lua does not.
		if !strings.Contains(lower, "p") {
			s += "p0"
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil || errors.Is(err, strconv.ErrRange) {
			return 0, f, false, true
		}
		return 0, 0, false, false
	}
	if i, err := strconv.ParseInt(s, 10, 64); err == nil {
		return i, 0, true, true
	}
	// Out of range means ±inf, as it does for a literal in source code.
	if f, err := strconv.ParseFloat(s, 64); err == nil || errors.Is(err, strconv.ErrRange) {
		return 0, f, false, true
	}
	return 0, 0, false, false
}

// parseIntBase parses an optionally signed integer in base 2..36, wrapping
// around modulo 2^64 like tonumber(s, base) does in Lua.
func parseIntBase(s string, base int64) (int64, bool) {
	digits := strings.TrimLeft(s, "+-")
	if digits == "" || len(s)-len(digits) > 1 {
		return 0, false
	}
	var n int64
	for _, c := range []byte(digits) {
		var d int64
		switch {
		case c >= '0' && c <= '9':
			d = int64(c - '0')
		case c|0x20 >= 'a' && c|0x20 <= 'z':
			d = int64(c|0x20-'a') + 10
		default:
			return 0, false
		}
		if d >= base {
			return 0, false
		}
		n = n*base + d
	}
	if s[0] == '-' {
		n = -n
	}
	return n, true
}

// parseHexInt parses a lower-cased, optionally signed "0x..." integer. Like
// Lua (and the lexer), it wraps around modulo 2^64 instead of overflowing,
// so "0xffffffffffffffff" is -1.
func parseHexInt(s string) (int64, bool) {
	sign, digits, _ := strings.Cut(s, "0x")
	if digits != "" && digits[0] < '0' { // a second sign: "0x-1"
		return 0, false
	}
	return parseIntBase(sign+digits, 16)
}

func floatArith(a, b float64, op string) Value {
	switch op {
	case "+":
		return a + b
	case "-":
		return a - b
	case "*":
		return a * b
	case "%":
		m := math.Mod(a, b)
		if m != 0 && (m < 0) != (b < 0) {
			m += b
		}
		return m
	}
	panic("internal: floatArith op " + op)
}

// log10 is math.Log10, exact for powers of ten as in C.
func log10(x float64) float64 {
	l := math.Log10(x)
	if r := math.Round(l); math.Pow10(int(r)) == x {
		return r
	}
	return l
}
