package math

import (
	"math"
	"math/rand"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterMathPreload(v *vm.VM) {
	native.Preload(v, "math", newMath)
}

var constants = map[string]vm.Value{
	"e": math.E, "pi": math.Pi, "phi": math.Phi,
	"sqrt2": math.Sqrt2, "sqrte": math.SqrtE, "sqrtpi": math.SqrtPi, "sqrtphi": math.SqrtPhi,
	"ln2": math.Ln2, "log2e": math.Log2E, "ln10": math.Ln10, "log10e": math.Log10E,

	"maxfloat32": math.MaxFloat32, "smallestnonzerofloat32": math.SmallestNonzeroFloat32,
	"maxfloat64": math.MaxFloat64, "smallestnonzerofloat64": math.SmallestNonzeroFloat64,
	"huge": math.Inf(1), "nan": math.NaN(),

	// Integers must be int64: a plain Go int is opaque userdata to scripts.
	"maxint": int64(math.MaxInt), "minint": int64(math.MinInt),
	"maxint8": int64(math.MaxInt8), "minint8": int64(math.MinInt8),
	"maxint16": int64(math.MaxInt16), "minint16": int64(math.MinInt16),
	"maxint32": int64(math.MaxInt32), "minint32": int64(math.MinInt32),
	"maxint64": int64(math.MaxInt64), "minint64": int64(math.MinInt64),
	"maxuint8": int64(math.MaxUint8), "maxuint16": int64(math.MaxUint16), "maxuint32": int64(math.MaxUint32),
}

var unary = map[string]func(float64) float64{
	"cos": math.Cos, "cosh": math.Cosh, "sin": math.Sin, "sinh": math.Sinh, "tan": math.Tan, "tanh": math.Tanh,
	"acos": math.Acos, "acosh": math.Acosh, "asin": math.Asin, "asinh": math.Asinh, "atan": math.Atan, "atanh": math.Atanh,
	"exp": math.Exp, "sqrt": math.Sqrt, "cbrt": math.Cbrt, "erf": math.Erf, "erfc": math.Erfc,
	"deg": func(x float64) float64 { return x * (180 / math.Pi) },
	"rad": func(x float64) float64 { return x * (math.Pi / 180) },
}

func newMath() *vm.Table {
	methods := native.NewMethods("math:")

	for name, fn := range unary {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{fn(vm.FloatArg(name, 1, args))}
		})
	}

	methods.Add("abs", func(_ *vm.VM, args []vm.Value) []vm.Value {
		if i, ok := vm.AnyArg("abs", 1, args).(int64); ok {
			return []vm.Value{max(i, -i)}
		}
		return []vm.Value{math.Abs(vm.FloatArg("abs", 1, args))}
	})
	for name, round := range map[string]func(float64) float64{"floor": math.Floor, "ceil": math.Ceil} {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			i, f, isInt, _ := vm.NumArg(name, 1, args)
			if isInt { // a float would lose digits above 2^53
				return []vm.Value{i}
			}
			return []vm.Value{toIntIfPossible(round(f))}
		})
	}

	methods.Add("fmod", func(_ *vm.VM, args []vm.Value) []vm.Value {
		if len(args) >= 2 {
			if xi, okx := args[0].(int64); okx {
				if yi, oky := args[1].(int64); oky {
					if yi == 0 {
						panic(vm.LuaError("bad argument #2 to 'fmod' (zero)"))
					}
					return []vm.Value{xi % yi}
				}
			}
		}
		x := vm.FloatArg("x", 1, args)
		y := vm.FloatArg("y", 2, args)
		return []vm.Value{math.Mod(x, y)}
	})

	methods.Add("log", func(_ *vm.VM, args []vm.Value) []vm.Value {
		x := vm.FloatArg("x", 1, args)
		if len(args) >= 2 && args[1] != nil {
			base := vm.FloatArg("base", 2, args)
			switch base {
			case 2:
				return []vm.Value{math.Log2(x)}
			case 10:
				return []vm.Value{math.Log10(x)}
			default:
				return []vm.Value{math.Log(x) / math.Log(base)}
			}
		}
		return []vm.Value{math.Log(x)}
	})

	methods.Add("modf", func(_ *vm.VM, args []vm.Value) []vm.Value {
		i, f, isInt, _ := vm.NumArg("value", 1, args)
		if isInt {
			return []vm.Value{i, 0.0}
		}
		intPart, fracPart := math.Modf(f)
		if math.IsInf(f, 0) {
			fracPart = 0
		}
		return []vm.Value{toIntIfPossible(intPart), fracPart}
	})

	methods.Add("tointeger", func(_ *vm.VM, args []vm.Value) []vm.Value {
		switch vm.AnyArg("tointeger", 1, args).(type) {
		case int64, float64:
			if i, ok := vm.ToInteger(args[0]); ok {
				return []vm.Value{i}
			}
		}
		return []vm.Value{nil}
	})

	methods.Add("ult", func(_ *vm.VM, args []vm.Value) []vm.Value {
		x := vm.IntArg("m", 1, args)
		y := vm.IntArg("n", 2, args)
		return []vm.Value{uint64(x) < uint64(y)}
	})

	methods.Add("random", func(_ *vm.VM, args []vm.Value) []vm.Value {
		switch len(args) {
		case 0:
			return []vm.Value{rand.Float64()}
		case 1:
			upper := vm.IntArg("m", 1, args)
			if upper == 0 {
				return []vm.Value{int64(rand.Uint64())}
			}
			if upper < 0 {
				panic(vm.Errorf("bad argument #1 to 'random' (interval is empty)"))
			}
			return []vm.Value{1 + rand.Int63n(upper)}
		default:
			lower := vm.IntArg("m", 1, args)
			upper := vm.IntArg("n", 2, args)
			if lower > upper {
				panic(vm.Errorf("bad argument #2 to 'random' (interval is empty)"))
			}
			span := uint64(upper) - uint64(lower)
			if span == ^uint64(0) {
				return []vm.Value{int64(rand.Uint64())}
			}
			return []vm.Value{lower + int64(rand.Uint64()%(span+1))}
		}
	})

	methods.Add("pow", func(_ *vm.VM, args []vm.Value) []vm.Value {
		x := vm.FloatArg("x", 1, args)
		y := vm.FloatArg("y", 2, args)
		return []vm.Value{math.Pow(x, y)}
	})

	for name, sign := range map[string]int{"max": 1, "min": -1} {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{extreme("math."+name, args, sign)}
		})
	}
	methods.Add("mean", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{native.Meanf(numbersArg("math.mean", args))}
	})

	methods.Add("variance", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{native.Variancef(floatsArg("math.variance", args))}
	})

	methods.Add("standard_deviation", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{native.Stddevf(floatsArg("math.standard_deviation", args))}
	})

	methods.Add("softmax", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{native.Array(native.Softmax(floatsArg("math.softmax", args)))}
	})

	methods.Add("clamp", func(_ *vm.VM, args []vm.Value) []vm.Value {
		x := vm.FloatArg("x", 1, args)
		min := vm.FloatArg("min", 2, args)
		max := vm.FloatArg("max", 3, args)
		return []vm.Value{native.Clamp(x, min, max)}
	})

	mod := methods.Module("0.1.0").Table
	for name, value := range constants {
		mod.Set(name, value)
	}
	return mod
}

