package luaml

import (
	"os"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/native/datascience/ml"
	"github.com/hilthontt/luascript/v3/internal/native/datascience/ml/training"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterMLPreload(v *vm.VM) {
	native.Preload(v, "ml", newModule)
}

func newModule() *vm.Table {
	m := native.NewMethods("ml.")
	m.Set("VERSION", "0.1.0")

	load := func(site string, blob []byte) []vm.Value {
		n, err := ml.Unmarshal(blob)
		native.Must(site, err)
		return []vm.Value{wrapNet(n)}
	}
	m.Add("new", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{wrapNet(ml.NewNeural(parseConfig("ml.new", vm.TableArg("ml.new", 1, args))))}
	})
	m.Add("load", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return load("ml.load", []byte(vm.StringArg("ml.load", 1, args)))
	})
	m.Add("load_file", func(_ *vm.VM, args []vm.Value) []vm.Value {
		blob, err := os.ReadFile(vm.StringArg("ml.load_file", 1, args))
		native.Must("ml.load_file", err)
		return load("ml.load_file", blob)
	})
	return m.Table
}

func wrapNet(n *ml.Neural) *vm.Table {
	methods := native.NewMethods("ml.net:")
	marshal := func(site string) []byte {
		b, err := n.Marshal()
		native.Must(site, err)
		return b
	}

	methods.Add("predict", func(_ *vm.VM, args []vm.Value) []vm.Value {
		input := floatArray("net:predict", vm.TableArg("net:predict", 2, args))
		if len(input) != n.Config.Inputs {
			panic(vm.Errorf("net:predict: expected %d inputs, got %d", n.Config.Inputs, len(input)))
		}
		return []vm.Value{native.Array(n.Predict(input))}
	})
	methods.Add("train", func(_ *vm.VM, args []vm.Value) []vm.Value {
		trainNet(n, vm.TableArg("net:train", 2, args))
		return []vm.Value{args[0]}
	})
	methods.Add("num_weights", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{int64(n.NumWeights())} })
	methods.Add("weights", func(*vm.VM, []vm.Value) []vm.Value {
		var layers []*vm.Table
		for _, layer := range n.Weights() {
			var neurons []*vm.Table
			for _, inputs := range layer {
				neurons = append(neurons, native.Array(inputs))
			}
			layers = append(layers, native.Array(neurons))
		}
		return []vm.Value{native.Array(layers)}
	})
	methods.Add("marshal", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{string(marshal("net:marshal"))} })
	methods.Add("save", func(_ *vm.VM, args []vm.Value) []vm.Value {
		native.Must("net:save", os.WriteFile(vm.StringArg("net:save", 2, args), marshal("net:save"), 0o644))
		return nil
	})

	t, mt := methods.Object()
	mt.Add("__tostring", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{n.String()} })
	return t.Table
}

func trainNet(n *ml.Neural, opts *vm.Table) {
	iterations := int(intField("net:train", opts, "iterations", 1000))
	verbosity := int(intField("net:train", opts, "verbosity", 0))

	dataT, ok := tableField(opts, "data")
	if !ok {
		panic(vm.Errorf("net:train: option 'data' (array of {input=..., response=...}) is required"))
	}
	data := parseExamples("net:train.data", dataT)

	var validation training.Examples
	if vt, ok := tableField(opts, "validation"); ok {
		validation = parseExamples("net:train.validation", vt)
	}

	inSize := n.Config.Inputs
	outSize := n.Config.Layout[len(n.Config.Layout)-1]
	checkShapes := func(site string, ex training.Examples) {
		for i, e := range ex {
			if len(e.Input) != inSize {
				panic(vm.Errorf("%s: example %d input has %d values, network expects %d",
					site, i+1, len(e.Input), inSize))
			}
			if len(e.Response) != outSize {
				panic(vm.Errorf("%s: example %d response has %d values, network expects %d",
					site, i+1, len(e.Response), outSize))
			}
		}
	}
	checkShapes("net:train.data", data)
	checkShapes("net:train.validation", validation)

	solver := parseSolver(opts.Get("solver"))

	trainer := training.NewTrainer(solver, verbosity)
	if bt, ok := tableField(opts, "batch"); ok {
		size := int(intField("net:train.batch", bt, "size", 16))
		parallelism := int(intField("net:train.batch", bt, "parallelism", 1))
		if size < 1 {
			panic(vm.Errorf("net:train.batch: 'size' must be a positive integer, got %d", size))
		}
		if parallelism < 1 {
			panic(vm.Errorf("net:train.batch: 'parallelism' must be a positive integer, got %d", parallelism))
		}
		trainer = training.NewBatchTrainer(solver, verbosity, size, parallelism)
	}

	trainer.Train(n, data, validation, iterations)
}

func parseConfig(site string, t *vm.Table) *ml.Config {
	inputs := int(intField(site, t, "inputs", 0))
	if inputs <= 0 {
		panic(vm.Errorf("%s: 'inputs' must be a positive integer", site))
	}

	layoutT, ok := tableField(t, "layout")
	if !ok {
		panic(vm.Errorf("%s: 'layout' (array of layer sizes) is required", site))
	}
	layout := intArray(site+".layout", layoutT)
	if len(layout) == 0 {
		panic(vm.Errorf("%s: 'layout' must list at least one layer", site))
	}

	c := &ml.Config{
		Inputs:     inputs,
		Layout:     layout,
		Activation: activationFromString(site, stringField(t, "activation", "sigmoid")),
		Mode:       modeFromString(site, stringField(t, "mode", "default")),
		Bias:       boolField(t, "bias", false),
	}
	if l := stringField(t, "loss", ""); l != "" {
		c.Loss = lossFromString(site, l)
	}
	if wt, ok := tableField(t, "weight"); ok {
		c.Weight = weightFromTable(site, wt)
	}
	if err := c.Validate(); err != nil {
		panic(vm.Errorf("%s: %s", site, err.Error()))
	}
	return c
}

