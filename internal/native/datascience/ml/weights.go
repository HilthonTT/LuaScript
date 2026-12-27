package ml

import "math/rand/v2"

type WeightInitializer func() float64

func NewUniform(stdDev, mean float64) WeightInitializer {
	return func() float64 { return (rand.Float64()-0.5)*stdDev + mean }
}

func NewNormal(stdDev, mean float64) WeightInitializer {
	return func() float64 { return rand.NormFloat64()*stdDev + mean }
}