func toIntIfPossible(f float64) vm.Value {
	if i, ok := vm.ToInteger(f); ok {
		return i
	}
	return f
}

// numberList returns the arguments, or the elements of a lone array argument.
func numberList(site string, args []vm.Value) []vm.Value {
	list := args
	if len(args) == 1 {
		if t, ok := args[0].(*vm.Table); ok {
			native.Floats(site, t) // every element must be a number
			list = make([]vm.Value, t.Len())
			for i := range list {
				list[i] = t.Get(int64(i + 1))
			}
		}
	}
	if len(list) == 0 {
		panic(vm.Errorf("bad argument #1 to '%s' (number or non-empty array expected)", site))
	}
	return list
}

func numbersArg(site string, args []vm.Value) []float64 {
	list := numberList(site, args)
	nums := make([]float64, len(list))
	for i := range list {
		nums[i] = vm.FloatArg(site, i+1, list)
	}
	return nums
}

// extreme returns the largest (sign 1) or smallest (sign -1) number unchanged,
// so an integer stays one.
func extreme(site string, args []vm.Value, sign int) vm.Value {
	var best vm.Value
	list := numberList(site, args)
	for n := range list {
		i, f, isInt, _ := vm.NumArg(site, n+1, list)
		var x vm.Value = f
		if isInt {
			x = i
		}
		if best == nil {
			best = x
		} else if order, _ := native.Compare(x, best); order*sign > 0 {
			best = x
		}
	}
	return best
}

func floatsArg(site string, args []vm.Value) []float64 {
	return native.Floats(site, vm.TableArg(site, 1, args))
}