func parseSolver(v vm.Value) training.Solver {
	if v == nil {
		return training.NewAdam(0, 0, 0, 0)
	}
	t, ok := v.(*vm.Table)
	if !ok {
		panic(vm.Errorf("net:train: 'solver' must be a table, got %s", vm.TypeName(v)))
	}
	switch kind := stringField(t, "kind", "adam"); kind {
	case "adam":
		return training.NewAdam(
			floatField(t, "lr", 0),
			floatField(t, "beta", 0),
			floatField(t, "beta2", 0),
			floatField(t, "epsilon", 0),
		)
	case "sgd":
		return training.NewSGD(
			floatField(t, "lr", 0),
			floatField(t, "momentum", 0),
			floatField(t, "decay", 0),
			boolField(t, "nesterov", false),
		)
	default:
		panic(vm.Errorf("net:train: unknown solver kind %q (use \"adam\" or \"sgd\")", kind))
	}
}

func weightFromTable(site string, t *vm.Table) ml.WeightInitializer {
	stddev := floatField(t, "stddev", 1.0)
	mean := floatField(t, "mean", 0.0)
	switch kind := stringField(t, "kind", "uniform"); kind {
	case "uniform":
		return ml.NewUniform(stddev, mean)
	case "normal":
		return ml.NewNormal(stddev, mean)
	default:
		panic(vm.Errorf("%s: unknown weight kind %q (use \"uniform\" or \"normal\")", site, kind))
	}
}

func activationFromString(site, s string) ml.ActivationType {
	switch s {
	case "sigmoid":
		return ml.ActivationSigmoid
	case "tanh":
		return ml.ActivationTanh
	case "relu":
		return ml.ActivationReLU
	case "linear":
		return ml.ActivationLinear
	case "softmax":
		return ml.ActivationSoftmax
	default:
		panic(vm.Errorf("%s: unknown activation %q (sigmoid|tanh|relu|linear|softmax)", site, s))
	}
}

func modeFromString(site, s string) ml.Mode {
	switch s {
	case "default":
		return ml.ModeDefault
	case "multiclass":
		return ml.ModeMultiClass
	case "regression":
		return ml.ModeRegression
	case "binary":
		return ml.ModeBinary
	case "multilabel":
		return ml.ModeMultiLabel
	default:
		panic(vm.Errorf("%s: unknown mode %q (default|multiclass|regression|binary|multilabel)", site, s))
	}
}

func lossFromString(site, s string) ml.LossType {
	switch s {
	case "crossentropy", "cross_entropy":
		return ml.LossCrossEntropy
	case "binary_crossentropy", "binary_cross_entropy":
		return ml.LossBinaryCrossEntropy
	case "mse", "mean_squared":
		return ml.LossMeanSquared
	default:
		panic(vm.Errorf("%s: unknown loss %q (crossentropy|binary_crossentropy|mse)", site, s))
	}
}

func parseExamples(site string, t *vm.Table) training.Examples {
	n := int(t.Len())
	ex := make(training.Examples, n)
	for i := 1; i <= n; i++ {
		row, ok := t.Get(int64(i)).(*vm.Table)
		if !ok {
			panic(vm.Errorf("%s: example %d must be a table {input=..., response=...}", site, i))
		}
		in, ok := row.Get("input").(*vm.Table)
		if !ok {
			panic(vm.Errorf("%s: example %d is missing an 'input' array", site, i))
		}
		resp, ok := row.Get("response").(*vm.Table)
		if !ok {
			panic(vm.Errorf("%s: example %d is missing a 'response' array", site, i))
		}
		ex[i-1] = training.Example{
			Input:    floatArray(site, in),
			Response: floatArray(site, resp),
		}
	}
	return ex
}

func floatArray(site string, t *vm.Table) []float64 {
	n := int(t.Len())
	out := make([]float64, n)
	for i := 1; i <= n; i++ {
		f, ok := vm.ToFloat(t.Get(int64(i)))
		if !ok {
			panic(vm.Errorf("%s: array element %d must be a number", site, i))
		}
		out[i-1] = f
	}
	return out
}

func intArray(site string, t *vm.Table) []int {
	n := int(t.Len())
	out := make([]int, n)
	for i := 1; i <= n; i++ {
		v, ok := vm.ToInteger(t.Get(int64(i)))
		if !ok {
			panic(vm.Errorf("%s: array element %d must be an integer", site, i))
		}
		out[i-1] = int(v)
	}
	return out
}

func intField(site string, t *vm.Table, key string, dflt int64) int64 {
	v := t.Get(key)
	if v == nil {
		return dflt
	}
	i, ok := vm.ToInteger(v)
	if !ok {
		panic(vm.Errorf("%s: field %q must be an integer", site, key))
	}
	return i
}

func floatField(t *vm.Table, key string, dflt float64) float64 {
	v := t.Get(key)
	if v == nil {
		return dflt
	}
	f, ok := vm.ToFloat(v)
	if !ok {
		panic(vm.Errorf("field %q must be a number", key))
	}
	return f
}

func stringField(t *vm.Table, key, dflt string) string {
	if s, ok := t.Get(key).(string); ok {
		return s
	}
	return dflt
}

func boolField(t *vm.Table, key string, dflt bool) bool {
	v := t.Get(key)
	if v == nil {
		return dflt
	}
	return vm.IsTruthy(v)
}

func tableField(t *vm.Table, key string) (*vm.Table, bool) {
	tbl, ok := t.Get(key).(*vm.Table)
	return tbl, ok
}
