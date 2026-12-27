package typecheck

import "testing"

const pairDecl = "local function pair(): (number, number) return 1, 2 end\n"
const addDecl = "local function add(a: number, b: number): number return a + b end\n"

// Correct programs that the checker used to reject.
func TestTrailingCallSuppliesAllItsValues(t *testing.T) {
	expectOK(t, pairDecl+addDecl+"print(add(pair()))")
	expectOK(t, pairDecl+"local function g(): (number, number) return pair() end")
	expectOK(t, addDecl+"local function f(...) return add(...) end")

	one := "local function one(): number return 1 end\n"
	expectErrContains(t, one+addDecl+"print(add(one()))", "expects at least 2")
	expectErrContains(t, one+"local function g(): (number, number) return one() end", "returning 1")
	expectErrContains(t, pairDecl+addDecl+"print(add((pair())))", "expects at least 2")
}

func TestOptionalChainShortCircuitsLaterLinks(t *testing.T) {
	decl := "type P = { q: { r: number, f: (number) -> { z: number } } }\nlocal p: P | nil = nil\n"
	expectOK(t, decl+"print(p?.q.r, p?.q.f(1).z)")
	expectErrContains(t, decl+"local n: number = p?.q.r", "number | nil")
	expectErrContains(t, decl+"print(p.q)", "cannot index")
}

func TestCallbackMayIgnoreArguments(t *testing.T) {
	decl := "local function h(f: (number) -> string): string return f(1) end\n"
	expectOK(t, decl+`print(h(function() return "x" end))`)
	expectErrContains(t, decl+`print(h(function(a: number, b: number) return "x" end))`, "could not be converted")
}

// An assignment hidden in one of these places used to leave a narrowed upvalue
// narrowed across the call that clears it.
func TestHiddenAssignmentEndsNarrowing(t *testing.T) {
	expectErrContains(t, `
		struct S { a: number }
		local x: number? = 1
		impl S
			function clear() x = nil end
		end
		if x then
			S.clear()
			local n: number = x
		end`, "number | nil")
	expectErrContains(t, `
		local x: number? = 1
		local { clear or function() x = nil end } = {}
		if x then
			clear()
			local n: number = x
		end`, "number | nil")
}
