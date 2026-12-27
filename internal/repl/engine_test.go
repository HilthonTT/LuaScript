package repl

import (
	"testing"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

// feed runs each chunk in one session and returns the last one's error.
func feed(t *testing.T, e *engine, chunks ...string) error {
	t.Helper()
	var last error
	for _, src := range chunks {
		is, err := e.compile(src)
		if err != nil {
			t.Fatalf("compile %q: %v", src, err)
		}
		last = e.runMain(is[len(is)-1])
	}
	return last
}

func TestLocalsSurviveChunksAndErrors(t *testing.T) {
	v := vm.New()
	e := newEngine(v)
	err := feed(t, e,
		"local a = 1",
		"local function boom() local x = 5; error('oops') end",
		"boom()",
		"a = a + 1",
		"for i in pairs({1, 2}) do error('in loop') end",
		"a = a + 1",
		"got = a")
	if err != nil {
		t.Fatal(err)
	}
	if got := v.Globals.Get("got"); got != int64(3) {
		t.Errorf("a = %v, want 3", got)
	}
}

// An uncaught error used to leave its frames behind, so tracebacks of later
// chunks still listed them.
func TestErrorUnwindsTheVM(t *testing.T) {
	v := vm.New()
	e := newEngine(v)
	if feed(t, e, "closed = 0", `local function f()
		defer (function() closed = closed + 1 end)()
		error("x")
	end
	f()`) == nil {
		t.Fatal("expected an error")
	}
	if got := v.Globals.Get("closed"); got != int64(1) {
		t.Errorf("deferred calls run = %v, want 1", got)
	}
	want := vm.New()
	if err := feed(t, newEngine(want), "tb = debug and debug.traceback() or ''"); err != nil {
		t.Fatal(err)
	}
	if err := feed(t, e, "tb = debug and debug.traceback() or ''"); err != nil {
		t.Fatal(err)
	}
	if got, want := v.Globals.Get("tb"), want.Globals.Get("tb"); got != want {
		t.Errorf("traceback after an error:\n%v\nin a new session:\n%v", got, want)
	}
}
