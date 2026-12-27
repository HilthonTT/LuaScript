package vm

import (
	"strings"
	"testing"
)

// Each script once behaved differently from Lua 5.4 (or from the language
// docs). It leaves its result in the global "got".
var conformanceCases = []struct{ name, src, want string }{
	{"next survives clearing the hash part", `local t = {1, 2, 3, a = 1, b = 2, c = 3}
		for k in pairs(t) do t[k] = nil end
		got = tostring(next(t))`, "nil"},
	{"next rejects an unknown key", `got = select(2, pcall(next, {}, "zz")):match("invalid.*")`, "invalid key to 'next'"},
	{"unpack at maxinteger terminates", `local m = math.maxinteger
		got = select("#", table.unpack({}, m, m))`, "1"},
	{"concat at maxinteger terminates", `local m = math.maxinteger
		got = table.concat({[m] = "x"}, ",", m, m)`, "x"},
	{"ipairs honours __index", `local p = setmetatable({}, {__index = function(_, i) if i <= 3 then return i * 10 end end})
		got = ""
		for _, v in ipairs(p) do got = got .. v .. ";" end`, "10;20;30;"},
	{"table library honours metamethods", `local store = {"b", "a"}
		local p = setmetatable({}, {
			__index = store, __newindex = store, __len = function() return #store end})
		table.insert(p, "c")
		table.sort(p)
		got = table.concat(p, ",") .. "|" .. table.remove(p) .. "|" .. #store`, "a,b,c|c|2"},
	{"generic for calls a callable table", `local it = setmetatable({}, {__call = function(_, _, i) if i < 3 then return i + 1 end end})
		got = ""
		for i in it, nil, 0 do got = got .. i end`, "123"},
	{"generic for closes its fourth value", `local log = {}
		local function iter()
			local i = 0
			return function() i = i + 1; if i <= 3 then return i end end, nil, nil,
				setmetatable({}, {__close = function(_, e) log[#log + 1] = "close:" .. tostring(e) end})
		end
		for i in iter() do log[#log + 1] = i end
		for i in iter() do break end
		pcall(function() for i in iter() do error("x", 0) end end)
		local function r() for i in iter() do return i end end
		r()
		got = table.concat(log, " ")`, "1 2 3 close:nil close:nil close:x close:nil"},
	{"a nil to-be-closed local keeps its slot", `local log = {}
		local function c(n) return setmetatable({}, {__close = function() log[#log + 1] = n end}) end
		do
			local a <close> = c("a")
			do local b <close> = nil end
			log[#log + 1] = "mid"
		end
		got = table.concat(log, ";")`, "mid;a"},
	{"an error in __close replaces the original", `local ok, e = pcall(function()
			local a <close> = setmetatable({}, {__close = function() error("second", 0) end})
			error("first", 0)
		end)
		got = e`, "second"},
	{"coroutine.close reports a failing __close", `local co = coroutine.create(function()
			local a <close> = setmetatable({}, {__close = function() error("bad", 0) end})
			coroutine.yield()
		end)
		coroutine.resume(co)
		local ok, e = coroutine.close(co)
		got = tostring(ok) .. ":" .. tostring(e)`, "false:bad"},
	{"remaining defers run after one fails", `local log = {}
		local function add(s) log[#log + 1] = s end
		pcall(function()
			defer add("last")
			defer error("boom")
			add("body")
		end)
		got = table.concat(log, ",")`, "body,last"},
	{"defers run when a coroutine dies or is closed", `local log = {}
		local function add(s) log[#log + 1] = s end
		coroutine.resume(coroutine.create(function() defer add("died"); error("x") end))
		local co = coroutine.create(function() defer add("closed"); coroutine.yield() end)
		coroutine.resume(co)
		coroutine.close(co)
		got = table.concat(log, ",")`, "died,closed"},
	{"a deferred call sees the varargs", `local n
		local function count(...) n = select("#", ...) end
		local function f(...) defer count(...) end
		f(1, 2, 3)
		got = n`, "3"},
	{"globals honour a metatable on _G", `setmetatable(_G, {__index = function(_, k) return "missing " .. k end})
		local v = nosuch
		setmetatable(_G, nil)
		got = v`, "missing nosuch"},
	{"string.sub and rep accept nil optionals", `got = ("abc"):sub(2, nil) .. ("x"):rep(3, nil)`, "bcxxx"},
	{"%c writes one byte", `got = #string.format("%c", 200)`, "1"},
	{"string precision and width count bytes", `got = #string.format("%.1s", "\xC3\xA9") .. "," .. #string.format("%5s", "\xC3\xA9")`, "1,5"},
	{"%a prints a C-style exponent", `got = string.format("%a", 1.0)`, "0x1p+0"},
	{"gsub looks a table replacement up with __index", `got = (("k"):gsub("k", setmetatable({}, {__index = function(_, k) return k .. "!" end})))`, "k!"},
	{"more than 32 captures is an error", `got = tostring(select(2, pcall(string.match, ("x"):rep(40), ("(x)"):rep(33)))):match("too many captures")`, "too many captures"},
	{"%z matches a NUL", `got = ("a\0b"):find("%z")`, "2"},
	{"math.max compares integers and floats exactly", `got = tostring(math.max(9007199254740992.0, 9007199254740993))`, "9007199254740993"},
	{"math.max rejects a string", `got = tostring(pcall(math.max, "a"))`, "false"},
	{"math.log is exact in base 2 and 10", `got = 0
		for i = 1, 22 do
			if math.log(10.0 ^ i, 10) ~= i or math.log(2.0 ^ i, 2) ~= i then got = got + 1 end
		end`, "0"},
	{"tonumber with a base wraps", `got = tonumber("ffffffffffffffff", 16)`, "-1"},
	{"tonumber overflows to infinity", `got = tostring(tonumber("1e999"))`, "inf"},
	{"tostring honours __name", `got = tostring(setmetatable({}, {__name = "My.Type"})):match("^(.-):")`, "My.Type"},
	{"hex literals wrap to 64 bits", `got = 0x1ffffffffffffffff`, "-1"},
	{"floats may end in a dot", `got = tostring(1.) .. "," .. tostring(1.e2) .. "," .. 1 .. 2`, "1.0,100.0,12"},
	{"invalid UTF-8 bytes survive", "got = #\"\xff\xfe\"", "2"},
	{"a code point escape may go up to 2^31", `got = #"\u{7FFFFFFF}"`, "6"},
	{"form feed and vertical tab are white space", "local\x0cx\x0b= 1 got = x", "1"},
	{"match and interpolation ignore shadowed builtins", `local type, typeof, tostring = 1, 2, 3
		match 5 do
			n: number -> got = ` + "`" + `v={n}` + "`" + `
			_ -> got = "other"
		end`, "v=5"},
	{"try closes captured locals of nested blocks", `local f
		try
			do local x = 1; f = function() return x end; error("other") end
		catch e do
			local a, b, c = 99, 98, 97
		end
		got = f()`, "1"},
	{"match is an ordinary name after a dot, a colon and in tables", `local t = {match = 1}
		got = t.match
		function t.match() return "a" end
		got = got .. t.match()
		function t:match() return "b" end
		got = got .. t:match()`, "1ab"},
}

func TestLua54Conformance(t *testing.T) {
	for _, c := range conformanceCases {
		t.Run(c.name, func(t *testing.T) {
			v := runBounded(t, "--!nocheck\n"+c.src)
			if got := ToString(v.Globals.Get("got")); got != c.want {
				t.Errorf("got %q, want %q\nsource:\n%s", got, c.want, c.src)
			}
		})
	}
}

// A line number must stay right after a string that spans lines.
func TestLinesCountedInsideStrings(t *testing.T) {
	for _, c := range []struct{ name, src, want string }{
		{"escaped newline", "local s = \"a\\\nb\"\nerror('x')", ":3: x"},
		{"skipped space", "local s = \"a\\z\n  b\"\nerror('x')", ":3: x"},
		{"interpolation", "local s = `a\n{error('x')}`", ":2: x"},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := runErr(t, c.src); !strings.Contains(got, c.want) {
				t.Errorf("error = %q, want it to contain %q", got, c.want)
			}
		})
	}
}
