package classification

import (
	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterClassificationPreload(v *vm.VM) {
	native.Preload(v, "classification", func() *vm.Table {
		mod := native.NewMethods("classification.")
		mod.Set("VERSION", "0.1.0")
		mod.Add("naivebayes", newNaiveBayes)
		mod.Add("knn", newKNNObject)
		mod.Add("perceptron", newPerceptronObject)
		mod.Add("logistic", newLogisticObject)
		mod.Add("svm", newSVMObject)
		return mod.Table
	})
}

func object(methods native.Methods) *vm.Table {
	obj, _ := methods.Object()
	return obj.Table
}

func newNaiveBayes(_ *vm.VM, args []vm.Value) []vm.Value {
	tfidf := false
	end := len(args)
	if end > 0 {
		if t, ok := args[end-1].(*vm.Table); ok {
			if b, ok := t.Get("tfidf").(bool); ok {
				tfidf = b
			}
			end--
		}
	}

	classes := make([]Class, 0, end)
	for i := 0; i < end; i++ {
		classes = append(classes, Class(vm.StringArg("classification.naivebayes", i+1, args)))
	}
	if len(classes) < 2 {
		panic(vm.Errorf("classification.naivebayes: provide at least two class names"))
	}

	return []vm.Value{newBayesObject(newClassifier(tfidf, classes))}
}

func newBayesObject(clf *Classifier) *vm.Table {
	methods := native.NewMethods("naivebayes:")

	methods.Add("learn", func(_ *vm.VM, a []vm.Value) []vm.Value {
		doc := stringList("naivebayes:learn", 2, a)
		class := Class(vm.StringArg("naivebayes:learn", 3, a))
		if _, known := clf.datas[class]; !known {
			panic(vm.Errorf("naivebayes:learn: unknown class %q", string(class)))
		}
		clf.Learn(doc, class)
		return nil
	})

	methods.Add("convert", func(_ *vm.VM, _ []vm.Value) []vm.Value {
		clf.ConvertTermsFreqToTfIdf()
		return nil
	})

	methods.Add("classify", func(_ *vm.VM, a []vm.Value) []vm.Value {
		doc := stringList("naivebayes:classify", 2, a)
		cls, scores, strict := clf.Classify(doc)
		return []vm.Value{string(cls), native.Array(scores), strict}
	})

	methods.Add("classifyProb", func(_ *vm.VM, a []vm.Value) []vm.Value {
		doc := stringList("naivebayes:classifyProb", 2, a)
		cls, probs, strict := clf.ClassifyProb(doc)
		return []vm.Value{string(cls), native.Array(probs), strict}
	})

	methods.Add("classes", func(_ *vm.VM, _ []vm.Value) []vm.Value {
		names := make([]string, len(clf.Classes))
		for i, c := range clf.Classes {
			names[i] = string(c)
		}
		return []vm.Value{native.Array(names)}
	})

	methods.Add("learned", func(_ *vm.VM, _ []vm.Value) []vm.Value {
		return []vm.Value{int64(clf.learned)}
	})

	return object(methods)
}

func newKNNObject(_ *vm.VM, args []vm.Value) []vm.Value {
	model := NewKNN(int(vm.OptInt("classification.knn", 1, args, 3)))
	return []vm.Value{object(numericMethods("knn", 1, model.Fit, queries{"predict": label(model.Predict)}))}
}

func newPerceptronObject(_ *vm.VM, args []vm.Value) []vm.Value {
	opts := optTable(args)
	model := NewPerceptron(native.FloatOption(opts, "lr", 0.1), int(native.IntOption(opts, "epochs", 50)))
	return []vm.Value{object(numericMethods("perceptron", 1, model.Fit, queries{"predict": label(model.Predict)}))}
}

func newLogisticObject(_ *vm.VM, args []vm.Value) []vm.Value {
	opts := optTable(args)
	model := NewLogisticRegression(native.FloatOption(opts, "lr", 0.1), int(native.IntOption(opts, "epochs", 200)))
	return []vm.Value{object(numericMethods("logistic", 1, model.Fit, queries{
		"predict":       label(model.Predict),
		"predict_proba": func(x []float64) vm.Value { return model.PredictProba(x) },
	}))}
}

func newSVMObject(_ *vm.VM, args []vm.Value) []vm.Value {
	opts := optTable(args)
	model := NewSVM(SVMConfig{
		Kernel:  ParseKernel(native.StringOption(opts, "kernel", "rbf")),
		C:       native.FloatOption(opts, "C", 1.0),
		Gamma:   native.FloatOption(opts, "gamma", 0.5),
		Coef0:   native.FloatOption(opts, "coef0", 0),
		Degree:  int(native.IntOption(opts, "degree", 3)),
		Tol:     native.FloatOption(opts, "tol", 1e-3),
		MaxIter: int(native.IntOption(opts, "maxIter", 100)),
		Seed:    native.IntOption(opts, "seed", 1),
	})
	fit := func(features [][]float64, labels []string) {
		native.CheckPairwise("svm:fit", len(features))
		model.Fit(features, labels)
	}
	methods := numericMethods("svm", 2, fit, queries{
		"predict":           label(model.Predict),
		"decision_function": func(x []float64) vm.Value { return model.DecisionFunction(x) },
	})
	methods.Add("support_vectors", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{int64(model.SupportVectorCount())}
	})
	return []vm.Value{object(methods)}
}

