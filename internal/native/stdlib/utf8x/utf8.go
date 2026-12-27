package utf8x

import (
	"strings"
	"unicode/utf8"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

const charpattern = "[\x00-\x7F\xC2-\xFD][\x80-\xBF]*"

func RegisterUTF8Preload(v *vm.VM) {
	native.Preload(v, "utf8", newUTF8)
}

func newUTF8() *vm.Table {
	methods := native.NewMethods("utf8.")
	add := methods.Add

	add("char", func(_ *vm.VM, args []vm.Value) []vm.Value {
		var b strings.Builder
		for i, a := range args {
			n, ok := vm.ToInteger(a)
			if !ok {
				panic(vm.Errorf("bad argument #%d to 'char' (number expected)", i+1))
			}
			if n < 0 || n > 0x7FFFFFFF {
				panic(vm.Errorf("bad argument #%d to 'char' (value %d out of range)", i+1, n))
			}
			b.Write(encodeLua(uint32(n)))
		}
		return []vm.Value{b.String()}
	})

	add("codepoint", func(_ *vm.VM, args []vm.Value) []vm.Value {
		s := vm.StringArg("codepoint", 1, args)
		i := vm.OptInt("codepoint", 2, args, 1)
		j := vm.OptInt("codepoint", 3, args, i)
		bi, bj := luaRange(s, i, j)
		var out []vm.Value
		idx := bi
		for idx < bj {
			r, sz := utf8.DecodeRuneInString(s[idx:])
			if r == utf8.RuneError && sz <= 1 {
				panic(vm.Errorf("invalid UTF-8 code at byte %d", idx+1))
			}
			out = append(out, int64(r))
			idx += sz
		}
		return out
	})

	add("len", func(_ *vm.VM, args []vm.Value) []vm.Value {
		s := vm.StringArg("len", 1, args)
		i := vm.OptInt("len", 2, args, 1)
		j := vm.OptInt("len", 3, args, -1)
		bi, bj := luaRange(s, i, j)
		count := int64(0)
		idx := bi
		for idx < bj {
			r, sz := utf8.DecodeRuneInString(s[idx:])
			if r == utf8.RuneError && sz <= 1 {
				return []vm.Value{nil, int64(idx + 1)}
			}
			count++
			idx += sz
		}
		return []vm.Value{count}
	})

	add("offset", func(_ *vm.VM, args []vm.Value) []vm.Value {
		s := vm.StringArg("offset", 1, args)
		n := vm.IntArg("offset", 2, args)
		i := int64(1)
		if n < 0 {
			i = int64(len(s)) + 1
		}
		idx := luaPos1(s, vm.OptInt("offset", 3, args, i))
		if idx < 0 || idx > len(s) {
			panic(vm.Errorf("bad argument #3 to 'offset' (position out of bounds)"))
		}
		switch {
		case n > 0:
			n--
			for n > 0 && idx < len(s) {
				_, sz := utf8.DecodeRuneInString(s[idx:])
				idx += sz
				n--
			}
			if n > 0 {
				return []vm.Value{nil}
			}
		case n < 0:
			for n < 0 && idx > 0 {
				idx--
				for idx > 0 && (s[idx]&0xC0) == 0x80 {
					idx--
				}
				n++
			}
			if n < 0 {
				return []vm.Value{nil}
			}
		default:
			for idx > 0 && idx < len(s) && (s[idx]&0xC0) == 0x80 {
				idx--
			}
		}
		return []vm.Value{int64(idx + 1)}
	})

	add("codes", func(_ *vm.VM, args []vm.Value) []vm.Value {
		s := vm.StringArg("codes", 1, args)
		iter := &vm.GoFunc{Name: "utf8:codes:iter", Fn: func(_ *vm.VM, a []vm.Value) []vm.Value {
			cur := int64(0)
			if len(a) >= 2 {
				if n, ok := vm.ToInteger(a[1]); ok {
					cur = n
				}
			}
			idx := 0
			if cur > 0 {
				idx = int(cur - 1)
				if idx < len(s) {
					_, sz := utf8.DecodeRuneInString(s[idx:])
					idx += sz
				}
			}
			if idx >= len(s) {
				return []vm.Value{nil}
			}
			r, sz := utf8.DecodeRuneInString(s[idx:])
			if r == utf8.RuneError && sz <= 1 {
				panic(vm.Errorf("invalid UTF-8 code at byte %d", idx+1))
			}
			return []vm.Value{int64(idx + 1), int64(r)}
		}}
		return []vm.Value{iter, s, int64(0)}
	})

	m := methods.Module("")
	m.Set("charpattern", charpattern)
	return m.Table
}

// encodeLua encodes r in up to six bytes, as Lua does for values past Unicode.
func encodeLua(r uint32) []byte {
	if r < 0x80 {
		return []byte{byte(r)}
	}
	var tail []byte
	lead := uint32(0x3F) // the largest value the first byte still has room for
	for r > lead {
		tail = append([]byte{byte(0x80 | r&0x3F)}, tail...)
		r >>= 6
		lead >>= 1
	}
	return append([]byte{byte(^(lead<<1 | 1) | r)}, tail...)
}

func luaRange(s string, i, j int64) (int, int) {
	n := int64(len(s))
	if i < 0 {
		i = n + 1 + i
	}
	if j < 0 {
		j = n + 1 + j
	}
	if i < 1 {
		i = 1
	}
	if j > n {
		j = n
	}
	if i > j {
		return 0, 0
	}
	return int(i - 1), int(j)
}

func luaPos1(s string, i int64) int {
	n := int64(len(s))
	if i < 0 {
		i = n + 1 + i
	}
	return int(i - 1)
}
