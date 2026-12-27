//go:build !luascript_ui

package ui

import (
	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

// stubFunctions mirrors the module surface of the Fyne build (ui_fyne.go), so
// require("ui") resolves in every build and a script can feature-test with
// ui.supported. Only calling into the GUI raises.
var stubFunctions = []string{
	"new_window", "new_label", "new_button", "new_entry",
	"new_vbox", "new_hbox", "run", "quit",
}

func newUI() *vm.Table {
	methods := native.NewMethods("ui:")
	for _, name := range stubFunctions {
		methods.Add(name, func(*vm.VM, []vm.Value) []vm.Value {
			panic(vm.Errorf("ui.%s: this luascript was built without -tags luascript_ui, so the Fyne-backed GUI is unavailable (check ui.supported first)", name))
		})
	}
	mod := methods.Module("0.1.0")
	mod.Set("supported", false)
	return mod.Table
}
