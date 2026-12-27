package plugin

import (
	"fmt"
	"reflect"
	"sync"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

var errType = reflect.TypeFor[error]()

var byteSliceType = reflect.TypeFor[[]byte]()

const goValueKey = "\x00govalue"

var (
	goValueMeta *vm.Table
	goValueOnce sync.Once
)

func wrapGo(x any) *vm.Table {
	goValueOnce.Do(buildGoValueMeta)
	t := vm.NewTable(0, 1)
	t.Set(goValueKey, x)
	t.SetMetatable(goValueMeta)
	return t
}

func unwrapGo(v vm.Value) (any, bool) {
	t, ok := v.(*vm.Table)
	if !ok {
		return nil, false
	}
	raw := t.Get(goValueKey)
	if raw == nil {
		return nil, false
	}
	return raw, true
}

func buildGoValueMeta() {
	goValueMeta = vm.NewTable(0, 2)

	goValueMeta.Set("__index", &vm.GoFunc{Name: "govalue:__index", Fn: func(_ *vm.VM, args []vm.Value) []vm.Value {
		if len(args) < 2 {
			return []vm.Value{nil}
		}
		self, _ := args[0].(*vm.Table)
		raw, ok := unwrapGo(self)
		if !ok {
			return []vm.Value{nil}
		}
		key, ok := args[1].(string)
		if !ok {
			return []vm.Value{nil}
		}
		return []vm.Value{goValueMember(self, raw, key)}
	}})

	goValueMeta.Set("__tostring", &vm.GoFunc{Name: "govalue:__tostring", Fn: func(_ *vm.VM, args []vm.Value) []vm.Value {
		raw, ok := unwrapGo(args[0])
		if !ok {
			return []vm.Value{"<govalue>"}
		}
		return []vm.Value{fmt.Sprintf("govalue<%T>(%v)", raw, raw)}
	}})
}

func goValueMember(self *vm.Table, obj any, key string) vm.Value {
	rv := reflect.ValueOf(obj)
	if !rv.IsValid() {
		return nil
	}

	if m := rv.MethodByName(key); m.IsValid() {
		return bindMethod(self, m, key)
	}

	sv := rv
	if sv.Kind() == reflect.Ptr {
		if sv.IsNil() {
			return nil
		}
		sv = sv.Elem()
	}
	if sv.Kind() == reflect.Struct {
		if f := sv.FieldByName(key); f.IsValid() && f.CanInterface() {
			return fromGo(f)
		}
	}
	return nil
}

func bindMethod(self *vm.Table, m reflect.Value, name string) *vm.GoFunc {
	return &vm.GoFunc{Name: "govalue:" + name, Fn: func(_ *vm.VM, args []vm.Value) []vm.Value {
		if len(args) > 0 {
			if t, ok := args[0].(*vm.Table); ok && t == self {
				args = args[1:]
			}
		}
		return callReflected(m, "govalue:"+name, args)
	}}
}

func callReflected(fn reflect.Value, name string, args []vm.Value) []vm.Value {
	ft := fn.Type()

	if ft.IsVariadic() {
		if len(args) < ft.NumIn()-1 {
			panic(vm.Errorf("%s: expected at least %d argument(s), got %d", name, ft.NumIn()-1, len(args)))
		}
	} else if len(args) != ft.NumIn() {
		panic(vm.Errorf("%s: expected %d argument(s), got %d", name, ft.NumIn(), len(args)))
	}

	in := make([]reflect.Value, len(args))
	for i, a := range args {
		want := paramType(ft, i)
		rv, err := toGo(a, want, 0)
		if err != nil {
			panic(vm.Errorf("bad argument #%d to '%s' (%v)", i+1, name, err))
		}
		in[i] = rv
	}

	out := fn.Call(in)

	res := make([]vm.Value, len(out))
	for i, o := range out {
		if o.Type() == errType {
			if o.IsNil() {
				res[i] = nil
			} else {
				res[i] = o.Interface().(error).Error()
			}
			continue
		}
		res[i] = fromGo(o)
	}
	return res
}

func paramType(ft reflect.Type, i int) reflect.Type {
	last := ft.NumIn() - 1
	if ft.IsVariadic() && i >= last {
		return ft.In(last).Elem()
	}
	return ft.In(i)
}

// maxDepth bounds nested tables, so one that contains itself raises.
const maxDepth = 200

func toGo(v vm.Value, want reflect.Type, depth int) (reflect.Value, error) {
	if depth > maxDepth {
		return reflect.Value{}, fmt.Errorf("table nested more than %d levels deep (cyclic table?)", maxDepth)
	}
	if v == nil {
		return reflect.Zero(want), nil
	}

	if raw, ok := unwrapGo(v); ok {
		rv := reflect.ValueOf(raw)
		switch {
		case rv.Type().AssignableTo(want):
			return rv, nil
		case rv.Type().ConvertibleTo(want):
			return rv.Convert(want), nil
		}
		return reflect.Value{}, fmt.Errorf("cannot use govalue<%s> as %s", rv.Type(), want)
	}

	if want.Kind() == reflect.Interface && want.NumMethod() == 0 {
		x, err := plainGo(v, depth)
		return reflect.ValueOf(&x).Elem(), err
	}

	switch x := v.(type) {
	case bool:
		if want.Kind() == reflect.Bool {
			return reflect.ValueOf(x).Convert(want), nil
		}
	case string:
		if want.Kind() == reflect.String || want == byteSliceType {
			return reflect.ValueOf(x).Convert(want), nil
		}
	case int64, float64:
		if rv, ok := numberToGo(x, want); ok {
			return rv, nil
		}
	case *vm.Table:
		return tableToGo(x, want, depth+1)
	}

	return reflect.Value{}, fmt.Errorf("cannot convert %s to %s", vm.TypeName(v), want)
}

// numberToGo converts x if want can hold it: 300 is not a uint8, nor 1.5 an int.
func numberToGo(x vm.Value, want reflect.Type) (reflect.Value, bool) {
	out := reflect.New(want).Elem()
	if out.CanFloat() {
		f, ok := vm.ToFloat(x)
		out.SetFloat(f)
		return out, ok
	}
	i, ok := vm.ToInteger(x)
	switch {
	case !ok:
	case out.CanInt() && !out.OverflowInt(i):
		out.SetInt(i)
		return out, true
	case out.CanUint() && i >= 0 && !out.OverflowUint(uint64(i)):
		out.SetUint(uint64(i))
		return out, true
	}
	return out, false
}

func tableToGo(t *vm.Table, want reflect.Type, depth int) (reflect.Value, error) {
	switch want.Kind() {
	case reflect.Slice:
		n := int(t.Len())
		out := reflect.MakeSlice(want, n, n)
		for i := range n {
			ev, err := toGo(t.Get(int64(i+1)), want.Elem(), depth)
			if err != nil {
				return reflect.Value{}, fmt.Errorf("element %d: %w", i+1, err)
			}
			out.Index(i).Set(ev)
		}
		return out, nil

	case reflect.Map:
		out := reflect.MakeMap(want)
		for k, v := t.Next(nil); k != nil; k, v = t.Next(k) {
			if ks, ok := k.(string); ok && ks == goValueKey {
				continue
			}
			kv, err := toGo(k, want.Key(), depth)
			if err != nil {
				return reflect.Value{}, fmt.Errorf("key %v: %w", k, err)
			}
			ev, err := toGo(v, want.Elem(), depth)
			if err != nil {
				return reflect.Value{}, fmt.Errorf("value at key %v: %w", k, err)
			}
			out.SetMapIndex(kv, ev)
		}
		return out, nil
	}
	return reflect.Value{}, fmt.Errorf("cannot convert table to %s", want)
}

// plainGo gives an interface parameter Go slices and maps instead of tables.
func plainGo(v vm.Value, depth int) (any, error) {
	t, ok := v.(*vm.Table)
	if !ok {
		return v, nil
	}
	if t.Len() > 0 {
		list, err := tableToGo(t, reflect.TypeFor[[]any](), depth+1)
		if err != nil {
			return nil, err
		}
		return list.Interface(), nil
	}
	fields := vm.NewTable(0, 0) // only string keys fit
	for k, val := t.Next(nil); k != nil; k, val = t.Next(k) {
		if _, ok := k.(string); ok {
			fields.Set(k, val)
		}
	}
	m, err := tableToGo(fields, reflect.TypeFor[map[string]any](), depth+1)
	if err != nil {
		return nil, err
	}
	return m.Interface(), nil
}

func fromGo(rv reflect.Value) vm.Value {
	if !rv.IsValid() {
		return nil
	}

	if rv.Kind() == reflect.Interface {
		if rv.IsNil() {
			return nil
		}
		if err, ok := rv.Interface().(error); ok {
			return err.Error()
		}
		return fromGo(rv.Elem())
	}

	switch rv.Kind() {
	case reflect.Bool:
		return rv.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return rv.Int()
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return int64(rv.Uint())
	case reflect.Float32, reflect.Float64:
		return rv.Float()
	case reflect.String:
		return rv.String()

	case reflect.Slice, reflect.Array:
		if rv.Kind() == reflect.Slice && rv.Type() == byteSliceType {
			return string(rv.Bytes())
		}
		if rv.Kind() == reflect.Slice && rv.IsNil() {
			return nil
		}
		t := vm.NewTable(rv.Len(), 0)
		for i := range rv.Len() {
			t.Set(int64(i+1), fromGo(rv.Index(i)))
		}
		return t

	case reflect.Map:
		if rv.IsNil() {
			return nil
		}
		t := vm.NewTable(0, rv.Len())
		iter := rv.MapRange()
		for iter.Next() {
			k := fromGo(iter.Key())
			switch k.(type) {
			case string, int64, float64, bool:
				t.Set(k, fromGo(iter.Value()))
			}
		}
		return t

	case reflect.Ptr:
		if rv.IsNil() {
			return nil
		}
		return wrapGo(rv.Interface())
	}

	if !rv.CanInterface() {
		return nil
	}
	return wrapGo(rv.Interface())
}
