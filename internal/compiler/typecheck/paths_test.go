package typecheck

import "testing"

const pathTypes = `
type Addr = { city: string?, zip: number? }
type P = { name: string?, addr: Addr?, kind: "a" | "b", tag: string | number }
`

func TestFieldNarrowing(t *testing.T) {
	for name, src := range map[string]string{
		"nil guard":    `local function f(p: P): number if p.name ~= nil then return #p.name end return 0 end`,
		"truthiness":   `local function f(p: P): number if p.name then return #p.name end return 0 end`,
		"early return": `local function f(p: P): number if p.name == nil then return 0 end return #p.name end`,
		"assert":       `local function f(p: P): number assert(p.name) return #p.name end`,
		"and":          `local function f(p: P): any return p.name and #p.name end`,
		"type guard":   `local function f(p: P): string if type(p.tag) == "string" then return p.tag end return "" end`,
		"nested": `local function f(p: P): number
			if p.addr and p.addr.city then return #p.addr.city end return 0 end`,
		"string index": `local function f(p: P): number if p["name"] then return #p.name end return 0 end`,
		"write": `local function f(p: P): number
			p.name = "x" return #p.name end`,
		"write a table": `local function f(p: P): any
			p.addr = {} return p.addr.city end`,
		"default": `local function f(p: P): number
			p.name = p.name or "x" return #p.name end`,
		"survives other calls": `local function f(p: P): number
			if p.name then print("x") return #p.name end return 0 end`,
		"survives other fields": `local function f(p: P): number
			if p.name then p.tag = 1 return #p.name end return 0 end`,
		"closure": `local function f(p: P): any
			if p.name then return function(): number return #p.name end end return 0 end`,
		"numeric index write": `local function f(p: P, xs: {number}): number
			if p.name then xs[1] = 2 return #p.name end return 0 end`,
	} {
		t.Run(name, func(t *testing.T) { expectOK(t, pathTypes+src) })
	}
}

func TestFieldNarrowingIsInvalidated(t *testing.T) {
	for name, src := range map[string]string{
		"no guard":       `local function f(p: P): number return #p.name end`,
		"other branch":   `local function f(p: P): number if p.name then return 1 else return #p.name end end`,
		"after the if":   `local function f(p: P): number if p.name then print(1) end return #p.name end`,
		"other variable": `local function f(p: P, q: P): number if p.name then return #q.name end return 0 end`,
		"shadowed":       `local function f(p: P, q: P): number if p.name then local p = q return #p.name end return 0 end`,
		"reassigned": `local function f(p: P, q: P): number
			if p.name then p = q return #p.name end return 0 end`,
		"field cleared": `local function f(p: P): number
			if p.name then p.name = nil return #p.name end return 0 end`,
		"through an alias": `local function f(p: P, q: P): number
			if p.name then q.name = nil return #p.name end return 0 end`,
		"parent replaced": `local function f(p: P, a: Addr): number
			if p.addr and p.addr.city then p.addr = a return #p.addr.city end return 0 end`,
		"dynamic write": `local function f(p: P, k: string): number
			if p.name then p[k] = nil return #p.name end return 0 end`,
		"call that writes": `local function clear(p: P) p.name = nil end
			local function f(p: P): number if p.name then clear(p) return #p.name end return 0 end`,
		"loop": `local function f(p: P): number
			if p.name then while true do local n = #p.name p.name = nil end end return 0 end`,
		"closure": `local function f(p: P): any
			if p.name then
				local g = function(): number return #p.name end
				p.name = nil
				return g
			end return 0 end`,
	} {
		t.Run(name, func(t *testing.T) { expectErrContains(t, pathTypes+src, "# operator expects") })
	}
}
