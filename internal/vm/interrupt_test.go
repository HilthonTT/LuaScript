package vm

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hilthontt/luascript/v3/internal/compiler"
)

func TestInterruptStopsEveryLoop(t *testing.T) {
	for name, src := range map[string]string{
		"while":      `while true do end`,
		"repeat":     `repeat until false`,
		"for":        `for i = 1, math.huge do end`,
		"float for":  `for i = 1.0, math.huge do end`,
		"generic":    `for _ in function() return 1 end do end`,
		"goto":       `::top:: goto top`,
		"recursion":  `local function f() return f() end while true do pcall(f) end`,
		"pcall":      `while true do pcall(function() while true do end end) end`,
		"try":        `while true do try while true do end catch do end end`,
		"coroutine":  `local co = coroutine.wrap(function() while true do end end) co()`,
		"sort":       `while true do table.sort({ 3, 2, 1 }, function(a, b) return a < b end) end`,
		"deferred":   `defer (function() while true do end end)() while true do end`,
		"to close":   `local x <close> = setmetatable({}, { __close = function() while true do end end }) while true do end`,
		"metamethod": `local t = setmetatable({}, { __index = function(t, k) return t[k + 1] end }) while true do pcall(function() return t[1] end) end`,
	} {
		t.Run(name, func(t *testing.T) {
			chunk, _, err := compiler.CompileFile(src, nil)
			if err != nil {
				t.Fatal(err)
			}
			v := New()
			ctx, cancel := context.WithTimeoutCause(t.Context(), 20*time.Millisecond, context.DeadlineExceeded)
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- v.RunContext(ctx, chunk) }()
			select {
			case err := <-done:
				if err == nil || !strings.Contains(err.Error(), "script:1: context deadline exceeded") {
					t.Errorf("err = %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("the script kept running")
			}
			after, _, _ := compiler.CompileFile(`x = 0 for i = 1, 3 do x = x + i end`, nil)
			if err := v.Run(after); err != nil || v.Globals.Get("x") != int64(6) {
				t.Errorf("the VM is not usable afterwards: %v", err)
			}
		})
	}
}

func TestInterruptEndsSleep(t *testing.T) {
	v := New()
	v.Globals.Set("sleep", &GoFunc{Name: "sleep", Fn: func(v *VM, _ []Value) []Value {
		v.Sleep(time.Minute)
		return nil
	}})
	chunk, _, err := compiler.CompileFile(`sleep()`, nil)
	if err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(20*time.Millisecond, func() { v.Interrupt("enough"); v.Interrupt("ignored") })
	start := time.Now()
	if err := v.Run(chunk); err == nil || !strings.Contains(err.Error(), "enough") {
		t.Errorf("err = %v", err)
	}
	if time.Since(start) > 10*time.Second {
		t.Error("Sleep was not cut short")
	}
}
