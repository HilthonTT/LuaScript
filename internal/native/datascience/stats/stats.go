package stats

import (
	"math"
	"sort"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterStatsPreload(v *vm.VM) {
	native.Preload(v, "stats", newStats)
}

func newStats() *vm.Table {
	methods := native.NewMethods("stats:")

	// sample reads a non-empty array of numbers.
	sample := func(site string, n int, args []vm.Value) []float64 {
		xs := native.Floats(site, vm.TableArg(site, n, args))
		if len(xs) == 0 {
			panic(vm.Errorf("%s: expected a non-empty array of numbers", site))
		}
		return xs
	}

	reducer := func(name string, fn func([]float64) float64) {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{fn(sample("stats."+name, 1, args))}
		})
	}

	mapper := func(name string, fn func([]float64) []float64) {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return []vm.Value{native.Array(fn(sample("stats."+name, 1, args)))}
		})
	}

	pair := func(name string, fn func(a, b []float64) float64) {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			a := sample("stats."+name, 1, args)
			b := native.Floats("stats."+name, vm.TableArg("stats."+name, 2, args))
			if len(a) != len(b) {
				panic(vm.Errorf("stats.%s: arrays must be the same length (%d vs %d)", name, len(a), len(b)))
			}
			return []vm.Value{fn(a, b)}
		})
	}

	reducer("sum", native.Sumf)
	reducer("product", native.Productf)
	reducer("mean", native.Meanf)
	reducer("median", median)
	reducer("mode", mode)
	reducer("min", native.Minf)
	reducer("max", native.Maxf)
	reducer("range", rangeOf)
	reducer("variance", native.Variancef)
	reducer("pvariance", pvariance)
	reducer("stddev", native.Stddevf)
	reducer("pstddev", pstddev)
	reducer("sem", sem)
	reducer("iqr", iqr)
	reducer("skewness", skewness)
	reducer("kurtosis", kurtosis)
	reducer("geomean", geomean)
	reducer("harmonic_mean", harmonicMean)

	mapper("zscore", zscore)
	mapper("normalize", normalize)
	mapper("standardize", zscore)
	mapper("cumsum", cumsum)

	pair("covariance", covariance)
	pair("correlation", correlation)
	pair("spearman", spearman)
	pair("weighted_mean", weightedMean)

	methods.Add("histogram", func(_ *vm.VM, args []vm.Value) []vm.Value {
		xs := sample("stats.histogram", 1, args)
		bins := int(vm.OptInt("stats.histogram", 2, args, 10))
		if bins < 1 || bins > native.MaxHistogramBins {
			panic(vm.Errorf("stats.histogram: bins must be between 1 and %d, got %d", native.MaxHistogramBins, bins))
		}
		lo, hi := native.Minf(xs), native.Maxf(xs)
		if lo == hi {
			lo, hi = lo-0.5, hi+0.5
		}
		counts, width := native.Histogram(xs, lo, hi, bins)
		edges := make([]float64, bins+1)
		for i := range edges {
			edges[i] = lo + float64(i)*width
		}
		out := vm.NewTable(0, 2)
		out.Set("counts", native.Array(counts))
		out.Set("edges", native.Array(edges))
		return []vm.Value{out}
	})

	methods.Add("normal_pdf", func(_ *vm.VM, args []vm.Value) []vm.Value {
		x := vm.FloatArg("stats.normal_pdf", 1, args)
		mu := optFloat(args, 2, 0)
		sigma := optFloat(args, 3, 1)
		requirePositiveSigma("stats.normal_pdf", sigma)
		z := (x - mu) / sigma
		return []vm.Value{math.Exp(-0.5*z*z) / (sigma * math.Sqrt(2*math.Pi))}
	})
	methods.Add("normal_cdf", func(_ *vm.VM, args []vm.Value) []vm.Value {
		x := vm.FloatArg("stats.normal_cdf", 1, args)
		mu := optFloat(args, 2, 0)
		sigma := optFloat(args, 3, 1)
		requirePositiveSigma("stats.normal_cdf", sigma)
		return []vm.Value{0.5 * math.Erfc(-(x-mu)/(sigma*math.Sqrt2))}
	})

	methods.Add("t_test_1sample", func(_ *vm.VM, args []vm.Value) []vm.Value {
		xs := native.Floats("stats.t_test_1sample", vm.TableArg("stats.t_test_1sample", 1, args))
		if len(xs) < 2 {
			panic(vm.Errorf("stats.t_test_1sample: need at least 2 values, got %d", len(xs)))
		}
		mu := optFloat(args, 2, 0)
		se := sem(xs)
		if se == 0 {
			panic(vm.Errorf("stats.t_test_1sample: sample has zero variance"))
		}
		tStat := (native.Meanf(xs) - mu) / se
		df := float64(len(xs) - 1)
		return []vm.Value{tTestResult(tStat, df)}
	})

	methods.Add("t_test_2sample", func(_ *vm.VM, args []vm.Value) []vm.Value {
		a := native.Floats("stats.t_test_2sample", vm.TableArg("stats.t_test_2sample", 1, args))
		b := native.Floats("stats.t_test_2sample", vm.TableArg("stats.t_test_2sample", 2, args))
		if len(a) < 2 || len(b) < 2 {
			panic(vm.Errorf("stats.t_test_2sample: each sample needs at least 2 values (got %d and %d)", len(a), len(b)))
		}
		va, vb := native.Variancef(a)/float64(len(a)), native.Variancef(b)/float64(len(b))
		if va+vb == 0 {
			panic(vm.Errorf("stats.t_test_2sample: both samples have zero variance"))
		}
		tStat := (native.Meanf(a) - native.Meanf(b)) / math.Sqrt(va+vb)
		df := (va + vb) * (va + vb) /
			(va*va/float64(len(a)-1) + vb*vb/float64(len(b)-1))
		return []vm.Value{tTestResult(tStat, df)}
	})

	methods.Add("quantile", func(_ *vm.VM, args []vm.Value) []vm.Value {
		xs := sample("stats.quantile", 1, args)
		q := vm.FloatArg("stats.quantile", 2, args)
		if !(q >= 0 && q <= 1) {
			panic(vm.Errorf("stats.quantile: q must be in [0, 1], got %g", q))
		}
		return []vm.Value{native.Quantile(native.SortedCopy(xs), q)}
	})

	methods.Add("percentile", func(_ *vm.VM, args []vm.Value) []vm.Value {
		xs := sample("stats.percentile", 1, args)
		p := vm.FloatArg("stats.percentile", 2, args)
		if !(p >= 0 && p <= 100) {
			panic(vm.Errorf("stats.percentile: p must be in [0, 100], got %g", p))
		}
		return []vm.Value{native.Quantile(native.SortedCopy(xs), p/100)}
	})

	methods.Add("describe", func(_ *vm.VM, args []vm.Value) []vm.Value {
		xs := sample("stats.describe", 1, args)
		s := native.SortedCopy(xs)
		out := vm.NewTable(0, 8)
		out.Set("count", int64(len(xs)))
		out.Set("mean", native.Meanf(xs))
		out.Set("std", native.Stddevf(xs))
		out.Set("min", s[0])
		out.Set("q1", native.Quantile(s, 0.25))
		out.Set("median", native.Quantile(s, 0.5))
		out.Set("q3", native.Quantile(s, 0.75))
		out.Set("max", s[len(s)-1])
		return []vm.Value{out}
	})

	return methods.Module("0.1.0").Table
}

