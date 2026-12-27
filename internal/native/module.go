package native

import (
	"math"
	"time"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

type Fn = func(*vm.VM, []vm.Value) []vm.Value

// Methods is a table of functions whose traceback names share a prefix.
type Methods struct {
	*vm.Table
	prefix string
}

func NewMethods(prefix string) Methods {
	return Methods{vm.NewTable(0, 8), prefix}
}

func (m Methods) Add(name string, fn Fn) {
	m.Set(name, &vm.GoFunc{Name: m.prefix + name, Fn: fn})
}

// Method adds a function called with : and rejects a missing self.
func (m Methods) Method(name string, fn Fn) {
	site := m.prefix + name
	m.Add(name, func(v *vm.VM, args []vm.Value) []vm.Value {
		vm.TableArg(site, 1, args)
		return fn(v, args)
	})
}

// Object returns an empty table that finds m through __index, and its
// metatable so callers can add further metamethods.
func (m Methods) Object() (Methods, Methods) {
	obj, mt := Methods{vm.NewTable(0, 2), m.prefix}, Methods{vm.NewTable(0, 4), m.prefix}
	mt.Set("__index", m.Table)
	obj.SetMetatable(mt.Table)
	return obj, mt
}

// Module is Object for a require()-able module: the table a loader returns.
func (m Methods) Module(version string) Methods {
	mod, _ := m.Object()
	if version != "" {
		mod.Set("VERSION", version)
	}
	return mod
}

// Preload registers a module whose table is built by load on first require.
func Preload(v *vm.VM, name string, load func() *vm.Table) {
	vm.RegisterPreload(v, name, func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{load()} })
}

// Each calls fn for every pair of t in iteration order.
func Each(t *vm.Table, fn func(k, v vm.Value)) {
	for k, v := t.Next(nil); k != nil; k, v = t.Next(k) {
		fn(k, v)
	}
}

func IsFunction(v vm.Value) bool {
	switch v.(type) {
	case *vm.Closure, *vm.GoFunc:
		return true
	}
	return false
}

func FuncArg(site string, n int, args []vm.Value) vm.Value {
	if n > len(args) {
		panic(vm.Errorf("bad argument #%d to '%s' (function expected)", n, site))
	}
	if !IsFunction(args[n-1]) {
		panic(vm.Errorf("bad argument #%d to '%s' (function expected, got %s)", n, site, vm.TypeName(args[n-1])))
	}
	return args[n-1]
}

// Arg returns argument n, or nil when there are fewer.
func Arg(args []vm.Value, n int) vm.Value {
	if n > len(args) {
		return nil
	}
	return args[n-1]
}

// OptTable returns the optional table argument n, or nil when absent.
func OptTable(site string, n int, args []vm.Value) *vm.Table {
	if n > len(args) || args[n-1] == nil {
		return nil
	}
	return vm.TableArg(site, n, args)
}

// FloatOption, IntOption and StringOption read a field of an options table that
// may be nil; a missing or unusable value gives the default.
func FloatOption(opts *vm.Table, key string, dflt float64) float64 {
	if opts != nil {
		if f, ok := vm.ToFloat(opts.Get(key)); ok {
			return f
		}
	}
	return dflt
}

func IntOption(opts *vm.Table, key string, dflt int64) int64 {
	if opts != nil {
		if i, ok := vm.ToInteger(opts.Get(key)); ok {
			return i
		}
	}
	return dflt
}

func StringOption(opts *vm.Table, key, dflt string) string {
	if opts != nil {
		if s, ok := opts.Get(key).(string); ok {
			return s
		}
	}
	return dflt
}

// Must raises err under the name site.
func Must(site string, err error) {
	if err != nil {
		panic(vm.Errorf("%s: %s", site, err.Error()))
	}
}

// maxPairwise bounds algorithms that keep a value for every pair of points: at
// this size the matrix already takes 2 GB, and running out of memory would
// kill the process rather than raise.
const maxPairwise = 1 << 14

func CheckPairwise(site string, points int) {
	if points > maxPairwise {
		panic(vm.Errorf("%s: %d points is more than the %d this algorithm can hold in memory", site, points, maxPairwise))
	}
}

// Duration converts n units to a duration, saturating instead of overflowing.
func Duration(n float64, unit time.Duration) time.Duration {
	d := n * float64(unit)
	switch {
	case !(d > 0):
		return 0
	case d >= math.MaxInt64:
		return math.MaxInt64
	}
	return time.Duration(d)
}

// IsArray reports whether t's keys are exactly 1..n for some n > 0.
func IsArray(t *vm.Table) bool {
	n, count := t.Len(), int64(0)
	for i := int64(1); i <= n; i++ {
		if t.Get(i) == nil {
			return false
		}
	}
	for k, _ := t.Next(nil); k != nil && count <= n; k, _ = t.Next(k) {
		count++
	}
	return n > 0 && count == n
}
