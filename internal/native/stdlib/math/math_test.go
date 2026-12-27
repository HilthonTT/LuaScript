package math

import (
	"math"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

func TestIntegersStayExact(t *testing.T) {
	const big = int64(1)<<53 + 1
	m := newMath()
	methods := m.Metatable().Get("__index").(*vm.Table)
	for _, tc := range []struct {
		fn   string
		args []vm.Value
		want []vm.Value
	}{
		{"floor", []vm.Value{big}, []vm.Value{big}},
		{"ceil", []vm.Value{big}, []vm.Value{big}},
		{"ceil", []vm.Value{1.2}, []vm.Value{int64(2)}},
		{"max", []vm.Value{int64(1), int64(2)}, []vm.Value{int64(2)}},
		{"max", []vm.Value{big, 1.5}, []vm.Value{big}},
		{"min", []vm.Value{int64(3), 1.5}, []vm.Value{1.5}},
		{"modf", []vm.Value{math.Inf(1)}, []vm.Value{math.Inf(1), 0.0}},
		{"modf", []vm.Value{big}, []vm.Value{big, 0.0}},
		{"modf", []vm.Value{-2.5}, []vm.Value{int64(-2), -0.5}},
		{"abs", []vm.Value{int64(-4)}, []vm.Value{int64(4)}},
	} {
		got := methods.Get(tc.fn).(*vm.GoFunc).Fn(nil, tc.args)
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Errorf("%s(%v)[%d] = %v (%T), want %v (%T)", tc.fn, tc.args, i, got[i], got[i], tc.want[i], tc.want[i])
			}
		}
	}
	for name := range constants {
		switch m.Get(name).(type) {
		case int64, float64:
		default:
			t.Errorf("math.%s is a %T, which scripts cannot use as a number", name, m.Get(name))
		}
	}
}
