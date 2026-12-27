package sort

import (
	"math/rand"
	"slices"
	"testing"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

var algorithms = map[string]func([]vm.Value){"quicksort": quicksort, "bubble": bubble, "circle": circle, "simple": simple}

func TestAlgorithmsSort(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for round := range 400 {
		in := make([]vm.Value, round%40)
		for i := range in {
			in[i] = int64(rng.Intn(1 + round%23))
		}
		for name, algorithm := range algorithms {
			got := slices.Clone(in)
			algorithm(got)
			want := slices.Clone(in)
			slices.SortFunc(want, compare)
			if !slices.Equal(got, want) {
				t.Fatalf("%s(%v) = %v", name, in, got)
			}
		}
	}
}

// Sorted and all-equal input took quadratic time and linear stack depth.
func TestQuicksortHandlesOrderedInput(t *testing.T) {
	const n = 200_000
	sorted, equal := make([]vm.Value, n), make([]vm.Value, n)
	for i := range sorted {
		sorted[i], equal[i] = int64(i), int64(7)
	}
	start := time.Now()
	quicksort(sorted)
	quicksort(equal)
	if took := time.Since(start); took > 20*time.Second {
		t.Errorf("sorting ordered input took %v", took)
	}
}

func TestCompareIsExact(t *testing.T) {
	const big = int64(1) << 53
	for _, tc := range []struct {
		a, b vm.Value
		want int
	}{
		{big + 1, float64(big), 1}, {float64(big), big + 1, -1}, {big, float64(big), 0},
		{int64(-1), -0.5, -1}, {int64(0), -0.5, 1}, {int64(1), 1e300, -1}, {int64(1), -1e300, 1}, {"a", "b", -1},
	} {
		if got, ok := native.Compare(tc.a, tc.b); !ok || got != tc.want {
			t.Errorf("Compare(%v, %v) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
	if _, ok := native.Compare("a", int64(1)); ok {
		t.Error("a string and a number must not compare")
	}
}