// queries are the methods that take one sample.
type queries map[string]func(x []float64) vm.Value

func label(predict func([]float64) string) func([]float64) vm.Value {
	return func(x []float64) vm.Value { return predict(x) }
}

// numericMethods gives a model over numeric features its fit method and its
// queries, which check that the model is fitted and the sample has its width.
func numericMethods(name string, minSamples int, fit func([][]float64, []string), qs queries) native.Methods {
	methods := native.NewMethods(name + ":")
	width := -1

	methods.Add("fit", func(_ *vm.VM, a []vm.Value) []vm.Value {
		features := tableToMatrix(name+":fit", vm.TableArg(name+":fit", 2, a))
		labels := stringList(name+":fit", 3, a)
		if len(features) != len(labels) {
			panic(vm.Errorf("%s:fit: #features (%d) must equal #labels (%d)", name, len(features), len(labels)))
		}
		if len(features) < minSamples {
			if minSamples == 1 {
				panic(vm.Errorf("%s:fit: training set is empty", name))
			}
			panic(vm.Errorf("%s:fit: training set needs at least %d samples, got %d", name, minSamples, len(features)))
		}
		fit(features, labels)
		width = len(features[0])
		return nil
	})
	for method, query := range qs {
		site := name + ":" + method
		methods.Add(method, func(_ *vm.VM, a []vm.Value) []vm.Value {
			x := floatList(site, 2, a)
			if width < 0 {
				panic(vm.Errorf("%s: model is not fitted yet", site))
			}
			if len(x) != width {
				panic(vm.Errorf("%s: expected %d features, got %d", site, width, len(x)))
			}
			return []vm.Value{query(x)}
		})
	}
	return methods
}

func optTable(args []vm.Value) *vm.Table {
	t, _ := native.Arg(args, 1).(*vm.Table)
	return t
}

func stringList(name string, n int, args []vm.Value) []string {
	t := vm.TableArg(name, n, args)
	count := int(t.Len())
	out := make([]string, 0, count)
	for i := 1; i <= count; i++ {
		s, ok := t.Get(int64(i)).(string)
		if !ok {
			panic(vm.Errorf("%s: element #%d must be a string", name, i))
		}
		out = append(out, s)
	}
	return out
}

func floatList(name string, n int, args []vm.Value) []float64 {
	t := vm.TableArg(name, n, args)
	count := int(t.Len())
	out := make([]float64, 0, count)
	for i := 1; i <= count; i++ {
		f, ok := vm.ToFloat(t.Get(int64(i)))
		if !ok {
			panic(vm.Errorf("%s: element #%d must be a number", name, i))
		}
		out = append(out, f)
	}
	return out
}

func tableToMatrix(name string, t *vm.Table) [][]float64 {
	rows := int(t.Len())
	out := make([][]float64, 0, rows)
	width := -1
	for i := 1; i <= rows; i++ {
		row, ok := t.Get(int64(i)).(*vm.Table)
		if !ok {
			panic(vm.Errorf("%s: row #%d must be an array of numbers", name, i))
		}
		m := int(row.Len())
		if width == -1 {
			width = m
		} else if m != width {
			panic(vm.Errorf("%s: every row must have the same width (row 1 has %d, row %d has %d)", name, width, i, m))
		}
		vals := make([]float64, m)
		for j := 1; j <= m; j++ {
			f, ok := vm.ToFloat(row.Get(int64(j)))
			if !ok {
				panic(vm.Errorf("%s: element [%d][%d] must be a number", name, i, j))
			}
			vals[j-1] = f
		}
		out = append(out, vals)
	}
	return out
}
