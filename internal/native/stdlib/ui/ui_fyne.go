//go:build luascript_ui

package ui

import (
	"fmt"
	"os"
	"runtime"
	"sync"

	"fyne.io/fyne/v2"
	fyneapp "fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/widget"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

var (
	appMu   sync.Mutex
	fyneApp fyne.App
)

func getApp() fyne.App {
	appMu.Lock()
	defer appMu.Unlock()
	if fyneApp == nil {
		fyneApp = fyneapp.New()
	}
	return fyneApp
}

// widgetField is where a widget table's metatable keeps the Fyne object.
const widgetField = "__widget"

func wrapWidget(methods native.Methods, obj fyne.CanvasObject) []vm.Value {
	t, mt := methods.Object()
	mt.Set(widgetField, obj)
	return []vm.Value{t.Table}
}

func widgetOf(t *vm.Table) (fyne.CanvasObject, bool) {
	if t.Metatable() == nil {
		return nil, false
	}
	obj, ok := t.Metatable().Get(widgetField).(fyne.CanvasObject)
	return obj, ok
}

func widgetArg(site string, n int, args []vm.Value) fyne.CanvasObject {
	if len(args) < n {
		panic(vm.Errorf("bad argument #%d to '%s' (widget expected)", n, site))
	}
	t, ok := args[n-1].(*vm.Table)
	if !ok {
		panic(vm.Errorf("bad argument #%d to '%s' (widget expected, got %s)", n, site, vm.TypeName(args[n-1])))
	}
	obj, ok := widgetOf(t)
	if !ok {
		panic(vm.Errorf("bad argument #%d to '%s' (not a registered widget)", n, site))
	}
	return obj
}

// callback calls fn from Fyne's event loop. An error there has no script code
// above it to catch it, and unwinding through the loop would end the process.
func callback(v *vm.VM, site string, fn vm.Value, args ...vm.Value) {
	if _, errVal, failed := v.SafeCall(fn, args); failed {
		fmt.Fprintf(os.Stderr, "%s: %s\n", site, vm.ToStringMM(v, errVal))
	}
}

func newUI() *vm.Table {
	methods := native.NewMethods("ui:")

	methods.Add("new_window", func(_ *vm.VM, args []vm.Value) []vm.Value {
		title := vm.OptString("ui.new_window", 1, args, "luascript")
		w := vm.OptInt("ui.new_window", 2, args, 480)
		h := vm.OptInt("ui.new_window", 3, args, 320)
		win := getApp().NewWindow(title)
		win.Resize(fyne.NewSize(float32(w), float32(h)))
		return []vm.Value{wrapWindow(win)}
	})
	methods.Add("new_label", func(_ *vm.VM, args []vm.Value) []vm.Value {
		l := widget.NewLabel(vm.OptString("ui.new_label", 1, args, ""))
		label := native.NewMethods("label:")
		addText(label, "label:", l.SetText, func() string { return l.Text })
		return wrapWidget(label, l)
	})
	methods.Add("new_button", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return wrapButton(widget.NewButton(vm.OptString("ui.new_button", 1, args, ""), nil))
	})
	methods.Add("new_entry", func(_ *vm.VM, args []vm.Value) []vm.Value {
		e := widget.NewEntry()
		if ph := vm.OptString("ui.new_entry", 1, args, ""); ph != "" {
			e.SetPlaceHolder(ph)
		}
		return wrapEntry(e)
	})
	for name, layout := range map[string]func(...fyne.CanvasObject) *fyne.Container{
		"new_vbox": container.NewVBox, "new_hbox": container.NewHBox,
	} {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			return wrapContainer(layout(collectChildren("ui."+name, args)...))
		})
	}
	methods.Add("run", func(*vm.VM, []vm.Value) []vm.Value {
		onMainThread(getApp().Run)
		return nil
	})
	methods.Add("quit", func(*vm.VM, []vm.Value) []vm.Value {
		appMu.Lock()
		a := fyneApp
		appMu.Unlock()
		if a != nil {
			a.Quit()
		}
		return nil
	})

	mod := methods.Module("0.1.0")
	mod.Set("supported", true)
	return mod.Table
}

