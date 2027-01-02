package vm

import (
	"runtime"
	"testing"
	"time"

	"github.com/hilthontt/luascript/v3/internal/compiler"
)

func settledGoroutines(v *VM, limit int) int {
	n := 0
	for range 100 {
		runtime.GC()
		time.Sleep(2 * time.Millisecond)
		v.reapCoroutines()
		if n = runtime.NumGoroutine(); n <= limit {
			break
		}
	}
	return n
}

func TestDroppedCoroutinesAreCollected(t *testing.T) {
	before := runtime.NumGoroutine()
	v := run(t, `
		closed, deferred = 0, 0
		for i = 1, 500 do
			local co = coroutine.create(function(a)
				local x <close> = setmetatable({}, { __close = function() closed = closed + 1 end })
				defer (function() deferred = deferred + 1 end)()
				pcall(function()
					try
						coroutine.yield(a)
					catch e do
						closed = closed + 1000
					end
				end)
			end)
			coroutine.resume(co, i)
			coroutine.wrap(function() coroutine.yield() end)()
		end
		kept = coroutine.create(function() local got = coroutine.yield(1) return got end)
		coroutine.resume(kept)
	`)
	if n := settledGoroutines(v, before+1); n > before+5 {
		t.Errorf("%d goroutines remain of %d at the start", n, before)
	}
	runMore(t, v, `
		assert(closed == 0 and deferred == 0, "cleanup ran for a collected coroutine")
		local ok, got = coroutine.resume(kept, "still here")
		assert(ok and got == "still here" and coroutine.status(kept) == "dead")
		assert(coroutine.running())
	`)
}

func TestReapingInsideACoroutine(t *testing.T) {
	v := run(t, `
		local function gen() return coroutine.wrap(function() for i = 1, 3 do coroutine.yield(i) end end) end
		outer = coroutine.wrap(function()
			for i = 1, 50 do gen()() coroutine.yield(i) end
		end)
		for i = 1, 25 do outer() end
	`)
	runtime.GC()
	time.Sleep(10 * time.Millisecond)
	runMore(t, v, `for i = 26, 50 do assert(outer() == i) end`)
}

func runMore(t *testing.T, v *VM, src string) {
	t.Helper()
	chunk, _, err := compiler.CompileFile(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := v.Run(chunk); err != nil {
		t.Fatal(err)
	}
}
