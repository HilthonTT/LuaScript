package bit32

import (
	"math"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

func call(t *testing.T, name string, args ...vm.Value) (out vm.Value, err any) {
	t.Helper()
	defer func() { err = recover() }()
	mt := newBit32().Metatable()
	fn := mt.Get("__index").(*vm.Table).Get(name).(*vm.GoFunc)
	return fn.Fn(nil, args)[0], nil
}

func TestShifts(t *testing.T) {
	const minInt = int64(math.MinInt64)
	for _, tc := range []struct {
		fn   string
		x, n int64
		want int64
	}{
		{"lshift", 1, 4, 16}, {"lshift", 16, -4, 1}, {"lshift", 1, 32, 0},
		// -mininteger is mininteger: these recursed until the stack overflowed.
		{"lshift", 1, minInt, 0}, {"rshift", 1, minInt, 0}, {"arshift", 1, minInt, 0},
		{"rshift", 16, 4, 1}, {"rshift", 1, -4, 16},
		{"arshift", 0x80000000, 31, 0xFFFFFFFF}, {"arshift", 0x80000000, 64, 0xFFFFFFFF}, {"arshift", 1, -1, 2},
		{"rrotate", 1, 1, 0x80000000}, {"lrotate", 0x80000000, 1, 1},
	} {
		if got, err := call(t, tc.fn, tc.x, tc.n); got != tc.want || err != nil {
			t.Errorf("%s(%#x, %d) = %v (%v), want %#x", tc.fn, tc.x, tc.n, got, err, tc.want)
		}
	}
}

func TestFieldBounds(t *testing.T) {
	if got, _ := call(t, "extract", int64(0xABCD), int64(4), int64(8)); got != int64(0xBC) {
		t.Errorf("extract = %v, want 0xBC", got)
	}
	if got, _ := call(t, "replace", int64(0), int64(-1), int64(0), int64(32)); got != int64(0xFFFFFFFF) {
		t.Errorf("replace = %v, want 0xFFFFFFFF", got)
	}
	// field+width overflowed and slipped past the range check.
	if got, err := call(t, "extract", int64(1), int64(math.MaxInt64), int64(1)); err == nil {
		t.Errorf("extract with a huge field = %v, want an error", got)
	}
}
