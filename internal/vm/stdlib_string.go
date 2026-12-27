package vm

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

func buildStringLibrary() *Table {
	t := NewTable(0, 16)
	add := func(name string, fn func(*VM, []Value) []Value) {
		t.Set(name, &GoFunc{Name: "string." + name, Fn: fn})
	}

	add("len", func(_ *VM, args []Value) []Value {
		s := StringArg("string.len", 1, args)
		return []Value{int64(len(s))}
	})
	add("upper", func(_ *VM, args []Value) []Value {
		s := StringArg("string.upper", 1, args)
		return []Value{asciiMapCase(s, 'a', 'z', 'A'-'a')}
	})
	add("lower", func(_ *VM, args []Value) []Value {
		s := StringArg("string.lower", 1, args)
		return []Value{asciiMapCase(s, 'A', 'Z', 'a'-'A')}
	})
	add("reverse", func(_ *VM, args []Value) []Value {
		s := StringArg("string.reverse", 1, args)
		b := []byte(s)
		for i, j := 0, len(b)-1; i < j; i, j = i+1, j-1 {
			b[i], b[j] = b[j], b[i]
		}
		return []Value{string(b)}
	})
	add("rep", func(_ *VM, args []Value) []Value {
		s := StringArg("string.rep", 1, args)
		n := IntArg("string.rep", 2, args)
		if n <= 0 {
			return []Value{""}
		}
		sep := OptString("string.rep", 3, args, "")
		const maxRepLen = 256 * 1024 * 1024
		unit := int64(len(s) + len(sep))
		if unit == 0 {
			return []Value{""}
		}
		if n > maxRepLen/unit {
			panic(Errorf("string.rep: resulting string too large"))
		}
		if sep == "" {
			return []Value{strings.Repeat(s, int(n))}
		}
		var b strings.Builder
		b.Grow(int(unit*n) - len(sep))
		for i := int64(0); i < n; i++ {
			if i > 0 {
				b.WriteString(sep)
			}
			b.WriteString(s)
		}
		return []Value{b.String()}
	})
	add("sub", func(_ *VM, args []Value) []Value {
		s := StringArg("string.sub", 1, args)
		i := IntArg("string.sub", 2, args)
		ln := int64(len(s))
		j := OptInt("string.sub", 3, args, ln)
		if i < 0 {
			i = ln + i + 1
		}
		if j < 0 {
			j = ln + j + 1
		}
		if i < 1 {
			i = 1
		}
		if j > ln {
			j = ln
		}
		if i > j {
			return []Value{""}
		}
		return []Value{s[i-1 : j]}
	})
	add("byte", func(_ *VM, args []Value) []Value {
		s := StringArg("string.byte", 1, args)
		ln := int64(len(s))
		i := OptInt("string.byte", 2, args, 1)
		j := OptInt("string.byte", 3, args, i)
		if i < 0 {
			i = ln + i + 1
		}
		if j < 0 {
			j = ln + j + 1
		}
		if i < 1 {
			i = 1
		}
		if j > ln {
			j = ln
		}
		if i > j {
			return nil
		}
		if j-i >= 1<<24 {
			// Same cap as table.unpack: each result is a 16-byte Value.
			panic(LuaError("string slice too long"))
		}
		out := make([]Value, 0, j-i+1)
		for k := i; k <= j; k++ {
			out = append(out, int64(s[k-1]))
		}
		return out
	})
	add("char", func(_ *VM, args []Value) []Value {
		buf := make([]byte, len(args))
		for i, a := range args {
			b, ok := ToInteger(a)
			if !ok || b < 0 || b > 255 {
				panic(Errorf("bad argument #%d to 'string.char' (value out of range)", i+1))
			}
			buf[i] = byte(b)
		}
		return []Value{string(buf)}
	})
	add("find", func(_ *VM, args []Value) []Value {
		s := StringArg("string.find", 1, args)
		pat := StringArg("string.find", 2, args)
		init := int64(1)
		if len(args) >= 3 {
			if n, ok := args[2].(int64); ok {
				init = n
			} else if n, ok := ToInteger(args[2]); ok {
				init = n
			}
		}
		plain := false
		if len(args) >= 4 {
			plain = IsTruthy(args[3])
		}
		if !plain && PatternHasSpecials(pat) {
			startByte, endByte, caps, ok := PatternFind(s, pat, int(init))
			if !ok {
				return []Value{nil}
			}
			out := make([]Value, 0, 2+len(caps))
			out = append(out, int64(startByte), int64(endByte))
			out = append(out, caps...)
			return out
		}
		ln := int64(len(s))
		if init < 0 {
			init = ln + init + 1
		}
		if init < 1 {
			init = 1
		}
		if init > ln+1 {
			return []Value{nil}
		}
		idx := strings.Index(s[init-1:], pat)
		if idx < 0 {
			return []Value{nil}
		}
		startPos := init + int64(idx)
		endPos := startPos + int64(len(pat)) - 1
		return []Value{startPos, endPos}
	})
	add("match", func(_ *VM, args []Value) []Value {
		s := StringArg("string.match", 1, args)
		pat := StringArg("string.match", 2, args)
		init := int64(1)
		if len(args) >= 3 {
			if n, ok := ToInteger(args[2]); ok {
				init = n
			}
		}
		return PatternMatch(s, pat, int(init))
	})
	add("gmatch", func(_ *VM, args []Value) []Value {
		s := StringArg("string.gmatch", 1, args)
		pat := StringArg("string.gmatch", 2, args)
		init := int(OptInt("string.gmatch", 3, args, 1))
		it := NewGMatchIter(s, pat, init)
		iter := &GoFunc{Name: "string:gmatch:iter", Fn: func(_ *VM, _ []Value) []Value {
			r := it.Next()
			if r == nil {
				return []Value{nil}
			}
			return r
		}}
		return []Value{iter}
	})
	add("gsub", func(v *VM, args []Value) []Value {
		s := StringArg("string.gsub", 1, args)
		pat := StringArg("string.gsub", 2, args)
		if len(args) < 3 {
			panic(Errorf("bad argument #3 to 'string.gsub' (string/table/function expected)"))
		}
		repl := args[2]
		n := -1
		if len(args) >= 4 {
			if i, ok := ToInteger(args[3]); ok {
				n = int(i)
				if n < 0 {
					n = 0
				}
			}
		}
		out, count := v.patternGSub(s, pat, repl, n)
		return []Value{out, int64(count)}
	})
	add("format", func(v *VM, args []Value) []Value {
		fmtStr := StringArg("string.format", 1, args)
		return []Value{luaFormat(v, fmtStr, args[1:])}
	})
	add("pack", builtinStringPack)
	add("unpack", builtinStringUnpack)
	add("packsize", builtinStringPacksize)
	return t
}

