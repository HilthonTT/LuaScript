package compression

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterCompressionPreload(v *vm.VM) {
	native.Preload(v, "compression", newCompression)
}

func newCompression() *vm.Table {
	methods := native.NewMethods("compression:")

	methods.Add("symbol_count", func(_ *vm.VM, args []vm.Value) []vm.Value {
		msg := vm.StringArg("compression.symbol_count", 1, args)
		listfreq := SymbolCountOrd(msg)

		out := make([]*vm.Table, len(listfreq))
		for i, sf := range listfreq {
			out[i] = native.Array([]vm.Value{string([]byte{byte(sf.Symbol)}), int64(sf.Freq)})
		}
		return []vm.Value{native.Array(out)}
	})

	methods.Add("codes", func(_ *vm.VM, args []vm.Value) []vm.Value {
		msg := vm.StringArg("compression.codes", 1, args)
		codes, err := buildCodes(msg)
		native.Must("compression.codes", err)
		return []vm.Value{codesToTable(codes)}
	})

	methods.Add("encode", func(_ *vm.VM, args []vm.Value) []vm.Value {
		msg := vm.StringArg("compression.encode", 1, args)
		codes, err := buildCodes(msg)
		native.Must("compression.encode", err)
		bits := bitsToString(HuffEncode(codes, msg))

		out := vm.NewTable(0, 2)
		out.Set("bits", bits)
		out.Set("codes", codesToTable(codes))
		return []vm.Value{out}
	})

	methods.Add("decode", func(_ *vm.VM, args []vm.Value) []vm.Value {
		enc := vm.TableArg("compression.decode", 1, args)

		bits, ok := enc.Get("bits").(string)
		if !ok {
			panic(vm.Errorf("compression.decode: encoded table missing string field 'bits'"))
		}
		codesTable, ok := enc.Get("codes").(*vm.Table)
		if !ok {
			panic(vm.Errorf("compression.decode: encoded table missing table field 'codes'"))
		}

		reverse, err := tableToReverseMap(codesTable)
		native.Must("compression.decode", err)
		decoded, err := decodeBits(bits, reverse)
		native.Must("compression.decode", err)
		return []vm.Value{decoded}
	})

	addStdCodecs(methods)
	return methods.Module("0.1.0").Table
}

func buildCodes(msg string) (map[rune][]bool, error) {
	listfreq := SymbolCountOrd(msg)
	if len(listfreq) == 0 {
		return map[rune][]bool{}, nil
	}
	tree, err := HuffTree(listfreq)
	if err != nil {
		return nil, err
	}
	codes := make(map[rune][]bool, len(listfreq))
	if tree.symbol != -1 {
		codes[tree.symbol] = []bool{false}
		return codes, nil
	}
	HuffEncoding(tree, []bool{}, codes)
	return codes, nil
}

func decodeBits(bits string, reverse map[string]rune) (string, error) {
	var out []byte
	var cur strings.Builder
	for i := 0; i < len(bits); i++ {
		c := bits[i]
		if c != '0' && c != '1' {
			return "", fmt.Errorf("bits[%d] = %q is not '0' or '1'", i, c)
		}
		cur.WriteByte(c)
		if r, ok := reverse[cur.String()]; ok {
			out = append(out, byte(r))
			cur.Reset()
		}
	}
	if cur.Len() > 0 {
		return "", fmt.Errorf("%d trailing bit(s) did not match any code", cur.Len())
	}
	return string(out), nil
}

func bitsToString(bits []bool) string {
	buf := make([]byte, len(bits))
	for i, b := range bits {
		if b {
			buf[i] = '1'
		} else {
			buf[i] = '0'
		}
	}
	return string(buf)
}

func codesToTable(codes map[rune][]bool) *vm.Table {
	runes := slices.Sorted(maps.Keys(codes))

	pairs := make([]*vm.Table, len(runes))
	for i, r := range runes {
		pairs[i] = native.Array([]string{string([]byte{byte(r)}), bitsToString(codes[r])})
	}
	return native.Array(pairs)
}

func tableToReverseMap(t *vm.Table) (map[string]rune, error) {
	n := t.Len()
	rev := make(map[string]rune, n)
	for i := int64(1); i <= n; i++ {
		pair, ok := t.Get(i).(*vm.Table)
		if !ok {
			return nil, fmt.Errorf("codes[%d] is not a {symbol, code} pair", i)
		}
		sym, ok := pair.Get(int64(1)).(string)
		if !ok {
			return nil, fmt.Errorf("codes[%d][1] is not a string symbol", i)
		}
		code, ok := pair.Get(int64(2)).(string)
		if !ok {
			return nil, fmt.Errorf("codes[%d][2] is not a string code", i)
		}
		if len(sym) != 1 {
			return nil, fmt.Errorf("codes[%d][1] must be a single byte, got %q", i, sym)
		}
		rev[code] = rune(sym[0])
	}
	return rev, nil
}
