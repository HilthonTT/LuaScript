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

func TestOnlyDeclaredModuleFieldsLimitAssignments(t *testing.T) {
	t.Setenv("LUASCRIPT_NOCACHE", "1")
	dir := t.TempDir()
	for name, src := range map[string]string{
		"inferred": "local M = { level = 1, name = \"a\" }\nfunction M.run(a) return a end\nreturn M\n",
		"declared": "type Config = { level: number }\nlocal M: Config = { level = 1 }\nreturn M\n",
		"nested":   "type Config = { level: number }\nlocal cfg: Config = { level = 1 }\nreturn { cfg = cfg }\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".lsc"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for src, ok := range map[string]bool{
		`local m = require("inferred") m.level = "high" m.name = nil m.level = {} m.run = nil`: true,
		`local m = require("declared") m.level = 2`:                                            true,
		`local m = require("declared") m.level = "high"`:                                       false,
		`local m = require("nested") m.cfg = nil`:                                              true,
		`local m = require("nested") m.cfg.level = "high"`:                                     false,
	} {
		v := New()
		v.AddScriptDir(dir)
		if _, err := v.CompileFile("main.lsc", src); (err == nil) != ok {
			t.Errorf("%s: err = %v, want success %v", src, err, ok)
		}
	}
}
