package vm

const (
	internIntMin = -256
	internIntMax = 8191
)

var internedInts [internIntMax - internIntMin + 1]Value

func init() {
	for i := range internedInts {
		internedInts[i] = int64(internIntMin + i)
	}
}

func internInt(n int64) Value {
	if n >= internIntMin && n <= internIntMax {
		return internedInts[n-internIntMin]
	}
	return n
}
