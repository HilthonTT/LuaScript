package bit32

import (
	"math"
	"math/bits"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterBit32Preload(v *vm.VM) {
	native.Preload(v, "bit32", newBit32)
}

func u32(name string, idx int, args []vm.Value) uint32 {
	return uint32(vm.IntArg(name, idx, args))
}

func newBit32() *vm.Table {
	methods := native.NewMethods("bit32.")

	fold := func(name string, args []vm.Value, acc uint32, op func(a, b uint32) uint32) uint32 {
		for i := range args {
			acc = op(acc, u32(name, i+1, args))
		}
		return acc
	}
	and := func(a, b uint32) uint32 { return a & b }
	addFold := func(name string, identity uint32, op func(a, b uint32) uint32) {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{int64(fold(name, args, identity, op))}
		})
	}
	addFold("band", math.MaxUint32, and)
	addFold("bor", 0, func(a, b uint32) uint32 { return a | b })
	addFold("bxor", 0, func(a, b uint32) uint32 { return a ^ b })
	methods.Add("btest", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{fold("btest", args, math.MaxUint32, and) != 0}
	})

	addUnary := func(name string, op func(x uint32) uint32) {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{int64(op(u32(name, 1, args)))}
		})
	}
	addUnary("bnot", func(x uint32) uint32 { return ^x })
	addUnary("bswap", bits.ReverseBytes32)

	addShift := func(name string, op func(x uint32, n int) uint32) {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{int64(op(u32(name, 1, args), int(vm.IntArg(name, 2, args))))}
		})
	}
	addShift("lshift", shiftLeft)
	addShift("rshift", func(x uint32, n int) uint32 { return shiftLeft(x, negate(n)) })
	addShift("arshift", func(x uint32, n int) uint32 {
		if n < 0 {
			return shiftLeft(x, negate(n))
		}
		return uint32(int32(x) >> uint(n))
	})
	addShift("lrotate", bits.RotateLeft32)
	addShift("rrotate", func(x uint32, n int) uint32 { return bits.RotateLeft32(x, -n) })

	methods.Add("extract", func(_ *vm.VM, args []vm.Value) []vm.Value {
		n := u32("extract", 1, args)
		field, mask := fieldMask("extract", 2, args)
		return []vm.Value{int64(n >> field & mask)}
	})
	methods.Add("replace", func(_ *vm.VM, args []vm.Value) []vm.Value {
		n, v := u32("replace", 1, args), u32("replace", 2, args)
		field, mask := fieldMask("replace", 3, args)
		return []vm.Value{int64(n&^(mask<<field) | (v&mask)<<field)}
	})

	return methods.Module("").Table
}

// negate is -n, except that math.mininteger (which has no negation) becomes
// the largest shift rather than itself.
func negate(n int) int {
	if n == math.MinInt {
		return math.MaxInt
	}
	return -n
}

// shiftLeft shifts right when n is negative; Go shifts of 32 or more give 0.
func shiftLeft(x uint32, n int) uint32 {
	if n < 0 {
		return x >> uint(negate(n))
	}
	return x << uint(n)
}

// fieldMask reads the (field [, width]) arguments starting at argument n.
func fieldMask(name string, n int, args []vm.Value) (field int64, mask uint32) {
	field = vm.IntArg(name, n, args)
	width := int64(1)
	if len(args) > n {
		width = vm.IntArg(name, n+1, args)
	}
	if field < 0 || field > 31 || width < 1 || width > 32-field {
		panic(vm.Errorf("bit32: field out of range (field=%d, width=%d, must satisfy 0 <= field, 1 <= width, field+width <= 32)", field, width))
	}
	return field, uint32(1<<width - 1)
}
