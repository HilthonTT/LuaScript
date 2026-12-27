package debugx

import (
	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterDebugPreload(v *vm.VM) {
	native.Preload(v, "debug", newDebug)
}

func newDebug() *vm.Table {
	methods := native.NewMethods("debug:")

	methods.Add("traceback", func(v *vm.VM, args []vm.Value) []vm.Value {
		msg := ""
		if len(args) >= 1 {
			if s, ok := args[0].(string); ok {
				msg = s
			} else if args[0] != nil {
				return []vm.Value{args[0]}
			}
		}
		level := vm.OptInt("debug.traceback", 2, args, 1)
		return []vm.Value{formatTraceback(v, msg, int(level))}
	})

	methods.Add("getinfo", func(v *vm.VM, args []vm.Value) []vm.Value {
		if len(args) < 1 {
			panic(vm.Errorf("bad argument #1 to 'debug.getinfo' (number or function expected)"))
		}
		switch x := args[0].(type) {
		case int64:
			return frameInfo(v, int(x))
		case float64:
			return frameInfo(v, int(x))
		case *vm.Closure:
			return []vm.Value{closureInfo(x)}
		case *vm.GoFunc:
			return []vm.Value{goFuncInfo(x)}
		}
		panic(vm.Errorf("bad argument #1 to 'debug.getinfo' (number or function expected, got %s)", vm.TypeName(args[0])))
	})

	methods.Add("sethook", func(_ *vm.VM, _ []vm.Value) []vm.Value {
		return nil
	})
	methods.Add("gethook", func(_ *vm.VM, _ []vm.Value) []vm.Value {
		return []vm.Value{nil, "", int64(0)}
	})

	return methods.Module("0.1.0").Table
}

func formatTraceback(v *vm.VM, msg string, level int) string {
	tb := vm.FormatTraceback(v.Traceback(max(level-1, 0)))
	switch {
	case msg == "":
		return tb
	case tb == "":
		return msg
	}
	return msg + "\n" + tb
}

// frameInfo describes the function level calls up, or returns nil past the last.
func frameInfo(v *vm.VM, level int) []vm.Value {
	frames := v.CallFrames()
	idx := len(frames) - level
	if level <= 0 || idx < 0 || idx >= len(frames) {
		return []vm.Value{nil}
	}
	t := closureInfo(frames[idx].Closure)
	if entries := v.Traceback(level - 1); len(entries) > 0 {
		t.Set("currentline", int64(entries[0].Line))
	}
	return []vm.Value{t}
}

func closureInfo(c *vm.Closure) *vm.Table {
	t := vm.NewTable(0, 8)
	t.Set("what", "Lua")
	t.Set("source", c.Proto.Source())
	t.Set("short_src", c.Proto.Source())
	t.Set("currentline", int64(-1))
	t.Set("name", c.Proto.Name())
	t.Set("namewhat", "")
	t.Set("nparams", int64(c.Proto.NumParams))
	t.Set("isvararg", c.Proto.IsVararg)
	return t
}

func goFuncInfo(g *vm.GoFunc) *vm.Table {
	t := vm.NewTable(0, 4)
	t.Set("what", "C")
	t.Set("source", "=[C]")
	t.Set("short_src", "[C]")
	t.Set("currentline", int64(-1))
	t.Set("name", g.Name)
	t.Set("namewhat", "")
	return t
}
