package csv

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
	RegisterCSVPreload(v)
	for name, value := range globals {
		v.Globals.Set(name, value)
	}
	if err := v.Run(main); err != nil {
		t.Fatal(err)
	}
}

func TestModule(t *testing.T) {
	runScript(t, map[string]vm.Value{"path": t.TempDir() + "/t.csv"}, `
		local csv = require("csv")
		local function fails(want, f, ...)
			local ok, err = pcall(f, ...)
			assert(not ok and tostring(err):find(want, 1, true), tostring(err))
		end

		local rows = csv.parse("a,b\n1,2.5\n")
		assert(#rows == 2 and rows[2][1] == "1")
		rows = csv.parse("\u{feff}name;n\nAda;1\nBob\n", { header = true, numbers = true, delimiter = ";" })
		assert(#rows == 2 and rows[1].name == "Ada" and rows[1].n == 1 and rows[2].n == "")
		assert(#csv.parse("") == 0 and #csv.parse("", { header = true }) == 0)

		assert(csv.stringify({ { 1, "x,y" }, { true, 'q"q' } }) == '1,"x,y"\ntrue,"q""q"\n')
		local columns = { "b", "a" }
		assert(csv.stringify({ { a = 1, b = 2 }, { a = 3 } }, { header = true, columns = columns }) == "b,a\n2,1\n,3\n")

		csv.write(path, { { a = 1, b = "two\nlines" } }, { header = true, columns = columns })
		local back = csv.read(path, { header = true, numbers = true })
		assert(#back == 1 and back[1].a == 1 and back[1].b == "two\nlines")

		fails("csv.parse", csv.parse, 'a,"b')
		fails("single character", csv.parse, "a", { delimiter = "::" })
		fails("columns is required", csv.stringify, {}, { header = true })
		fails("columns[1] must be a string", csv.stringify, {}, { header = true, columns = { 1 } })
		fails("row 2 must be an array", csv.stringify, { {}, 1 })
		fails("row 1 must be a table", csv.stringify, { 1 }, { header = true, columns = columns })
		fails("csv.read", csv.read, path .. ".missing")
	`)
}