func onMainThread(loop func()) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	loop()
}

func collectChildren(site string, args []vm.Value) []fyne.CanvasObject {
	t := vm.TableArg(site, 1, args)
	out := make([]fyne.CanvasObject, t.Len())
	for i := range out {
		v := t.Get(int64(i + 1))
		child, ok := v.(*vm.Table)
		if !ok {
			panic(vm.Errorf("bad child #%d to '%s' (widget expected, got %s)", i+1, site, vm.TypeName(v)))
		}
		if out[i], ok = widgetOf(child); !ok {
			panic(vm.Errorf("bad child #%d to '%s' (not a registered widget)", i+1, site))
		}
	}
	return out
}

func wrapWindow(w fyne.Window) *vm.Table {
	methods := native.NewMethods("window:")
	methods.Method("set_content", func(_ *vm.VM, args []vm.Value) []vm.Value {
		w.SetContent(widgetArg("window:set_content", 2, args))
		return nil
	})
	methods.Method("set_title", func(_ *vm.VM, args []vm.Value) []vm.Value {
		w.SetTitle(vm.StringArg("window:set_title", 2, args))
		return nil
	})
	methods.Method("resize", func(_ *vm.VM, args []vm.Value) []vm.Value {
		wpx := vm.IntArg("window:resize", 2, args)
		hpx := vm.IntArg("window:resize", 3, args)
		w.Resize(fyne.NewSize(float32(wpx), float32(hpx)))
		return nil
	})
	addActions(methods, map[string]func(){
		"show": w.Show, "hide": w.Hide, "close": w.Close,
		"show_and_run": func() { onMainThread(w.ShowAndRun) },
	})
	t, _ := methods.Object()
	return t.Table
}

func addActions(methods native.Methods, actions map[string]func()) {
	for name, action := range actions {
		methods.Add(name, func(*vm.VM, []vm.Value) []vm.Value {
			action()
			return nil
		})
	}
}

func addText(methods native.Methods, kind string, set func(string), get func() string) {
	methods.Method("set_text", func(_ *vm.VM, args []vm.Value) []vm.Value {
		set(vm.StringArg(kind+"set_text", 2, args))
		return nil
	})
	methods.Add("get_text", func(*vm.VM, []vm.Value) []vm.Value { return []vm.Value{get()} })
}

func wrapButton(b *widget.Button) []vm.Value {
	methods := native.NewMethods("button:")
	addText(methods, "button:", b.SetText, func() string { return b.Text })
	addActions(methods, map[string]func(){"disable": b.Disable})
	methods.Method("on_click", func(v *vm.VM, args []vm.Value) []vm.Value {
		fn := native.FuncArg("button:on_click", 2, args)
		b.OnTapped = func() { callback(v, "button:on_click", fn) }
		return nil
	})
	return wrapWidget(methods, b)
}

func wrapEntry(e *widget.Entry) []vm.Value {
	methods := native.NewMethods("entry:")
	addText(methods, "entry:", e.SetText, func() string { return e.Text })
	for name, handler := range map[string]*func(string){"on_changed": &e.OnChanged, "on_submitted": &e.OnSubmitted} {
		site := "entry:" + name
		methods.Method(name, func(v *vm.VM, args []vm.Value) []vm.Value {
			fn := native.FuncArg(site, 2, args)
			*handler = func(s string) { callback(v, site, fn, s) }
			return nil
		})
	}
	return wrapWidget(methods, e)
}

func wrapContainer(c *fyne.Container) []vm.Value {
	methods := native.NewMethods("container:")
	methods.Method("add", func(_ *vm.VM, args []vm.Value) []vm.Value {
		c.Add(widgetArg("container:add", 2, args))
		c.Refresh()
		return nil
	})
	addActions(methods, map[string]func(){"remove_all": func() {
		c.RemoveAll()
		c.Refresh()
	}})
	return wrapWidget(methods, c)
}
