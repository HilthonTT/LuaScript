package vm

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileFileSeesModulesAndCacheFollowsThem(t *testing.T) {
	t.Setenv("LUASCRIPT_CACHE_DIR", t.TempDir())
	t.Setenv("LUASCRIPT_NOCACHE", "")
	dir := t.TempDir()
	module := filepath.Join(dir, "mod.lsc")
	write := func(result string) {
		src := "local M = {}\nfunction M.f(): " + result + " return nil :: any end\nreturn M\n"
		if err := os.WriteFile(module, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	compile := func() error {
		v := New()
		v.AddScriptDir(dir)
		_, err := v.CompileFile("main.lsc", "local m = require(\"mod\")\nlocal n: number = m.f()\n")
		return err
	}

	write("number")
	for range 2 {
		if err := compile(); err != nil {
			t.Fatalf("matching module: %v", err)
		}
	}
	write("string")
	if err := compile(); err == nil || !strings.HasPrefix(err.Error(), "main.lsc:2: ") {
		t.Errorf("changed module: err = %v, want a type error at main.lsc:2", err)
	}

	v := New()
	v.AddScriptDir(dir)
	v.Globals.Get("package").(*Table).Get("preload").(*Table).Set("mod", &GoFunc{Name: "mod"})
	if _, err := v.CompileFile("main.lsc", "local n: number = require(\"mod\").f()"); err != nil {
		t.Errorf("a preloaded module was typed from the file it hides: %v", err)
	}
}
