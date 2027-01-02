package uuid

import (
	"testing"

	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func runScript(t *testing.T, globals map[string]vm.Value, src string) {
	t.Helper()
	main, _, err := compiler.CompileFile(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	v := vm.New()
	RegisterUUIDPreload(v)
	for name, value := range globals {
		v.Globals.Set(name, value)
	}
	if err := v.Run(main); err != nil {
		t.Fatal(err)
	}
}

func TestModule(t *testing.T) {
	runScript(t, nil, `
		local uuid = require("uuid")
		local seen = {}
		for i = 1, 1000 do
			local id = uuid.v4()
			assert(#id == 36 and id:sub(15, 15) == "4" and id:sub(20, 20):find("[89ab]"), id)
			assert(uuid.is_valid(id) and uuid.is_valid(id:upper()) and not seen[id])
			seen[id] = true
		end
		for _, bad in ipairs({ "", "x", "123e4567-e89b-12d3-a456-426614174000", "123e4567-e89b-42d3-c456-426614174000",
			"123e4567e89b42d3a456426614174000", "123e4567-e89b-42d3-a456-4266141740001", " 123e4567-e89b-42d3-a456-426614174000" }) do
			assert(not uuid.is_valid(bad), bad)
		end
		assert(uuid.is_valid("123e4567-e89b-42d3-a456-426614174000"))
		assert(not pcall(uuid.is_valid, 1 == 1))
	`)
}
