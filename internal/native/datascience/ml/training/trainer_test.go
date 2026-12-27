package training

import (
	"math"
	"runtime"
	"testing"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native/datascience/ml"
)

func xor() Examples {
	return Examples{
		{[]float64{0, 0}, []float64{0}}, {[]float64{0, 1}, []float64{1}},
		{[]float64{1, 0}, []float64{1}}, {[]float64{1, 1}, []float64{0}},
	}
}

// A batch gives the same gradients however many workers share it.
func TestParallelismDoesNotChangeTraining(t *testing.T) {
	config := func() *ml.Config {
		return &ml.Config{Inputs: 2, Layout: []int{3, 1}, Mode: ml.ModeBinary, Bias: true}
	}
	one := ml.NewNeural(config())
	four := ml.NewNeural(config())
	four.ApplyWeights(one.Weights())
	NewBatchTrainer(NewSGD(0.5, 0.1, 0, false), 0, 4, 1).Train(one, xor(), nil, 50)
	NewBatchTrainer(NewSGD(0.5, 0.1, 0, false), 0, 4, 4).Train(four, xor(), nil, 50)
	for _, e := range xor() {
		if a, b := one.Predict(e.Input)[0], four.Predict(e.Input)[0]; math.Abs(a-b) > 1e-9 {
			t.Errorf("predict(%v) = %v with one worker, %v with four", e.Input, a, b)
		}
	}
}

func TestTrainersLearnXor(t *testing.T) {
	for name, trainer := range map[string]*Trainer{
		"online": NewTrainer(NewAdam(0.05, 0, 0, 0), 0),
		"batch":  NewBatchTrainer(NewAdam(0.05, 0, 0, 0), 0, 4, 2),
	} {
		learned := false
		for attempt := 0; attempt < 5 && !learned; attempt++ { // random weights can start badly
			n := ml.NewNeural(&ml.Config{Inputs: 2, Layout: []int{8, 1}, Activation: ml.ActivationTanh, Mode: ml.ModeBinary, Bias: true})
			trainer.Train(n, xor(), nil, 1000)
			learned = true
			for _, e := range xor() {
				learned = learned && math.Abs(n.Predict(e.Input)[0]-e.Response[0]) < 0.3
			}
		}
		if !learned {
			t.Errorf("%s trainer did not learn xor", name)
		}
	}
}

// Each train call used to leave its workers waiting for ever, and a large
// parallelism built that many networks.
func TestTrainingLeavesNoGoroutines(t *testing.T) {
	before := runtime.NumGoroutine()
	for range 5 {
		n := ml.NewNeural(&ml.Config{Inputs: 2, Layout: []int{2, 1}})
		NewBatchTrainer(NewSGD(0, 0, 0, false), 0, 4, 1<<40).Train(n, xor(), nil, 2)
	}
	for i := 0; i < 100 && runtime.NumGoroutine() > before; i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before {
		t.Errorf("%d goroutines before training, %d after", before, after)
	}
}

func TestCrossEntropyIsPositiveAndFinite(t *testing.T) {
	loss := ml.CrossEntropy{}.F([][]float64{{1, 0}, {0.5, 0.5}}, [][]float64{{1, 0}, {1, 0}})
	if want := math.Ln2 / 2; math.Abs(loss-want) > 1e-9 {
		t.Errorf("cross entropy = %v, want %v", loss, want)
	}
}
