package dataframe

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
	RegisterDataFramePreload(v)
	for name, value := range globals {
		v.Globals.Set(name, value)
	}
	if err := v.Run(main); err != nil {
		t.Fatal(err)
	}
}

func TestModule(t *testing.T) {
	runScript(t, map[string]vm.Value{"path": t.TempDir() + "/t.csv"}, `
		local dataframe = require("dataframe")
		local function fails(want, f, ...)
			local ok, err = pcall(f, ...)
			assert(not ok and tostring(err):find(want, 1, true), tostring(err))
		end
		local function list(t) return table.concat(t, ",") end

		local df = dataframe.from_rows({
			{ city = "Ghent" }, { city = "Liege" }, { city = "Ghent" }, { city = "Arlon" },
		}):with_column("n", function(r) return #r.city end):with_column("k", function(r) return r.city == "Ghent" and 10 or 20 end)
		assert(list(df:columns()) == "city,n,k" and df:nrows() == 4 and df:ncols() == 3)
		local rows, cols = df:shape()
		assert(rows == 4 and cols == 3)
		assert(df:row(2).city == "Liege" and #df:rows() == 4 and list(df:col("k")) == "10,20,10,20")
		assert(list(df:head(1):col("city")) == "Ghent" and list(df:tail(1):col("city")) == "Arlon")
		assert(df:head():nrows() == 4 and df:head(99):nrows() == 4 and df:head(0):nrows() == 0)
		assert(list(df:select({ "k", "city" }):columns()) == "k,city" and list(df:drop({ "n" }):columns()) == "city,k")
		assert(list(df:rename({ k = "key" }):columns()) == "city,n,key")
		assert(df:filter(function(r) return r.k > 10 end):nrows() == 2)
		assert(list(df:sort("city"):col("city")) == "Arlon,Ghent,Ghent,Liege")
		assert(list(df:sort("city", true):col("city")) == "Liege,Ghent,Ghent,Arlon")
		assert(list(df:with_column("n", function() return 1 end):col("n")) == "1,1,1,1" and df:col("n")[1] == 5)

		local values = dataframe.from_rows({ { g = "a", v = 1 }, { g = "b", v = 5 }, { g = "a", v = 3 }, { g = "a", v = 8 } })
		for agg, want in pairs({ sum = 12, mean = 4, avg = 4, min = 1, max = 8, median = 3, count = 3, first = 1, last = 8 }) do
			local by = values:group_by("g", { v = agg })
			assert(list(by:col("g")) == "a,b" and by:col("v_" .. agg)[1] == want, agg)
		end
		local spread = values:group_by("g", { v = "var" }):col("v_var")[1]
		assert(math.abs(values:group_by("g", { v = "std" }):col("v_std")[1] ^ 2 - spread) < 1e-9)

		local stats = values:describe()
		assert(list(stats:columns()) == "statistic,v" and stats:row(1).v == 4 and stats:row(2).v == 4.25)
		assert(stats:row(4).v == 1 and stats:row(6).v == 4 and stats:row(8).v == 8)

		assert(list(df:to_table().city) == "Ghent,Liege,Ghent,Arlon")
		assert(values:head(2):to_csv() == "g,v\na,1\nb,5\n")
		values:to_csv(path)
		local back = dataframe.from_csv(path)
		assert(back:nrows() == 4 and back:row(4).v == 8)
		assert(dataframe.from_csv(path, { numbers = false }):row(4).v == "8")
		assert(tostring(values:head(1)) == "g  v\n-  -\na  1")
		assert(tostring(dataframe.new({})) == "DataFrame(empty)" and dataframe.from_rows({}):nrows() == 0)
		assert(dataframe.new({ x = { 1, 2 } }):nrows() == 2)

		fails("has 1 rows, expected 2", dataframe.new, { x = { 1, 2 }, y = { 1 } })
		fails("column names must be strings", dataframe.new, { { 1 } })
		fails("must be an array", dataframe.new, { x = 1 })
		fails("row 1 must be a table", dataframe.from_rows, { 1 })
		fails("row 2 must be a table", dataframe.from_rows, { {}, 1 })
		fails("from_csv", dataframe.from_csv, path .. ".missing")
		fails("out of range [1, 4]", df.row, df, 5)
		fails("nope", df.col, df, "nope")
		fails("nope", df.sort, df, "nope")
		fails("nope", df.select, df, { "nope" })
		fails("two columns would be named", df.rename, df, { k = "city" })
		fails("must be a function", df.filter, df, 1)
		fails("unknown aggregation", df.group_by, df, "city", { n = "mode" })
		fails("must be a string", df.group_by, df, "city", { n = 1 })
	`)
}
