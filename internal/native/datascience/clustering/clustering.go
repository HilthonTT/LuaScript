package clustering

import (
	"math/rand"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterClusteringPreload(v *vm.VM) {
	native.Preload(v, "clustering", func() *vm.Table {
		mod := native.NewMethods("clustering.")
		mod.Set("VERSION", "0.1.0")
		mod.Add("kmeans", clKmeans)
		mod.Add("dbscan", clDBSCAN)
		mod.Add("hierarchical", clHierarchical)
		mod.Add("meanshift", clMeanShift)
		return mod.Table
	})
}

func clKmeans(_ *vm.VM, args []vm.Value) []vm.Value {
	data := tableToPoints("clustering.kmeans", vm.TableArg("clustering.kmeans", 1, args))
	k := int(vm.IntArg("clustering.kmeans", 2, args))
	opts := optTable(args)
	if k < 1 || k > len(data) {
		panic(vm.Errorf("clustering.kmeans: k must be between 1 and #data (%d), got %d", len(data), k))
	}

	delta := native.FloatOption(opts, "delta", 0.001)
	maxIter := int(native.IntOption(opts, "maxIter", 100))
	seed := native.IntOption(opts, "seed", 1)
	rng := rand.New(rand.NewSource(seed))

	res := KMeans(data, k, maxIter, delta, rng)

	out := vm.NewTable(0, 3)
	out.Set("centroids", pointsToTable(res.Centers))
	out.Set("assignments", labelsToTable(res.Assignments, true))
	out.Set("iterations", int64(res.Iterations))
	return []vm.Value{out}
}

func clDBSCAN(_ *vm.VM, args []vm.Value) []vm.Value {
	data := tableToPoints("clustering.dbscan", vm.TableArg("clustering.dbscan", 1, args))
	eps := vm.FloatArg("clustering.dbscan", 2, args)
	minPts := int(vm.IntArg("clustering.dbscan", 3, args))
	if eps <= 0 {
		panic(vm.Errorf("clustering.dbscan: eps must be positive"))
	}

	labels := DBSCAN(data, eps, minPts)
	return []vm.Value{labelsToTable(labels, false)}
}

func clHierarchical(_ *vm.VM, args []vm.Value) []vm.Value {
	data := tableToPoints("clustering.hierarchical", vm.TableArg("clustering.hierarchical", 1, args))
	k := int(vm.IntArg("clustering.hierarchical", 2, args))
	opts := optTable(args)
	if k < 1 || k > len(data) {
		panic(vm.Errorf("clustering.hierarchical: k must be between 1 and #data (%d), got %d", len(data), k))
	}

	native.CheckPairwise("clustering.hierarchical", len(data))
	linkage := ParseLinkage(native.StringOption(opts, "linkage", "average"))
	labels := Hierarchical(data, k, linkage)
	return []vm.Value{labelsToTable(labels, false)}
}

func clMeanShift(_ *vm.VM, args []vm.Value) []vm.Value {
	data := tableToPoints("clustering.meanshift", vm.TableArg("clustering.meanshift", 1, args))
	bandwidth := vm.FloatArg("clustering.meanshift", 2, args)
	opts := optTable(args)
	if bandwidth <= 0 {
		panic(vm.Errorf("clustering.meanshift: bandwidth must be positive"))
	}

	maxIter := int(native.IntOption(opts, "maxIter", 100))
	res := MeanShift(data, bandwidth, maxIter)

	out := vm.NewTable(0, 3)
	out.Set("centroids", pointsToTable(res.Centers))
	out.Set("assignments", labelsToTable(res.Assignments, false))
	out.Set("iterations", int64(res.Iterations))
	return []vm.Value{out}
}

func tableToPoints(name string, t *vm.Table) []Point {
	n := int(t.Len())
	if n == 0 {
		panic(vm.Errorf("%s: data must be a non-empty array of points", name))
	}
	pts := make([]Point, 0, n)
	for i := 1; i <= n; i++ {
		row, ok := t.Get(int64(i)).(*vm.Table)
		if !ok {
			panic(vm.Errorf("%s: data[%d] must be an array of numbers", name, i))
		}
		m := int(row.Len())
		if m == 0 {
			panic(vm.Errorf("%s: data[%d] must have at least one dimension", name, i))
		}
		entry := make([]float64, m)
		for j := 1; j <= m; j++ {
			f, ok := vm.ToFloat(row.Get(int64(j)))
			if !ok {
				panic(vm.Errorf("%s: data[%d][%d] must be a number", name, i, j))
			}
			entry[j-1] = f
		}
		pts = append(pts, Point{Entry: entry})
	}
	requireUniformDims(name, pts)
	return pts
}

func requireUniformDims(name string, pts []Point) {
	dims := len(pts[0].Entry)
	for i := range pts {
		if len(pts[i].Entry) != dims {
			panic(vm.Errorf("%s: all points must share the same dimensionality (data[1] has %d, data[%d] has %d)",
				name, dims, i+1, len(pts[i].Entry)))
		}
	}
}

func pointsToTable(pts []Point) *vm.Table {
	rows := make([]*vm.Table, len(pts))
	for i, p := range pts {
		rows[i] = native.Array(p.Entry)
	}
	return native.Array(rows)
}

func labelsToTable(labels []int, bump bool) *vm.Table {
	out := vm.NewTable(len(labels), 0)
	for i, l := range labels {
		if bump {
			l++
		}
		out.Set(int64(i+1), int64(l))
	}
	return out
}

func optTable(args []vm.Value) *vm.Table {
	t, _ := native.Arg(args, 3).(*vm.Table)
	return t
}
