package iox_test

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
	"github.com/hilthontt/luascript/v3/internal/native/stdlib/iox"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func runIO(t *testing.T, src string) *vm.VM {
	t.Helper()
	chunks, err := compiler.CompileToInstructions(src, parser.NormalMode)
	if err != nil {
		t.Fatalf("compile error: %v\nsource:\n%s", err, src)
	}
	v := vm.New()
	iox.RegisterIOPreload(v)
	if err := v.Run(chunks[0]); err != nil {
		t.Fatalf("vm error: %v\nsource:\n%s", err, src)
	}
	return v
}

func TestReadsAndSeeksAgree(t *testing.T) {
	v := runIO(t, `
		local io = require("io")
		local f = io.tmpfile()
		f:write("abc\ndef\nghi\n")
		f:seek("set", 0)
		f:read("l")
		at = f:seek()                  -- the read buffer used to count as consumed
		f:seek("cur", 1)
		rest = f:read("l")
		f:write("XYZ")                 -- lands after what was read, not at the end
		f:seek("set", 0)
		all = f:read("a")
		eof = f:read(0)
		f:seek("set", 0)
		zero = f:read(0)
		f:close()
	`)
	for name, want := range map[string]vm.Value{
		"at": int64(4), "rest": "ef", "all": "abc\ndef\nXYZ\n", "eof": nil, "zero": "",
	} {
		if got := v.Globals.Get(name); got != want {
			t.Errorf("%s = %#v, want %#v", name, got, want)
		}
	}
}

func TestReadNumbers(t *testing.T) {
	v := runIO(t, `
		local io = require("io")
		local f = io.tmpfile()
		f:write("0x1F 5-3 99999999999999999999 1.5e2 nope")
		f:seek("set", 0)
		a, b, c, d, e, bad = f:read("n", "n", "n", "n", "n", "n")
		f:close()
	`)
	for name, want := range map[string]vm.Value{
		"a": int64(31), "b": int64(5), "c": int64(-3), "d": 1e20, "e": 150.0, "bad": nil,
	} {
		if got := v.Globals.Get(name); got != want {
			t.Errorf("%s = %#v, want %#v", name, got, want)
		}
	}
}

func TestDefaultStreamsKeepIdentityAndReportErrors(t *testing.T) {
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "ro.txt"))
	if err := os.WriteFile(path, []byte("1\n2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	v := runIO(t, fmt.Sprintf(`
		local io = require("io")
		same = io.output() == io.stdout and io.input() == io.stdin
		local ro = io.open(%q, "r")
		io.output(ro)
		ok, err = io.write("x")
		io.output(io.stdout)
		ro:close()
		sum = 0
		for n in io.lines(%q, "n") do sum = sum + n end
	`, path, path))
	if v.Globals.Get("same") != true {
		t.Error("io.output() and io.input() must return the same handles as io.stdout and io.stdin")
	}
	if v.Globals.Get("ok") != nil || v.Globals.Get("err") == nil {
		t.Errorf("io.write to a read-only file = %v, %v; want nil and a message", v.Globals.Get("ok"), v.Globals.Get("err"))
	}
	if got := v.Globals.Get("sum"); got != int64(3) {
		t.Errorf("io.lines(path, \"n\") summed to %v, want 3", got)
	}
}

func TestTmpfileIsRemoved(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TMP", dir)
	t.Setenv("TEMP", dir)
	runIO(t, `
		local f = require("io").tmpfile()
		f:write("x")
		f:close()
	`)
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Errorf("tmpfile left %v behind", left)
	}
}

func TestFileHandleClosesOnToBeClosedVariable(t *testing.T) {
	path := filepath.ToSlash(filepath.Join(t.TempDir(), "data.txt"))
	v := runIO(t, fmt.Sprintf(`
		local io = require("io")
		local path = %q
		do
			local f <close> = io.open(path, "w")
			f:write("hello")
			held = f
		end
		_, closedMsg = held:write("again")
		do
			local f <close> = io.open(path, "r")
			content = f:read("a")
			f:close() -- explicit close first: __close must not raise afterwards
		end
		reached = true
	`, path))
	if got := v.Globals.Get("content"); got != "hello" {
		t.Fatalf("content = %v, want hello", got)
	}
	if got := v.Globals.Get("closedMsg"); got != "file is closed" {
		t.Fatalf("write after scope exit = %v, want \"file is closed\"", got)
	}
	if v.Globals.Get("reached") != true {
		t.Fatal("script did not finish")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
}
