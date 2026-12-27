package sort

import (
	"slices"
	stdsort "sort"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterSortPreload(v *vm.VM) {
	native.Preload(v, "sort", newSort)
}

func newSort() *vm.Table {
	methods := native.NewMethods("sort:")

	for name, algorithm := range map[string]func([]vm.Value){
		"quicksort": quicksort, "bubble": bubble, "circle": circle, "simple": simple,
	} {
		site := "sort." + name
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return sortArray(site, vm.TableArg(site, 1, args), algorithm)
		})
	}

	// sort and stable take an optional comparator.
	addSort := func(name string, sort func([]vm.Value), sortBy func(any, func(i, j int) bool)) {
		site := "sort." + name
		methods.Add(name, func(v *vm.VM, args []vm.Value) []vm.Value {
			t := vm.TableArg(site, 1, args)
			if len(args) < 2 || args[1] == nil {
				return sortArray(site, t, sort)
			}
			cmp := native.FuncArg(site, 2, args)
			snap := make([]vm.Value, t.Len())
			for i := range snap {
				snap[i] = t.Get(int64(i + 1))
			}
			sortBy(snap, func(i, j int) bool { return callLess(v, cmp, snap[i], snap[j]) })
			native.WriteBack(t, snap)
			return []vm.Value{t}
		})
	}
	addSort("sort", func(a []vm.Value) { slices.SortFunc(a, compare) }, stdsort.Slice)
	addSort("stable", func(a []vm.Value) { slices.SortStableFunc(a, compare) }, stdsort.SliceStable)

	methods.Add("reverse", func(_ *vm.VM, args []vm.Value) []vm.Value {
		t := vm.TableArg("sort.reverse", 1, args)
		for i, j := int64(1), t.Len(); i < j; i, j = i+1, j-1 {
			a, b := t.Get(i), t.Get(j)
			t.Set(i, b)
			t.Set(j, a)
		}
		return []vm.Value{t}
	})

	methods.Add("is_sorted", func(v *vm.VM, args []vm.Value) []vm.Value {
		t := vm.TableArg("sort.is_sorted", 1, args)
		less := func(a, b vm.Value) bool {
			order, ok := native.Compare(a, b)
			if !ok {
				panic(vm.Errorf("sort.is_sorted: cannot compare %s with %s", vm.TypeName(b), vm.TypeName(a)))
			}
			return order < 0
		}
		if len(args) >= 2 && args[1] != nil {
			cmp := native.FuncArg("sort.is_sorted", 2, args)
			less = func(a, b vm.Value) bool { return callLess(v, cmp, a, b) }
		}
		for i := int64(2); i <= t.Len(); i++ {
			if less(t.Get(i), t.Get(i-1)) {
				return []vm.Value{false}
			}
		}
		return []vm.Value{true}
	})

	return methods.Module("0.1.0").Table
}

func sortArray(site string, t *vm.Table, sort func([]vm.Value)) []vm.Value {
	a := native.SortableArray(site, t)
	sort(a)
	native.WriteBack(t, a)
	return []vm.Value{t}
}

func callLess(v *vm.VM, cmp, a, b vm.Value) bool {
	r := v.CallValue(cmp, []vm.Value{a, b}, 1)
	return len(r) > 0 && vm.IsTruthy(r[0])
}
