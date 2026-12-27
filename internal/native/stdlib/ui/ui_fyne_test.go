//go:build luascript_ui

package ui

import (
	"testing"

	"fyne.io/fyne/v2/widget"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

// An error in a callback unwound through Fyne's event loop.
func TestCallbackErrorsAreContained(t *testing.T) {
	b := widget.NewButton("x", nil)
	button := wrapButton(b)[0].(*vm.Table)
	onClick := button.Metatable().Get("__index").(*vm.Table).Get("on_click").(*vm.GoFunc)
	onClick.Fn(vm.New(), []vm.Value{button, &vm.GoFunc{Name: "boom", Fn: func(*vm.VM, []vm.Value) []vm.Value {
		panic(vm.Errorf("boom"))
	}}})
	b.OnTapped()
}
