package regexp

import (
	"regexp"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func submatchValues(s string, idx []int) []vm.Value {
	out := make([]vm.Value, 0, len(idx)/2)
	for i := 0; 2*i+1 < len(idx); i++ {
		if idx[2*i] < 0 {
			out = append(out, nil)
			continue
		}
		out = append(out, s[idx[2*i]:idx[2*i+1]])
	}
	return out
}

func luaInit(s string, init int64) int {
	n := int64(len(s))
	if init < 0 {
		init = n + init + 1
	}
	if init < 1 {
		init = 1
	}
	if init > n+1 {
		return len(s) + 1
	}
	return int(init - 1)
}

func RegisterRegexpPreload(v *vm.VM) {
	native.Preload(v, "regexp", newRegexp)
}

func newRegexp() *vm.Table {
	methods := native.NewMethods("regexp:")

	methods.Add("compile", func(_ *vm.VM, args []vm.Value) []vm.Value {
		pattern := vm.StringArg("regexp.compile", 1, args)
		re, err := regexp.Compile(pattern)
		native.Must("regexp.compile", err)
		return []vm.Value{newRegex(re)}
	})

	methods.Add("quote", func(_ *vm.VM, args []vm.Value) []vm.Value {
		s := vm.StringArg("regexp.quote", 1, args)
		return []vm.Value{regexp.QuoteMeta(s)}
	})

	methods.Add("is_valid", func(_ *vm.VM, args []vm.Value) []vm.Value {
		pattern := vm.StringArg("regexp.is_valid", 1, args)
		_, err := regexp.Compile(pattern)
		return []vm.Value{err == nil}
	})

	return methods.Module("0.1.0").Table
}

func newRegex(re *regexp.Regexp) *vm.Table {
	methods := native.NewMethods("regex:")

	methods.Method("test", func(_ *vm.VM, a []vm.Value) []vm.Value {
		s := vm.StringArg("regex:test", 2, a)
		return []vm.Value{re.MatchString(s)}
	})

	methods.Method("capture", func(_ *vm.VM, a []vm.Value) []vm.Value {
		s := vm.StringArg("regex:capture", 2, a)
		idx := re.FindStringSubmatchIndex(s)
		if idx == nil {
			return []vm.Value{nil}
		}
		return submatchValues(s, idx)
	})

	methods.Method("find", func(_ *vm.VM, a []vm.Value) []vm.Value {
		s := vm.StringArg("regex:find", 2, a)
		init := luaInit(s, vm.OptInt("regex:find", 3, a, 1))
		if init > len(s) {
			return []vm.Value{nil}
		}
		idx := re.FindStringSubmatchIndex(s[init:])
		if idx == nil {
			return []vm.Value{nil}
		}
		caps := submatchValues(s[init:], idx)
		out := make([]vm.Value, 0, len(caps)+1)
		out = append(out, int64(init+idx[0]+1), int64(init+idx[1]))
		out = append(out, caps[1:]...)
		return out
	})

	methods.Method("groups", func(_ *vm.VM, a []vm.Value) []vm.Value {
		s := vm.StringArg("regex:groups", 2, a)
		idx := re.FindStringSubmatchIndex(s)
		if idx == nil {
			return []vm.Value{nil}
		}
		names := re.SubexpNames()
		t := vm.NewTable(0, len(names))
		for i, name := range names {
			if name == "" || 2*i+1 >= len(idx) || idx[2*i] < 0 {
				continue
			}
			t.Set(name, s[idx[2*i]:idx[2*i+1]])
		}
		return []vm.Value{t}
	})

	methods.Method("find_all_captures", func(_ *vm.VM, a []vm.Value) []vm.Value {
		s := vm.StringArg("regex:find_all_captures", 2, a)
		limit := int(vm.OptInt("regex:find_all_captures", 3, a, -1))
		all := re.FindAllStringSubmatchIndex(s, limit)
		out := vm.NewTable(len(all), 0)
		for _, idx := range all {
			out.Append(native.Array(submatchValues(s, idx)))
		}
		return []vm.Value{out}
	})

	methods.Method("replace_func", func(v *vm.VM, a []vm.Value) []vm.Value {
		s := vm.StringArg("regex:replace_func", 2, a)
		if len(a) < 3 || a[2] == nil {
			panic(vm.Errorf("bad argument #3 to 'regex:replace_func' (function expected)"))
		}
		fn := a[2]
		var b strings.Builder
		last := 0
		for _, idx := range re.FindAllStringSubmatchIndex(s, -1) {
			b.WriteString(s[last:idx[0]])
			res := v.CallValue(fn, submatchValues(s, idx), 1)
			if len(res) > 0 && res[0] != nil {
				b.WriteString(vm.ToString(res[0]))
			}
			last = idx[1]
		}
		b.WriteString(s[last:])
		return []vm.Value{b.String()}
	})

	methods.Method("find_all", func(_ *vm.VM, a []vm.Value) []vm.Value {
		s := vm.StringArg("regex:find_all", 2, a)
		all := re.FindAllString(s, int(vm.OptInt("regex:find_all", 3, a, -1)))
		return []vm.Value{native.Array(all)}
	})

	methods.Method("replace", func(_ *vm.VM, a []vm.Value) []vm.Value {
		s := vm.StringArg("regex:replace", 2, a)
		repl := vm.StringArg("regex:replace", 3, a)
		return []vm.Value{re.ReplaceAllString(s, repl)}
	})

	methods.Method("split", func(_ *vm.VM, a []vm.Value) []vm.Value {
		s := vm.StringArg("regex:split", 2, a)
		return []vm.Value{native.Array(re.Split(s, -1))}
	})

	o, _ := methods.Object()
	return o.Table
}
