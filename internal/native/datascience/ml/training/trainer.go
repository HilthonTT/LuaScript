package training

import (
	"runtime"
	"sync"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native/datascience/ml"
)

// Trainer runs backpropagation over batches of examples, spreading each batch
// over up to parallelism copies of the network.
type Trainer struct {
	solver      Solver
	printer     *StatsPrinter
	verbosity   int
	batchSize   int
	parallelism int
}

// NewTrainer updates the weights after every example.
func NewTrainer(solver Solver, verbosity int) *Trainer {
	return NewBatchTrainer(solver, verbosity, 1, 1)
}

func NewBatchTrainer(solver Solver, verbosity, batchSize, parallelism int) *Trainer {
	return &Trainer{solver, NewStatsPrinter(), verbosity, max(batchSize, 1), max(parallelism, 1)}
}

func (t *Trainer) Train(n *ml.Neural, examples, validation Examples, iterations int) {
	// More workers than examples in a batch, or than CPUs, would only cost a
	// copy of the network each.
	workers := make([]*worker, max(1, min(t.parallelism, t.batchSize, len(examples), runtime.GOMAXPROCS(0))))
	workers[0] = newWorker(n)
	for i := range workers[1:] {
		workers[i+1] = newWorker(ml.NewNeural(n.Config))
	}

	t.printer.Init(n)
	t.solver.Init(n.NumWeights())

	ts := time.Now()
	for it := 1; it <= iterations; it++ {
		examples.Shuffle()
		for start := 0; start < len(examples); start += min(t.batchSize, len(examples)-start) {
			t.batch(workers, examples[start:start+min(t.batchSize, len(examples)-start)], it)
		}
		if t.verbosity > 0 && it%t.verbosity == 0 && len(validation) > 0 {
			t.printer.PrintProgress(n, validation, time.Since(ts), it)
		}
	}
}

// batch lets every worker sum the gradients of its share of the examples, then
// updates the first worker's network, the one being trained.
func (t *Trainer) batch(workers []*worker, batch Examples, it int) {
	var wg sync.WaitGroup
	if len(workers) > 1 {
		weights := workers[0].net.Weights()
		for i, w := range workers[1:] {
			wg.Go(func() {
				w.net.ApplyWeights(weights)
				w.learn(batch, i+1, len(workers))
			})
		}
	}
	workers[0].learn(batch, 0, len(workers))
	wg.Wait()

	idx := 0
	for i, l := range workers[0].net.Layers {
		for j, neuron := range l.Neurons {
			for k, s := range neuron.In {
				gradient := 0.0
				for _, w := range workers {
					gradient += w.gradients[i][j][k]
					w.gradients[i][j][k] = 0
				}
				s.Weight += t.solver.Update(s.Weight, gradient, it, idx)
				idx++
			}
		}
	}
}

type worker struct {
	net       *ml.Neural
	loss      ml.Loss
	deltas    [][]float64
	gradients [][][]float64 // by layer, neuron and input
}

func newWorker(net *ml.Neural) *worker {
	w := &worker{net: net, loss: ml.GetLoss(net.Config.Loss)}
	for _, l := range net.Layers {
		gradients := make([][]float64, len(l.Neurons))
		for j, neuron := range l.Neurons {
			gradients[j] = make([]float64, len(neuron.In))
		}
		w.gradients = append(w.gradients, gradients)
		w.deltas = append(w.deltas, make([]float64, len(l.Neurons)))
	}
	return w
}

// learn adds the gradients of every stride-th example from start on.
func (w *worker) learn(batch Examples, start, stride int) {
	last := len(w.net.Layers) - 1
	for e := start; e < len(batch); e += stride {
		w.net.Forward(batch[e].Input)
		for i := last; i >= 0; i-- {
			for j, neuron := range w.net.Layers[i].Neurons {
				slope := neuron.DActivate(neuron.Value)
				var delta float64
				if i == last {
					delta = w.loss.Df(neuron.Value, batch[e].Response[j], slope)
				} else {
					for k, s := range neuron.Out {
						delta += s.Weight * w.deltas[i+1][k]
					}
					delta *= slope
				}
				w.deltas[i][j] = delta
				for k, s := range neuron.In {
					w.gradients[i][j][k] += delta * s.In
				}
			}
		}
	}
}
