package ndarray

import (
	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterNDArrayPreload(v *vm.VM) {
	native.Preload(v, "ndarray", newModule)
}

type ndarray struct {
	data  []float64
	shape []int
}

const maxNDElems = 1 << 26

func newND(shape []int) *ndarray {
	n, cells := 1, 1 // cells counts an empty axis as 1, bounding the others too
	for _, d := range shape {
		if d < 0 {
			panic(vm.Errorf("ndarray: negative dimension %d", d))
		}
		if cells > maxNDElems/max(d, 1) {
			panic(vm.Errorf("ndarray: shape exceeds %d elements", maxNDElems))
		}
		n *= d
		cells *= max(d, 1)
	}
	return &ndarray{data: make([]float64, n), shape: append([]int(nil), shape...)}
}

// vector wraps data as a one-dimensional array.
func vector(data []float64) *ndarray { return &ndarray{data: data, shape: []int{len(data)}} }

func scalarND(x float64) *ndarray { return &ndarray{data: []float64{x}, shape: []int{}} }

func (a *ndarray) ndim() int { return len(a.shape) }
func (a *ndarray) size() int { return len(a.data) }
