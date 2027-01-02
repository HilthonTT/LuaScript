package logx

import (
	"os"
	"regexp"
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
	RegisterLogPreload(v)
	for name, value := range globals {
		v.Globals.Set(name, value)
	}
	if err := v.Run(main); err != nil {
		t.Fatal(err)
	}
}

func TestModule(t *testing.T) {
	path := t.TempDir() + "/out.log"
	runScript(t, map[string]vm.Value{"path": path}, `
		local log = require("log")
		local function fails(want, f, ...)
			local ok, err = pcall(f, ...)
			assert(not ok and tostring(err):find(want, 1, true), tostring(err))
		end
		assert(log.get_level() == "info" and log.get_output() == "stderr")
		assert(log.LEVELS.trace == 0 and log.LEVELS.fatal == 5)

		log.set_output(path)
		assert(log.get_output() == path)
		log.debug("hidden")
		log.info("shown", 1, nil, setmetatable({}, { __tostring = function() return "custom" end }))
		log.set_level("WARNING")
		assert(log.get_level() == "warn")
		log.info("hidden")
		log.set_prefix("[app]")
		log.error("bad")
		log.set_prefix()
		log.log("fatal", "does not exit")
		log.set_level(0)
		log.trace("fine")
		log.set_level(3.0)
		log.log("info", "hidden")
		log.close()
		assert(log.get_output() == "stderr")
		log.close()
		log.set_output(path)
		log.warn("appended")
		log.set_output("stdout")
		assert(log.get_output() == "stdout")

		fails("unknown level", log.set_level, "loud")
		fails("out of range", log.set_level, 6)
		fails("out of range", log.set_level, 1.5)
		fails("level must be", log.set_level, {})
		fails("level expected", log.log)
		fails("log.set_output", log.set_output, path .. "/no/such/dir")
	`)

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := regexp.MustCompile(`(?m)^\d{4}-\d\d-\d\dT\d\d:\d\d:\d\d `).ReplaceAllString(string(data), "")
	want := "[INFO] shown\t1\tnil\tcustom\n[ERROR] [app] bad\n[FATAL] does not exit\n[TRACE] fine\n[WARN] appended\n"
	if got != want {
		t.Errorf("log file:\n%s\nwant:\n%s", got, want)
	}
}
