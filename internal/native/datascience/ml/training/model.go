package training

import "math/rand/v2"

type Example struct {
	Input    []float64
	Response []float64
}

type Examples []Example

func (e Examples) Shuffle() {
	for i := range e {
		j := rand.IntN(i + 1)
		e[i], e[j] = e[j], e[i]
	}
}