func asciiMapCase(s string, lo, hi byte, delta int) string {
	b := []byte(s)
	changed := false
	for i, c := range b {
		if c >= lo && c <= hi {
			b[i] = byte(int(c) + delta)
			changed = true
		}
	}
	if !changed {
		return s
	}
	return string(b)
}

func luaFormat(v *VM, format string, args []Value) string {
	var b strings.Builder
	argIdx := 0
	nextArg := func() Value {
		if argIdx >= len(args) {
			panic(Errorf("bad argument #%d to 'string.format' (no value)", argIdx+2))
		}
		v := args[argIdx]
		argIdx++
		return v
	}

	i := 0
	for i < len(format) {
		if format[i] != '%' {
			b.WriteByte(format[i])
			i++
			continue
		}
		j := i + 1
		if j < len(format) && format[j] == '%' {
			b.WriteByte('%')
			i = j + 1
			continue
		}
		for j < len(format) && strings.IndexByte("-+ #0", format[j]) >= 0 {
			j++
		}
		// Lua 5.4 accepts at most two digits each for width and precision.
		// Without the cap a short format such as ("%999999d"):rep(n) asks
		// fmt for gigabytes of padding.
		digits := 0
		for j < len(format) && format[j] >= '0' && format[j] <= '9' {
			j++
			digits++
		}
		if j < len(format) && format[j] == '.' {
			j++
			pdigits := 0
			for j < len(format) && format[j] >= '0' && format[j] <= '9' {
				j++
				pdigits++
			}
			if pdigits > digits {
				digits = pdigits
			}
		}
		if digits > 2 {
			end := min(j+1, len(format))
			panic(Errorf("invalid conversion '%s' to 'string.format'", format[i:end]))
		}
		if j >= len(format) {
			panic(Errorf("invalid conversion '%s' to 'string.format'", format[i:]))
		}
		verb := format[j]
		spec := format[i : j+1]
		i = j + 1

		switch verb {
		case 'd', 'i', 'u':
			b.WriteString(fmt.Sprintf(replaceVerb(spec, 'd'), fmtArgInt(nextArg())))
		case 'o', 'x', 'X':
			b.WriteString(fmt.Sprintf(spec, uint64(fmtArgInt(nextArg()))))
		case 'c':
			b.WriteString(padText(spec, string([]byte{byte(fmtArgInt(nextArg()))})))
		case 'g', 'G':
			f := fmtArgFloat(nextArg())
			if math.IsInf(f, 0) || math.IsNaN(f) {
				b.WriteString(formatNonFinite(spec, f))
				break
			}
			if !strings.Contains(spec, ".") {
				spec = spec[:len(spec)-1] + ".6" + string(verb)
			}
			b.WriteString(fmt.Sprintf(spec, f))
		case 'e', 'E', 'f', 'F':
			f := fmtArgFloat(nextArg())
			if math.IsInf(f, 0) || math.IsNaN(f) {
				b.WriteString(formatNonFinite(spec, f))
				break
			}
			b.WriteString(fmt.Sprintf(spec, f))
		case 'a', 'A':
			b.WriteString(formatHexFloat(spec, fmtArgFloat(nextArg())))
		case 's':
			s := ToStringMM(v, nextArg())
			if _, prec, ok := strings.Cut(spec[:len(spec)-1], "."); ok {
				n, _ := strconv.Atoi(prec) // "%.s" means precision 0
				s = s[:min(n, len(s))]
			}
			b.WriteString(padText(spec, s))
		case 'q':
			b.WriteString(formatQ(nextArg()))
		default:
			panic(Errorf("invalid conversion '%%%c' to 'string.format'", verb))
		}
	}
	return b.String()
}

