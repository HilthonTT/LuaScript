package ndarray

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func buildMeta() *vm.Table {
	methods := native.NewMethods("ndarray:")
	set := methods.Add

	set("shape", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:shape", args)
		t := vm.NewTable(len(a.shape), 0)
		for i, d := range a.shape {
			t.Set(int64(i+1), int64(d))
		}
		return []vm.Value{t}
	})
	set("ndim", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{int64(selfND("ndarray:ndim", args).ndim())}
	})
	set("size", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{int64(selfND("ndarray:size", args).size())}
	})

	set("get", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:get", args)
		return []vm.Value{a.data[a.flatIndex("ndarray:get", args[1:])]}
	})
	set("set", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:set", args)
		val := vm.FloatArg("ndarray:set", 2, args)
		a.data[a.flatIndex("ndarray:set", args[2:])] = val
		return nil
	})

	set("reshape", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:reshape", args)
		return []vm.Value{wrap(a.reshape("ndarray:reshape", shapeArgs("ndarray:reshape", args, 2)))}
	})
	set("flatten", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:flatten", args)
		return []vm.Value{wrap(a.reshape("ndarray:flatten", []int{a.size()}))}
	})
	set("transpose", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:transpose", args)
		var perm []int
		if len(args) > 1 {
			perm = shapeArgs("ndarray:transpose", args, 2)
		}
		return []vm.Value{wrap(a.transpose("ndarray:transpose", perm))}
	})
	set("copy", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:copy", args)
		return []vm.Value{wrap(a.unary(func(x float64) float64 { return x }))}
	})

	reduction := func(name string, all func([]float64) float64) {
		set(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			a := selfND("ndarray:"+name, args)
			if ax := native.Arg(args, 2); ax != nil {
				axis := int(vm.IntArg("ndarray:"+name, 2, args)) - 1
				return []vm.Value{result(a.alongAxis("ndarray:"+name, axis, all))}
			}
			return []vm.Value{all(a.data)}
		})
	}
	reduction("sum", native.Sumf)
	reduction("mean", native.Meanf)
	reduction("prod", native.Productf)
	reduction("max", orNaN(native.Maxf))
	reduction("min", orNaN(native.Minf))
	reduction("var", varf)
	reduction("std", func(xs []float64) float64 { return math.Sqrt(varf(xs)) })

	set("argmax", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:argmax", args)
		return []vm.Value{int64(argExtreme(a.data, true) + 1)}
	})
	set("argmin", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:argmin", args)
		return []vm.Value{int64(argExtreme(a.data, false) + 1)}
	})

	unary := func(name string, f func(float64) float64) {
		set(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{wrap(selfND("ndarray:"+name, args).unary(f))}
		})
	}
	for name, f := range map[string]func(float64) float64{
		"abs": math.Abs, "floor": math.Floor, "ceil": math.Ceil, "round": math.Round,
		"exp": math.Exp, "log": math.Log, "log2": math.Log2, "log10": math.Log10, "sqrt": math.Sqrt,
		"sin": math.Sin, "cos": math.Cos, "asin": math.Asin, "acos": math.Acos, "atan": math.Atan,
		"sinh": math.Sinh, "cosh": math.Cosh, "tanh": math.Tanh,
		"neg": negate,
		"sign": func(x float64) float64 {
			switch {
			case x > 0:
				return 1
			case x < 0:
				return -1
			}
			return 0
		},
	} {
		unary(name, f)
	}

	set("sort", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:sort", args)
		return []vm.Value{wrap(vector(native.SortedCopy(a.data)))}
	})

	set("argsort", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:argsort", args)
		idx := make([]int, len(a.data))
		for i := range idx {
			idx[i] = i
		}
		sort.SliceStable(idx, func(i, j int) bool { return a.data[idx[i]] < a.data[idx[j]] })
		out := make([]float64, len(idx))
		for i, v := range idx {
			out[i] = float64(v + 1)
		}
		return []vm.Value{wrap(vector(out))}
	})

	set("median", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:median", args)
		if len(a.data) == 0 {
			panic(vm.Errorf("ndarray:median: array is empty"))
		}
		return []vm.Value{native.Quantile(native.SortedCopy(a.data), 0.5)}
	})

	set("cumsum", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:cumsum", args)
		run := 0.0
		out := a.unary(func(x float64) float64 { run += x; return run })
		return []vm.Value{wrap(vector(out.data))}
	})
	set("diff", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:diff", args)
		if len(a.data) < 2 {
			return []vm.Value{wrap(vector(nil))}
		}
		out := make([]float64, len(a.data)-1)
		for i := 1; i < len(a.data); i++ {
			out[i-1] = a.data[i] - a.data[i-1]
		}
		return []vm.Value{wrap(vector(out))}
	})

	set("any", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:any", args)
		for _, x := range a.data {
			if x != 0 {
				return []vm.Value{true}
			}
		}
		return []vm.Value{false}
	})
	set("all", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:all", args)
		for _, x := range a.data {
			if x == 0 {
				return []vm.Value{false}
			}
		}
		return []vm.Value{true}
	})

	set("nonzero", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:nonzero", args)
		var out []float64
		for i, x := range a.data {
			if x != 0 {
				out = append(out, float64(i+1))
			}
		}
		return []vm.Value{wrap(vector(out))}
	})

	set("count_nonzero", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:count_nonzero", args)
		n := int64(0)
		for _, x := range a.data {
			if x != 0 {
				n++
			}
		}
		return []vm.Value{n}
	})

	set("pow", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:pow", args)
		e := vm.FloatArg("ndarray:pow", 2, args)
		return []vm.Value{wrap(a.unary(func(x float64) float64 { return math.Pow(x, e) }))}
	})
	set("clip", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:clip", args)
		lo := vm.FloatArg("ndarray:clip", 2, args)
		hi := vm.FloatArg("ndarray:clip", 3, args)
		return []vm.Value{wrap(a.unary(func(x float64) float64 { return native.Clamp(x, lo, hi) }))}
	})

	binary := func(name string, op func(x, y float64) float64) {
		set(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			a := selfND("ndarray:"+name, args)
			b := ndArg("ndarray:"+name, native.Arg(args, 2))
			return []vm.Value{wrap(ewise("ndarray:"+name, a, b, op))}
		})
	}
	for name, op := range arithmetic {
		binary(name, op)
	}
	for _, name := range []string{"dot", "matmul"} {
		site := "ndarray:" + name
		set(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{result(matmul(selfND(site, args), ndArg(site, native.Arg(args, 2))))}
		})
	}

	set("map", func(v *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:map", args)
		fn := native.Arg(args, 2)
		if !native.IsFunction(fn) {
			panic(vm.Errorf("ndarray:map: argument must be a function, got %s", vm.TypeName(fn)))
		}
		r := &ndarray{data: make([]float64, len(a.data)), shape: append([]int(nil), a.shape...)}
		for i, x := range a.data {
			res := v.CallValue(fn, []vm.Value{x, int64(i + 1)}, 1)
			if len(res) > 0 {
				f, ok := vm.ToFloat(res[0])
				if !ok {
					panic(vm.Errorf("ndarray:map: function must return a number, got %s", vm.TypeName(res[0])))
				}
				r.data[i] = f
			}
		}
		return []vm.Value{wrap(r)}
	})
	set("to_table", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{selfND("ndarray:to_table", args).toTable()}
	})
	set("tolist", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:tolist", args)
		return []vm.Value{native.Array(a.data)}
	})
	set("show", func(_ *vm.VM, args []vm.Value) []vm.Value {
		fmt.Println(selfND("ndarray:show", args).render())
		return nil
	})

	_, meta := methods.Object()
	meta.Add("__tostring", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{selfND("ndarray:__tostring", args).render()}
	})
	meta.Add("__len", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := selfND("ndarray:__len", args)
		if a.ndim() == 0 {
			return []vm.Value{int64(1)}
		}
		return []vm.Value{int64(a.shape[0])}
	})
	meta.Add("__eq", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a, okA := asND(native.Arg(args, 1))
		b, okB := asND(native.Arg(args, 2))
		return []vm.Value{okA && okB && slices.Equal(a.shape, b.shape) && slices.Equal(a.data, b.data)}
	})
	for event, op := range map[string]struct {
		symbol string
		fn     func(x, y float64) float64
	}{
		"__add": {"+", arithmetic["add"]}, "__sub": {"-", arithmetic["sub"]},
		"__mul": {"*", arithmetic["mul"]}, "__div": {"/", arithmetic["div"]},
		"__mod": {"%", math.Mod}, "__pow": {"^", math.Pow},
	} {
		site := "ndarray:" + op.symbol
		meta.Add(event, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{wrap(ewise(site, ndArg(site, native.Arg(args, 1)), ndArg(site, native.Arg(args, 2)), op.fn))}
		})
	}
	meta.Add("__unm", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{wrap(ndArg("ndarray:__unm", native.Arg(args, 1)).unary(negate))}
	})
	return meta.Table
}

