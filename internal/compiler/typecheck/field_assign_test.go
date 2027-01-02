package typecheck

import "testing"

const fieldTypes = `
type Addr = { city: string, zip: number? }
type P = { age: number, name: string?, kind: "a" | "b", addr: Addr, tags: {string}, by: {[string]: number}, f: (number) -> string }
struct S { n: number, next: S? }
`

func TestFieldAssignment(t *testing.T) {
	for name, src := range map[string]string{
		"same type":      `local function f(p: P) p.age = 2 p["age"] = 3 p.age += 1 p.kind = "b" end`,
		"optional":       `local function f(p: P) p.name = nil p.addr.zip = nil p.name = "x" end`,
		"any":            `local function f(p: P, x) p.age = x p.addr = x p.f = x end`,
		"table":          `local function f(p: P) p.addr = { city = "x" } p.tags = {} end`,
		"function":       `local function f(p: P) p.f = function(n) return "x" end p.f = tostring end`,
		"delete entries": `local function f(p: P, k: string) p.tags[#p.tags] = nil p.by[k] = nil p.by.x = nil end`,
		"entries":        `local function f(p: P, k: string) p.tags[1] = "x" p.by[k] = 1 p.by.x = 1 p.by[k] += 1 end`,
		"any key":        `local function f(p: P, k) p.tags[k] = "x" p.by[k] = 1 end`,
		"optional entry": `local function f(p: P, n: number?) p.by.x = n end`,
		"narrowed":       `local function f(p: P) if p.name then p.name = nil end end`,
		"swap":           `local function f(p: P, q: P) p.age, q.age = q.age, p.age end`,
		"struct":         `local s = S{ n = 1 } s.n = 2 s.next = S{ n = 3 } s.next = nil`,
		"generic":        "type Box<T> = { v: T }\nlocal b: Box<number> = { v = 1 } b.v = 2",
		"type variable":  "type Box<T> = { v: T }\nlocal function set<T>(b: Box<T>, v: T) b.v = v end",
		"untyped table":  `local t = { a = 1 } t.a = "x" t.b = 2 t[1] = {}`,
		"empty type":     `local t: {} = {} t[1] = "x"`,
		"library":        `string.upper = nil math.pi = "x" local os = require("os") os.getenv = nil`,
		"method":         `impl S function m(self) end end local s = S{ n = 1 } s.m = nil`,
		"dynamic field":  `local function f(p: P, k: string) p[k] = 1 end`,
	} {
		t.Run(name, func(t *testing.T) { expectOK(t, fieldTypes+src) })
	}
}

func TestFieldAssignmentMismatch(t *testing.T) {
	for name, src := range map[string]string{
		"field":             `local function f(p: P) p.age = "x" end`,
		"string index":      `local function f(p: P) p["age"] = "x" end`,
		"nil":               `local function f(p: P) p.age = nil end`,
		"optional value":    `local function f(p: P, n: number?) p.age = n end`,
		"literal":           `local function f(p: P) p.kind = "c" end`,
		"nested":            `local function f(p: P) p.addr.city = 1 end`,
		"table":             `local function f(p: P) p.addr = "x" end`,
		"function":          `local function f(p: P) p.f = function(s: string): string return s end end`,
		"array entry":       `local function f(p: P) p.tags[1] = 2 end`,
		"map entry":         `local function f(p: P, k: string) p.by[k] = "x" end`,
		"map field":         `local function f(p: P) p.by.x = "x" end`,
		"second target":     `local function f(p: P) local a a, p.age = 1, "x" end`,
		"missing value":     `local function f(p: P) local a a, p.age = 1 end`,
		"narrowed optional": `local function f(p: P) if p.name then p.name = 1 end end`,
		"struct":            `local s = S{ n = 1 } s.n = "x"`,
		"self":              `impl S function m(self) self.n = "x" end end`,
		"intersection":      "type A = P & { extra: number }\nlocal function f(a: A) a.extra = \"x\" end",
		"rest":              `local function f(xs: {number}) local [a, ...rest] = xs rest[1] = "x" end`,
		"generic":           "type Box<T> = { v: T }\nlocal b: Box<number> = { v = 1 } b.v = \"x\"",
	} {
		t.Run(name, func(t *testing.T) { expectErrContains(t, fieldTypes+src, "could not be converted into") })
	}
	expectErrContains(t, fieldTypes+`local function f(p: P, id: number) p.by.x = {} end`, "could not be converted")
	expectErrContains(t, "local m: {[string]: { n: number }} = {}\nm[\"a b\"] = { n = \"x\" }", "could not be converted")
}
