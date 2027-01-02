package compression

import (
	"testing"

	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func runScript(t *testing.T, globals map[string]vm.Value, src string) {
	t.Helper()
	main, _, err := compiler.CompileFile(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	v := vm.New()
	RegisterCompressionPreload(v)
	for name, value := range globals {
		v.Globals.Set(name, value)
	}
	if err := v.Run(main); err != nil {
		t.Fatal(err)
	}
}

func TestModule(t *testing.T) {
	runScript(t, nil, `
		local c = require("compression")
		local function fails(want, f, ...)
			local ok, err = pcall(f, ...)
			assert(not ok and tostring(err):find(want, 1, true), tostring(err))
		end
		local all = {}
		for i = 0, 255 do all[i + 1] = string.char(i) end
		local samples = { "", "a", "aaaa", "hello world", table.concat(all), ("abc"):rep(5000) }

		for _, name in ipairs({ "gzip", "zlib", "deflate" }) do
			local encode, decode = c[name .. "_encode"], c[name .. "_decode"]
			for _, s in ipairs(samples) do
				for _, level in ipairs({ -2, 0, 1, 9 }) do
					assert(decode(encode(s, level)) == s, name)
				end
				assert(decode(encode(s)) == s, name)
			end
			assert(#encode(samples[6]) < 500)
			fails("level 10 out of range", encode, "x", 10)
			fails(name .. "_decode", decode, "not compressed")
		end
		for _, s in ipairs(samples) do
			assert(c.rle_decode(c.rle_encode(s)) == s)
			assert(c.decode(c.encode(s)) == s)
		end
		fails("truncated literal run", c.rle_decode, "\5ab")
		fails("truncated repeat run", c.rle_decode, "\200")

		local counts = c.symbol_count("abbccc")
		assert(#counts == 3 and counts[1][1] == "a" and counts[1][2] == 1 and counts[3][1] == "c" and counts[3][2] == 3)
		local codes = {}
		for _, pair in ipairs(c.codes("abbccc")) do codes[pair[1]] = pair[2] end
		assert(#codes.c == 1 and #codes.a == 2 and #codes.b == 2 and codes.a ~= codes.b)
		assert(#c.codes("") == 0 and c.encode("aaa").bits == "000")

		fails("missing string field 'bits'", c.decode, {})
		fails("missing table field 'codes'", c.decode, { bits = "" })
		fails("is not '0' or '1'", c.decode, { bits = "2", codes = {} })
		fails("did not match any code", c.decode, { bits = "1", codes = { { "a", "0" } } })
		fails("codes[1] is not a", c.decode, { bits = "", codes = { 1 } })
		fails("codes[1][1] is not a string", c.decode, { bits = "", codes = { { 1, "0" } } })
		fails("codes[1][2] is not a string", c.decode, { bits = "", codes = { { "a", 0 } } })
		fails("must be a single byte", c.decode, { bits = "", codes = { { "ab", "0" } } })
	`)
}