func median(xs []float64) float64 {
	return native.Quantile(native.SortedCopy(xs), 0.5)
}

func mode(xs []float64) float64 {
	counts := make(map[float64]int, len(xs))
	for _, x := range xs {
		counts[x]++
	}
	best, bestCount := xs[0], 0
	for v, c := range counts {
		if c > bestCount || (c == bestCount && v < best) {
			best, bestCount = v, c
		}
	}
	return best
}

func rangeOf(xs []float64) float64 {
	return native.Maxf(xs) - native.Minf(xs)
}

func pvariance(xs []float64) float64 {
	return native.SumSquaredDev(xs) / float64(len(xs))
}

func pstddev(xs []float64) float64 { return math.Sqrt(pvariance(xs)) }

func sem(xs []float64) float64 {
	return native.Stddevf(xs) / math.Sqrt(float64(len(xs)))
}

func iqr(xs []float64) float64 {
	s := native.SortedCopy(xs)
	return native.Quantile(s, 0.75) - native.Quantile(s, 0.25)
}

func skewness(xs []float64) float64 {
	n := float64(len(xs))
	if n < 3 {
		return 0
	}
	m, sd := native.Meanf(xs), pstddev(xs)
	if sd == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		d := (x - m) / sd
		s += d * d * d
	}
	return (n / ((n - 1) * (n - 2))) * s
}

func kurtosis(xs []float64) float64 {
	n := float64(len(xs))
	if n < 4 {
		return 0
	}
	m, sd := native.Meanf(xs), pstddev(xs)
	if sd == 0 {
		return 0
	}
	var s float64
	for _, x := range xs {
		d := (x - m) / sd
		s += d * d * d * d
	}
	a := (n * (n + 1)) / ((n - 1) * (n - 2) * (n - 3))
	b := (3 * (n - 1) * (n - 1)) / ((n - 2) * (n - 3))
	return a*s - b
}

func geomean(xs []float64) float64 {
	var s float64
	for _, x := range xs {
		if x <= 0 {
			panic(vm.Errorf("stats.geomean: all values must be positive (found %g)", x))
		}
		s += math.Log(x)
	}
	return math.Exp(s / float64(len(xs)))
}

func harmonicMean(xs []float64) float64 {
	var s float64
	for _, x := range xs {
		if x <= 0 {
			panic(vm.Errorf("stats.harmonic_mean: all values must be positive (found %g)", x))
		}
		s += 1 / x
	}
	return float64(len(xs)) / s
}

