package ui

import (
	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterUIPreload(v *vm.VM) { native.Preload(v, "ui", newUI) }