var arithmetic = map[string]func(x, y float64) float64{
	"add": func(x, y float64) float64 { return x + y },
	"sub": func(x, y float64) float64 { return x - y },
	"mul": func(x, y float64) float64 { return x * y },
	"div": func(x, y float64) float64 { return x / y },
}

func negate(x float64) float64 { return -x }

// varf is the population variance, NaN for an empty array.
func varf(xs []float64) float64 { return native.SumSquaredDev(xs) / float64(len(xs)) }

func orNaN(reduce func([]float64) float64) func([]float64) float64 {
	return func(xs []float64) float64 {
		if len(xs) == 0 {
			return math.NaN()
		}
		return reduce(xs)
	}
}

func argExtreme(xs []float64, wantMax bool) int {
	if len(xs) == 0 {
		panic(vm.Errorf("ndarray: arg reduction of an empty array"))
	}
	best := 0
	for i, x := range xs {
		if (wantMax && x > xs[best]) || (!wantMax && x < xs[best]) {
			best = i
		}
	}
	return best
}

func (a *ndarray) flatIndex(site string, idxArgs []vm.Value) int {
	if len(idxArgs) != len(a.shape) {
		panic(vm.Errorf("%s: expected %d indices for a %d-D array, got %d",
			site, len(a.shape), len(a.shape), len(idxArgs)))
	}
	strides := rowStrides(a.shape)
	off := 0
	for i, v := range idxArgs {
		ix, ok := vm.ToInteger(v)
		if !ok {
			panic(vm.Errorf("%s: index %d is not an integer", site, i+1))
		}
		k := int(ix)
		if k < 1 || k > a.shape[i] {
			panic(vm.Errorf("%s: index %d out of range [1, %d] on axis %d", site, k, a.shape[i], i+1))
		}
		off += (k - 1) * strides[i]
	}
	return off
}

func (a *ndarray) toTable() vm.Value {
	if a.ndim() == 0 {
		return a.data[0]
	}
	var build func(shape []int, data []float64) *vm.Table
	build = func(shape []int, data []float64) *vm.Table {
		if len(shape) == 1 {
			return native.Array(data)
		}
		rows := make([]*vm.Table, shape[0])
		stride := len(data) / max(shape[0], 1)
		for i := range rows {
			rows[i] = build(shape[1:], data[i*stride:(i+1)*stride])
		}
		return native.Array(rows)
	}
	return build(a.shape, a.data)
}
