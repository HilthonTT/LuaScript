package sort

import (
	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

// compare orders elements native.SortableArray has already vetted.
func compare(a, b vm.Value) int {
	order, _ := native.Compare(a, b)
	return order
}

// quicksort partitions three ways around a median of three and recurses only
// into the smaller side, so sorted and all-equal input stays fast and the
// stack stays logarithmic.
func quicksort(a []vm.Value) {
	for len(a) > 1 {
		pivot, mid, last := a[0], a[len(a)/2], a[len(a)-1]
		if compare(pivot, mid) > 0 {
			pivot, mid = mid, pivot
		}
		if compare(mid, last) > 0 {
			mid = last
		}
		if compare(pivot, mid) < 0 {
			pivot = mid
		}

		lt, i, gt := 0, 0, len(a)
		for i < gt {
			switch order := compare(a[i], pivot); {
			case order < 0:
				a[lt], a[i] = a[i], a[lt]
				lt++
				i++
			case order > 0:
				gt--
				a[gt], a[i] = a[i], a[gt]
			default:
				i++
			}
		}
		small, large := a[:lt], a[gt:]
		if len(small) > len(large) {
			small, large = large, small
		}
		quicksort(small)
		a = large
	}
}

func bubble(a []vm.Value) {
	for swapped := true; swapped; {
		swapped = false
		for i := 0; i < len(a)-1; i++ {
			swapped = order(a, i, i+1) || swapped
		}
	}
}

func circle(a []vm.Value) {
	for circlePass(a) {
	}
}

func circlePass(a []vm.Value) bool {
	if len(a) < 2 {
		return false
	}
	swapped := false
	low, high := 0, len(a)-1
	for ; low < high; low, high = low+1, high-1 {
		swapped = order(a, low, high) || swapped
	}
	if low == high {
		swapped = order(a, low, high+1) || swapped
	}
	mid := (len(a) + 1) / 2
	left := circlePass(a[:mid])
	return circlePass(a[mid:]) || left || swapped
}

func simple(a []vm.Value) {
	for i := 1; i < len(a); i++ {
		for j := range a[:i] {
			order(a, j, i)
		}
	}
}

// order swaps a[i] and a[j] if they are the wrong way round.
func order(a []vm.Value, i, j int) bool {
	if compare(a[i], a[j]) <= 0 {
		return false
	}
	a[i], a[j] = a[j], a[i]
	return true
}
