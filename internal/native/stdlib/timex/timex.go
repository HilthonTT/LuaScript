package timex

import (
	"math"
	"strings"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native"
	osNative "github.com/hilthontt/luascript/v3/internal/native/stdlib/os"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterTimePreload(v *vm.VM) {
	native.Preload(v, "time", newTime)
}

func newTime() *vm.Table {
	methods := native.NewMethods("time:")
	start := time.Now()

	methods.Add("now", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{float64(time.Now().UnixNano()) / 1e9}
	})

	methods.Add("now_ms", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{time.Now().UnixMilli()}
	})

	methods.Add("clock", func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{time.Since(start).Seconds()}
	})

	methods.Add("sleep", func(_ *vm.VM, args []vm.Value) []vm.Value {
		secs := vm.FloatArg("time.sleep", 1, args)
		time.Sleep(native.Duration(secs, time.Second))
		return nil
	})

	methods.Add("date", func(_ *vm.VM, args []vm.Value) []vm.Value {
		t := time.Now()
		if len(args) >= 1 && args[0] != nil {
			t = unixFromValue("time.date", args, 1)
		}
		if len(args) >= 2 && vm.IsTruthy(args[1]) {
			t = t.UTC()
		}
		return []vm.Value{osNative.DateTable(t)}
	})

	methods.Add("format", func(_ *vm.VM, args []vm.Value) []vm.Value {
		t := unixFromValue("time.format", args, 1)
		layout := vm.OptString("time.format", 2, args, time.RFC3339)
		if len(args) >= 3 && vm.IsTruthy(args[2]) {
			t = t.UTC()
		}
		if strings.ContainsRune(layout, '%') {
			return []vm.Value{osNative.Strftime(layout, t)}
		}
		return []vm.Value{t.Format(layout)}
	})

	methods.Add("parse", func(_ *vm.VM, args []vm.Value) []vm.Value {
		layout := vm.StringArg("time.parse", 1, args)
		str := vm.StringArg("time.parse", 2, args)
		t, err := time.ParseInLocation(layout, str, time.Local)
		if err != nil {
			panic(vm.Errorf("time.parse: %s", err.Error()))
		}
		return []vm.Value{t.Unix()}
	})

	methods.Add("parse_utc", func(_ *vm.VM, args []vm.Value) []vm.Value {
		layout := vm.StringArg("time.parse_utc", 1, args)
		str := vm.StringArg("time.parse_utc", 2, args)
		t, err := time.Parse(layout, str)
		if err != nil {
			panic(vm.Errorf("time.parse_utc: %s", err.Error()))
		}
		return []vm.Value{t.Unix()}
	})

	mod := methods.Module("0.1.0").Table
	mod.Set("RFC3339", time.RFC3339)
	mod.Set("DATE", time.DateOnly)
	mod.Set("DATETIME", time.DateTime)
	mod.Set("KITCHEN", time.Kitchen)
	return mod
}

func unixFromValue(site string, args []vm.Value, idx int) time.Time {
	if idx <= len(args) {
		if f, ok := args[idx-1].(float64); ok {
			sec, frac := math.Modf(f)
			return time.Unix(int64(sec), int64(frac*1e9))
		}
	}
	return time.Unix(vm.IntArg(site, idx, args), 0)
}
