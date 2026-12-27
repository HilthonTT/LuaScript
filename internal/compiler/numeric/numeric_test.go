package numeric

import (
	"math"
	"testing"
)

func TestIntRoundsTowardsMinusInfinity(t *testing.T) {
	for _, c := range []struct{ a, b, div, mod int64 }{
		{7, 2, 3, 1}, {-7, 2, -4, 1}, {7, -2, -4, -1}, {-7, -2, 3, -1},
		{math.MinInt64, -1, math.MinInt64, 0},
	} {
		if div, mod := Int(c.a, c.b, "//"), Int(c.a, c.b, "%"); div != c.div || mod != c.mod {
			t.Errorf("%d, %d: // = %d, %% = %d; want %d, %d", c.a, c.b, div, mod, c.div, c.mod)
		}
	}
}

func TestShiftCounts(t *testing.T) {
	for _, c := range []struct{ a, n, want int64 }{
		{1, 63, math.MinInt64}, {1, 64, 0}, {-1, -63, 1}, {8, -2, 2}, {1, math.MinInt64, 0},
	} {
		if got := Int(c.a, c.n, "<<"); got != c.want {
			t.Errorf("%d << %d = %d, want %d", c.a, c.n, got, c.want)
		}
	}
}

func TestCompareIntFloat(t *testing.T) {
	for _, c := range []struct {
		i    int64
		f    float64
		want int
	}{
		{1, 1, 0}, {1, 1.5, -1}, {-1, -1.5, 1}, {0, -0.5, 1}, {0, 0.5, -1},
		{1<<53 + 1, 1 << 53, 1}, {math.MaxInt64, 1 << 63, -1}, {math.MinInt64, -(1 << 63), 0},
		{0, math.Inf(1), -1}, {0, math.Inf(-1), 1},
	} {
		if got, ok := CompareIntFloat(c.i, c.f); !ok || got != c.want {
			t.Errorf("CompareIntFloat(%d, %v) = %d, %v; want %d", c.i, c.f, got, ok, c.want)
		}
	}
	if _, ok := CompareIntFloat(0, math.NaN()); ok {
		t.Error("NaN must be unordered")
	}
}