func zscore(xs []float64) []float64 {
	m, sd := native.Meanf(xs), native.Stddevf(xs)
	out := make([]float64, len(xs))
	if sd == 0 {
		return out
	}
	for i, x := range xs {
		out[i] = (x - m) / sd
	}
	return out
}

func normalize(xs []float64) []float64 {
	lo, hi := native.Minf(xs), native.Maxf(xs)
	out := make([]float64, len(xs))
	if hi == lo {
		return out
	}
	for i, x := range xs {
		out[i] = (x - lo) / (hi - lo)
	}
	return out
}

func cumsum(xs []float64) []float64 {
	out := make([]float64, len(xs))
	var run float64
	for i, x := range xs {
		run += x
		out[i] = run
	}
	return out
}

func weightedMean(xs, ws []float64) float64 {
	products := make([]float64, len(xs))
	for i := range xs {
		products[i] = xs[i] * ws[i]
	}
	total := native.Sumf(ws)
	if total == 0 {
		panic(vm.Errorf("stats.weighted_mean: weights sum to zero"))
	}
	return native.Sumf(products) / total
}

func covariance(a, b []float64) float64 {
	if len(a) < 2 {
		return 0
	}
	ma, mb := native.Meanf(a), native.Meanf(b)
	var s float64
	for i := range a {
		s += (a[i] - ma) * (b[i] - mb)
	}
	return s / float64(len(a)-1)
}

func correlation(a, b []float64) float64 {
	sda, sdb := native.Stddevf(a), native.Stddevf(b)
	if sda == 0 || sdb == 0 {
		return 0
	}
	return covariance(a, b) / (sda * sdb)
}

func optFloat(args []vm.Value, n int, dflt float64) float64 {
	if n > len(args) || args[n-1] == nil {
		return dflt
	}
	f, ok := vm.ToFloat(args[n-1])
	if !ok {
		return dflt
	}
	return f
}

func requirePositiveSigma(site string, sigma float64) {
	if sigma <= 0 {
		panic(vm.Errorf("%s: sigma must be > 0, got %g", site, sigma))
	}
}

func spearman(a, b []float64) float64 {
	return correlation(ranks(a), ranks(b))
}

func ranks(xs []float64) []float64 {
	idx := make([]int, len(xs))
	for i := range idx {
		idx[i] = i
	}
	sort.SliceStable(idx, func(i, j int) bool { return xs[idx[i]] < xs[idx[j]] })

	out := make([]float64, len(xs))
	for i := 0; i < len(idx); {
		j := i
		for j+1 < len(idx) && xs[idx[j+1]] == xs[idx[i]] {
			j++
		}
		avg := float64(i+1+j+1) / 2
		for k := i; k <= j; k++ {
			out[idx[k]] = avg
		}
		i = j + 1
	}
	return out
}

func tTestResult(tStat, df float64) *vm.Table {
	out := vm.NewTable(0, 3)
	out.Set("t", tStat)
	out.Set("df", df)
	out.Set("p", twoTailedP(tStat, df))
	return out
}

func twoTailedP(tStat, df float64) float64 {
	if df <= 0 || math.IsNaN(tStat) {
		return math.NaN()
	}
	return incompleteBeta(df/(df+tStat*tStat), df/2, 0.5)
}

func incompleteBeta(x, a, b float64) float64 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	front := math.Exp(lnBeta(a, b, x))
	if x < (a+1)/(a+b+2) {
		return front * betaCF(x, a, b) / a
	}
	return 1 - math.Exp(lnBeta(b, a, 1-x))*betaCF(1-x, b, a)/b
}

func lnBeta(a, b, x float64) float64 {
	lgA, _ := math.Lgamma(a)
	lgB, _ := math.Lgamma(b)
	lgAB, _ := math.Lgamma(a + b)
	return lgAB - lgA - lgB + a*math.Log(x) + b*math.Log(1-x)
}

func betaCF(x, a, b float64) float64 {
	const (
		maxIter = 200
		epsilon = 3e-14
		tiny    = 1e-300
	)
	qab, qap, qam := a+b, a+1, a-1
	c := 1.0
	d := 1 - qab*x/qap
	if math.Abs(d) < tiny {
		d = tiny
	}
	d = 1 / d
	h := d
	for m := 1; m <= maxIter; m++ {
		fm := float64(m)
		m2 := 2 * fm
		aa := fm * (b - fm) * x / ((qam + m2) * (a + m2))
		d = 1 + aa*d
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = 1 + aa/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		h *= d * c
		aa = -(a + fm) * (qab + fm) * x / ((a + m2) * (qap + m2))
		d = 1 + aa*d
		if math.Abs(d) < tiny {
			d = tiny
		}
		c = 1 + aa/c
		if math.Abs(c) < tiny {
			c = tiny
		}
		d = 1 / d
		del := d * c
		h *= del
		if math.Abs(del-1) < epsilon {
			break
		}
	}
	return h
}
