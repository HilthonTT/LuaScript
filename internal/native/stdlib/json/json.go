package json

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterJSONPreload(v *vm.VM) {
	native.Preload(v, "json", newJson)
}

const maxJSONDepth = 1000

// The sentinels are recognised by metatable, so http can encode a json.null
// that came from any VM's copy of this module.
var nullMeta, emptyArrayMeta = vm.NewTable(0, 0), vm.NewTable(0, 0)

func sentinel(meta *vm.Table) *vm.Table {
	t := vm.NewTable(0, 0)
	t.SetMetatable(meta)
	return t
}

func newJson() *vm.Table {
	methods := native.NewMethods("json:")
	m := methods.Module("0.1.0").Table
	m.Set("null", sentinel(nullMeta))
	m.Set("empty_array", sentinel(emptyArrayMeta))

	methods.Add("encode", func(_ *vm.VM, args []vm.Value) []vm.Value {
		value := vm.AnyArg("encode", 1, args)
		indent := ""
		if len(args) >= 2 {
			if opts, ok := args[1].(*vm.Table); ok {
				switch n := opts.Get("indent").(type) {
				case int64:
					indent = strings.Repeat(" ", clampIndent(n))
				case string:
					indent = n
				}
			}
		}
		return []vm.Value{Encode("json.encode", value, indent)}
	})

	methods.Add("decode", func(_ *vm.VM, args []vm.Value) []vm.Value {
		decoder := json.NewDecoder(strings.NewReader(vm.StringArg("decode", 1, args)))
		decoder.UseNumber()
		var goValue any
		if err := decoder.Decode(&goValue); err != nil {
			panic(vm.Errorf("json.decode: %s", err.Error()))
		}
		if _, err := decoder.Token(); err != io.EOF {
			panic(vm.Errorf("json.decode: trailing content after JSON value"))
		}

		var null vm.Value
		if len(args) >= 2 {
			if opts, ok := args[1].(*vm.Table); ok {
				if n, ok := opts.Get("null").(*vm.Table); ok {
					null = n
				}
			}
		}
		return []vm.Value{fromJSON(goValue, null)}
	})
	return m
}

// Encode renders v as JSON text, raising under the name site.
func Encode(site string, v vm.Value, indent string) string {
	goValue := toJSON(site, v, 0)
	var out []byte
	var err error
	if indent != "" {
		out, err = json.MarshalIndent(goValue, "", indent)
	} else {
		out, err = json.Marshal(goValue)
	}
	if err != nil {
		panic(vm.Errorf("%s: %s", site, err.Error()))
	}
	return string(out)
}

func clampIndent(n int64) int {
	if n < 0 {
		return 0
	}
	if n > 16 {
		return 16
	}
	return int(n)
}

func fromJSON(v any, null vm.Value) vm.Value {
	switch x := v.(type) {
	case nil:
		return null
	case json.Number:
		if i, err := x.Int64(); err == nil {
			return i
		}
		// Out of range is ±Inf, as it is for a numeral in source or tonumber.
		f, _ := x.Float64()
		return f
	case []any:
		t := vm.NewTable(len(x), 0)
		for i, item := range x {
			t.Set(int64(i+1), fromJSON(item, null))
		}
		return t
	case map[string]any:
		t := vm.NewTable(0, len(x))
		for key, value := range x {
			t.Set(key, fromJSON(value, null))
		}
		return t
	}
	return v // bool and string
}

func toJSON(site string, v vm.Value, depth int) any {
	if depth > maxJSONDepth {
		panic(vm.Errorf("%s: table nesting too deep (cyclic reference?)", site))
	}
	switch x := v.(type) {
	case nil, bool, int64, float64, string:
		return x
	case *vm.Table:
		switch x.Metatable() {
		case nullMeta:
			return nil
		case emptyArrayMeta:
			return []any{}
		}
		if native.IsArray(x) {
			arr := make([]any, x.Len())
			for i := range arr {
				arr[i] = toJSON(site, x.Get(int64(i+1)), depth+1)
			}
			return arr
		}
		obj := make(map[string]any)
		native.Each(x, func(key, value vm.Value) {
			switch k := key.(type) {
			case string:
				obj[k] = toJSON(site, value, depth+1)
			case int64:
				obj[strconv.FormatInt(k, 10)] = toJSON(site, value, depth+1)
			case float64:
				obj[strconv.FormatFloat(k, 'g', -1, 64)] = toJSON(site, value, depth+1)
			}
		})
		return obj
	}
	panic(vm.Errorf("%s: cannot encode a %s value", site, vm.TypeName(v)))
}
