package native

import (
	"math"
	"slices"
)

// Sumf adds with Neumaier's compensation, so small terms survive large ones.
func Sumf(xs []float64) float64 {
	var s, c float64
	for _, x := range xs {
		t := s + x
		if math.Abs(s) >= math.Abs(x) {
			c += (s - t) + x
		} else {
			c += (x - t) + s
		}
		s = t
	}
	if math.IsInf(s, 0) { // the compensation is NaN once an infinity appears
		return s
	}
	return s + c
}

func Productf(xs []float64) float64 {
	p := 1.0
	for _, x := range xs {
		p *= x
	}
	return p
}

func Meanf(xs []float64) float64 {
	return Sumf(xs) / float64(len(xs))
}

// SumSquaredDev is the sum of squared deviations from the mean.
func SumSquaredDev(xs []float64) float64 {
	m := Meanf(xs)
	var ss float64
	for _, x := range xs {
		d := x - m
		ss += d * d
	}
	return ss
}

// Variancef is the sample variance, 0 for fewer than two values.
func Variancef(xs []float64) float64 {
	if len(xs) < 2 {
		return 0
	}
	return SumSquaredDev(xs) / float64(len(xs)-1)
}

func Stddevf(xs []float64) float64 {
	return math.Sqrt(Variancef(xs))
}

func SortedCopy(xs []float64) []float64 {
	s := slices.Clone(xs)
	slices.Sort(s)
	return s
}

// Quantile interpolates linearly in a non-empty sorted slice.
func Quantile(sorted []float64, q float64) float64 {
	pos := q * float64(len(sorted)-1)
	lo, hi := int(math.Floor(pos)), int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	frac := pos - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

// MaxHistogramBins bounds a per-bin allocation whose size comes straight from
// a script: make([]float64, 1e13) is a fatal out-of-memory, not an error.
const MaxHistogramBins = 1 << 20

// Histogram counts xs into equal bins over [lo, hi].
func Histogram(xs []float64, lo, hi float64, bins int) (counts []float64, width float64) {
	width = (hi - lo) / float64(bins)
	counts = make([]float64, bins)
	for _, x := range xs {
		counts[max(0, min(bins-1, int((x-lo)/width)))]++
	}
	return counts, width
}

func Minf(xs []float64) float64 {
	m := xs[0]
	for _, x := range xs[1:] {
		if x < m {
			m = x
		}
	}
	return m
}

func Maxf(xs []float64) float64 {
	m := xs[0]
	for _, x := range xs[1:] {
		if x > m {
			m = x
		}
	}
	return m
}

func ArgMax(xs []float64) int {
	max, idx := xs[0], 0
	for i, x := range xs {
		if x > max {
			max, idx = xs[i], i
		}
	}
	return idx
}

func Softmax(xx []float64) []float64 {
	if len(xx) == 0 {
		return []float64{}
	}

	out := make([]float64, len(xx))
	var sum float64
	m := Maxf(xx)
	for i, x := range xx {
		out[i] = math.Exp(x - m)
		sum += out[i]
	}
	for i := range out {
		out[i] /= sum
	}
	return out
}
