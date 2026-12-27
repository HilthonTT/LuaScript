package ndarray

import (
	"math"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func nd(shape []int, data ...float64) *ndarray {
	a := newND(shape)
	copy(a.data, data)
	return a
}

func eqData(t *testing.T, got *ndarray, want ...float64) {
	t.Helper()
	if len(got.data) != len(want) {
		t.Fatalf("length: got %d, want %d (%v)", len(got.data), len(want), got.data)
	}
	for i := range want {
		if math.Abs(got.data[i]-want[i]) > 1e-9 {
			t.Fatalf("data[%d]: got %v, want %v (full %v)", i, got.data[i], want[i], got.data)
		}
	}
}

func TestBroadcastShapes(t *testing.T) {
	cases := []struct {
		a, b, want []int
		ok         bool
	}{
		{[]int{2, 3}, []int{3}, []int{2, 3}, true},
		{[]int{2, 3}, []int{}, []int{2, 3}, true},
		{[]int{2, 1}, []int{1, 3}, []int{2, 3}, true},
		{[]int{2, 3}, []int{4}, nil, false},
	}
	for _, c := range cases {
		out, ok := broadcast(c.a, c.b)
		if ok != c.ok {
			t.Fatalf("broadcast(%v,%v) ok=%v want %v", c.a, c.b, ok, c.ok)
		}
		if ok && !intsEqual(out, c.want) {
			t.Fatalf("broadcast(%v,%v)=%v want %v", c.a, c.b, out, c.want)
		}
	}
}

func TestEwiseScalarAndRowBroadcast(t *testing.T) {
	a := nd([]int{2, 3}, 1, 2, 3, 4, 5, 6)

	got := ewise("+", a, scalarND(10), func(x, y float64) float64 { return x + y })
	eqData(t, got, 11, 12, 13, 14, 15, 16)

	row := nd([]int{3}, 100, 200, 300)
	got = ewise("+", a, row, func(x, y float64) float64 { return x + y })
	eqData(t, got, 101, 202, 303, 104, 205, 306)
}

func TestReduceAllAndAxis(t *testing.T) {
	a := nd([]int{2, 3}, 1, 2, 3, 4, 5, 6)

	if s := native.Sumf(a.data); s != 21 {
		t.Fatalf("sum all: got %v want 21", s)
	}
	col := a.alongAxis("sum", 0, native.Sumf)
	if !intsEqual(col.shape, []int{3}) {
		t.Fatalf("axis0 shape %v", col.shape)
	}
	eqData(t, col, 5, 7, 9)
	rm := a.alongAxis("mean", 1, native.Meanf)
	eqData(t, rm, 2, 5)
}

func TestReshapeInferAndTranspose(t *testing.T) {
	a := nd([]int{2, 3}, 1, 2, 3, 4, 5, 6)

	r := a.reshape("reshape", []int{3, -1})
	if !intsEqual(r.shape, []int{3, 2}) {
		t.Fatalf("reshape infer shape %v", r.shape)
	}
	eqData(t, r, 1, 2, 3, 4, 5, 6)

	tp := a.transpose("transpose", nil)
	if !intsEqual(tp.shape, []int{3, 2}) {
		t.Fatalf("transpose shape %v", tp.shape)
	}
	eqData(t, tp, 1, 4, 2, 5, 3, 6)
}

func TestMatmul(t *testing.T) {
	a := nd([]int{2, 3}, 1, 2, 3, 4, 5, 6)
	b := nd([]int{3, 2}, 7, 8, 9, 10, 11, 12)
	got := matmul(a, b)
	if !intsEqual(got.shape, []int{2, 2}) {
		t.Fatalf("matmul shape %v", got.shape)
	}
	eqData(t, got, 58, 64, 139, 154)

	v1 := nd([]int{3}, 1, 2, 3)
	v2 := nd([]int{3}, 4, 5, 6)
	dot := matmul(v1, v2)
	if dot.ndim() != 0 || dot.data[0] != 32 {
		t.Fatalf("dot: ndim=%d val=%v", dot.ndim(), dot.data[0])
	}
}

func TestReshapeMismatchPanics(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on bad reshape")
		}
	}()
	nd([]int{2, 3}, 1, 2, 3, 4, 5, 6).reshape("reshape", []int{4, 2})
}

func TestRender2D(t *testing.T) {
	a := nd([]int{2, 2}, 1, 2, 3, 4)
	got := a.render()
	want := "[[1 2],\n [3 4]]"
	if got != want {
		t.Fatalf("render:\n%q\nwant\n%q", got, want)
	}
}

func intsEqual(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func raises(t *testing.T, name string, fn func()) {
	t.Helper()
	defer func() {
		if _, ok := recover().(vm.LuaError); !ok {
			t.Errorf("%s: want a Lua error", name)
		}
	}()
	fn()
}

func TestHostileShapesRaise(t *testing.T) {
	cyclic := vm.NewTable(1, 0)
	cyclic.Set(int64(1), cyclic)
	raises(t, "self-containing table", func() { fromNested("ndarray.array", cyclic) })
	raises(t, "zeros(0, 1e12)", func() { newND([]int{0, 1_000_000_000_000}) })
	raises(t, "zeros(1e12, 0)", func() { newND([]int{1_000_000_000_000, 0}) })
}

func TestEmptyAxisToTable(t *testing.T) {
	if got := newND([]int{0, 3}).toTable().(*vm.Table).Len(); got != 0 {
		t.Errorf("zeros(0, 3):to_table() has %d rows, want 0", got)
	}
	if got := newND([]int{2, 0}).toTable().(*vm.Table).Len(); got != 2 {
		t.Errorf("zeros(2, 0):to_table() has %d rows, want 2", got)
	}
}

func TestEqualityWithOtherTables(t *testing.T) {
	eq := ndMeta().Get("__eq").(*vm.GoFunc)
	a := wrap(nd([]int{1}, 1))
	for _, tc := range []struct {
		other vm.Value
		want  bool
	}{{vm.NewTable(0, 0), false}, {wrap(nd([]int{1}, 1)), true}, {wrap(nd([]int{1}, 2)), false}} {
		if got := eq.Fn(nil, []vm.Value{a, tc.other})[0]; got != tc.want {
			t.Errorf("a == %v is %v, want %v", tc.other, got, tc.want)
		}
	}
}
