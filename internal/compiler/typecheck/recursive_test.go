package typecheck

import "testing"

func TestRecursiveAliases(t *testing.T) {
	for name, src := range map[string]string{
		"list": `
			type Node = { value: number, next: Node? }
			local n: Node = { value = 1, next = { value = 2, next = nil } }
			local v: number = n.value`,
		"forward reference": `
			type A = { b: B }
			type B = { n: number }
			local a: A = { b = { n = 1 } }`,
		"mutual": `
			type Tree = { kids: Forest }
			type Forest = { [number]: Tree }
			local t: Tree = { kids = { { kids = {} } } }`,
		"union": `
			type Json = nil | boolean | number | string | { [string]: Json }
			local j: Json = { a = 1, b = { c = "x" } }`,
		"function": `
			type Visit = (Visit) -> number
			local function f(v: Visit): number return v(v) end`,
		"through an optional alias": `
			type A = { x: B, y: number }
			type B = A?
			local a: A = { x = nil, y = 1 }
			local b: A = { x = a, y = 2 }`,
		"struct": `
			struct Node { value: number, next: Node? }
			local n = Node({ value = 1, next = Node({ value = 2 }) })
			local v: number = n.value`,
		"generic": `
			type List<T> = { value: T, next: List<T>? }
			local l: List<number> = { value = 1, next = { value = 2 } }
			local v: number = l.value`,
		"generic struct": `
			struct Node<T> { value: T, next: Node<T>? }
			local n = Node({ value = 1 })`,
		"generic function": `
			type List<T> = { value: T, next: List<T>? }
			local function head<T>(l: List<T>): T return l.value end
			local l: List<number> = { value = 1 }
			local v: number = head(l)`,
		"structurally equal": `
			type A = { next: A? }
			type B = { next: B? }
			local a: A = { next = nil }
			local b: B = a`,
	} {
		t.Run(name, func(t *testing.T) { expectOK(t, src) })
	}
}

func TestRecursiveAliasErrors(t *testing.T) {
	const list = "type List<T> = { value: T, next: List<T>? }\n"
	for name, tc := range map[string]struct{ src, want string }{
		"nested field": {`
			type Node = { value: number, next: Node? }
			local n: Node = { value = 1, next = { value = "x" } }`, `next.value`},
		"union": {`
			type Json = number | { [string]: Json }
			local j: Json = { a = { b = true } }`, `could not be converted`},
		"itself":    {`type A = A`, `only in terms of itself`},
		"optional":  {`type A = B?` + "\n" + `type B = A | number`, `only in terms of itself`},
		"unknown":   {`type A = { next: Missing? }`, `unknown type "Missing"`},
		"different": {"type A = { n: number, next: A? }\ntype B = { n: string, next: B? }\nlocal a: A = { n = 1 }\nlocal b: B = a", `"A" could not be converted into "B"`},
		"generic": {list + `
			local l: List<number> = { value = 1, next = { value = "x" } }`, `next.value`},
		"generic result": {list + `
			local function tail<T>(l: List<T>): List<T>? return l.next end
			local l: List<number> = { value = 1 }
			local s: string = tail(l)`, `could not be converted into "string"`},
		"parameter out of scope": {"type Box<T> = { a: A, v: T }\ntype A = { t: T }\nlocal b: Box<number> = nil", `unknown type "T"`},
	} {
		t.Run(name, func(t *testing.T) { expectErrContains(t, tc.src, tc.want) })
	}
}