// formatNonFinite renders inf/nan for a %e/%f/%g conversion the way C's
// printf (and so Lua) does -- "inf", "-inf", "nan" -- instead of Go's
// "+Inf"/"NaN". Width, '-' and '+'/' ' flags are honoured; '0' padding and
// precision do not apply to non-finite values.
func formatNonFinite(spec string, f float64) string {
	body := "inf"
	if math.IsNaN(f) {
		body = "nan"
		if math.Signbit(f) {
			body = "-nan"
		}
	} else if f < 0 {
		body = "-inf"
	}
	flags := spec[1 : len(spec)-1]
	if body[0] != '-' {
		if strings.IndexByte(flags, '+') >= 0 {
			body = "+" + body
		} else if strings.IndexByte(flags, ' ') >= 0 {
			body = " " + body
		}
	}
	if v := spec[len(spec)-1]; v >= 'A' && v <= 'Z' {
		body = strings.ToUpper(body)
	}
	return padText(spec, body)
}

// padText pads s with spaces to the width in spec. Like C, and unlike fmt, it
// counts bytes rather than runes.
func padText(spec, s string) string {
	flags, _, _ := strings.Cut(spec[1:len(spec)-1], ".")
	width, _ := strconv.Atoi(strings.TrimLeft(flags, "-+ #0"))
	pad := strings.Repeat(" ", max(width-len(s), 0))
	if strings.Contains(flags, "-") {
		return s + pad
	}
	return pad + s
}

// formatHexFloat renders %a the way C does: Go writes at least two exponent
// digits ("p+00"), C as few as possible ("p+0").
func formatHexFloat(spec string, f float64) string {
	if math.IsInf(f, 0) || math.IsNaN(f) {
		return formatNonFinite(spec, f)
	}
	verb := spec[len(spec)-1] - 'a' + 'x'
	flags, prec, hasPrec := strings.Cut(spec[1:len(spec)-1], ".")
	conv := "%" + strings.TrimRight(flags, "0123456789-#")
	if hasPrec {
		conv += "." + prec
	}
	s := fmt.Sprintf(conv+string(verb), f)
	if n := len(s); s[n-2] == '0' && (s[n-3] == '+' || s[n-3] == '-') {
		s = s[:n-2] + s[n-1:]
	}
	return padText(spec, s)
}

func replaceVerb(spec string, verb byte) string {
	return spec[:len(spec)-1] + string(verb)
}

func fmtArgInt(v Value) int64 {
	if x, ok := v.(float64); ok {
		if n, ok2 := floatToInt(x); ok2 {
			return n
		}
		panic(Errorf("bad argument to 'string.format' (number has no integer representation)"))
	}
	if n, ok := ToInteger(v); ok {
		return n
	}
	panic(Errorf("bad argument to 'string.format' (number expected, got %s)", TypeName(v)))
}

func fmtArgFloat(v Value) float64 {
	if f, ok := ToFloat(v); ok {
		return f
	}
	panic(Errorf("bad argument to 'string.format' (number expected, got %s)", TypeName(v)))
}

func formatQ(v Value) string {
	switch x := v.(type) {
	case string:
		var b strings.Builder
		b.Grow(len(x) + 2)
		b.WriteByte('"')
		for i := 0; i < len(x); i++ {
			c := x[i]
			switch {
			case c == '"' || c == '\\' || c == '\n':
				b.WriteByte('\\')
				b.WriteByte(c)
			case c < 32 || c >= 127:
				if i+1 < len(x) && x[i+1] >= '0' && x[i+1] <= '9' {
					fmt.Fprintf(&b, "\\%03d", c)
				} else {
					fmt.Fprintf(&b, "\\%d", c)
				}
			default:
				b.WriteByte(c)
			}
		}
		b.WriteByte('"')
		return b.String()
	case int64:
		if x == math.MinInt64 {
			return "0x8000000000000000"
		}
		return strconv.FormatInt(x, 10)
	case float64:
		if math.IsInf(x, 1) {
			return "1e9999"
		}
		if math.IsInf(x, -1) {
			return "-1e9999"
		}
		if math.IsNaN(x) {
			return "(0/0)"
		}
		return formatHexFloat("%a", x)
	case bool:
		if x {
			return "true"
		}
		return "false"
	case nil:
		return "nil"
	}
	panic(Errorf("bad argument to 'string.format' (value has no literal form)"))
}
