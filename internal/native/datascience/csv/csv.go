package csv

import (
	encodingcsv "encoding/csv"
	"os"
	"strconv"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterCSVPreload(v *vm.VM) {
	native.Preload(v, "csv", newCSV)
}

func newCSV() *vm.Table {
	methods := native.NewMethods("csv:")

	decode := func(site, text string, o options) []vm.Value {
		grid, err := Parse(text, o.delim)
		native.Must(site, err)
		return []vm.Value{gridToTable(grid, o)}
	}
	encode := func(site string, data *vm.Table, o options) string {
		text, err := Stringify(tableToGrid(site, data, o), o.delim)
		native.Must(site, err)
		return text
	}

	methods.Add("parse", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return decode("csv.parse", vm.StringArg("csv.parse", 1, args), readOpts(args, 2))
	})
	methods.Add("stringify", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{encode("csv.stringify", vm.TableArg("csv.stringify", 1, args), readOpts(args, 2))}
	})
	methods.Add("read", func(_ *vm.VM, args []vm.Value) []vm.Value {
		path := vm.StringArg("csv.read", 1, args)
		o := readOpts(args, 2)
		b, err := os.ReadFile(path)
		native.Must("csv.read", err)
		return decode("csv.read", string(b), o)
	})
	methods.Add("write", func(_ *vm.VM, args []vm.Value) []vm.Value {
		path := vm.StringArg("csv.write", 1, args)
		text := encode("csv.write", vm.TableArg("csv.write", 2, args), readOpts(args, 3))
		native.Must("csv.write", os.WriteFile(path, []byte(text), 0o644))
		return nil
	})
	return methods.Module("0.1.0").Table
}

// Parse splits CSV text into rows, which may differ in length. The byte order
// mark spreadsheets write is not part of the first header.
func Parse(text string, delim rune) ([][]string, error) {
	r := encodingcsv.NewReader(strings.NewReader(strings.TrimPrefix(text, "\ufeff")))
	r.Comma = delim
	r.FieldsPerRecord = -1
	return r.ReadAll()
}

func Stringify(grid [][]string, delim rune) (string, error) {
	var sb strings.Builder
	w := encodingcsv.NewWriter(&sb)
	w.Comma = delim
	err := w.WriteAll(grid)
	return sb.String(), err
}

// Cell converts field text to a value: a number if asked and possible.
func Cell(s string, numbers bool) vm.Value {
	if numbers {
		if i, err := strconv.ParseInt(s, 10, 64); err == nil {
			return i
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
	}
	return s
}

// Text is the field text for a value; a missing one is an empty field.
func Text(v vm.Value) string {
	if v == nil {
		return ""
	}
	return vm.ToString(v)
}

type options struct {
	header  bool
	numbers bool
	delim   rune
	columns []string
}

func readOpts(args []vm.Value, n int) options {
	o := options{delim: ','}
	t, ok := native.Arg(args, n).(*vm.Table)
	if !ok {
		return o
	}
	o.header = vm.IsTruthy(t.Get("header"))
	o.numbers = vm.IsTruthy(t.Get("numbers"))
	if s, ok := t.Get("delimiter").(string); ok {
		d := []rune(s)
		if len(d) != 1 {
			panic(vm.Errorf("csv: delimiter must be a single character, got %q", s))
		}
		o.delim = d[0]
	}
	if cols, ok := t.Get("columns").(*vm.Table); ok {
		o.columns = make([]string, cols.Len())
		for i := range o.columns {
			if o.columns[i], ok = cols.Get(int64(i + 1)).(string); !ok {
				panic(vm.Errorf("csv: opts.columns[%d] must be a string", i+1))
			}
		}
	}
	return o
}

func gridToTable(grid [][]string, o options) *vm.Table {
	var header []string
	if o.header && len(grid) > 0 {
		header, grid = grid[0], grid[1:]
	}
	rows := make([]*vm.Table, len(grid))
	for i, row := range grid {
		rec := vm.NewTable(len(row), len(header))
		if o.header {
			for j, name := range header {
				if j < len(row) {
					rec.Set(name, Cell(row[j], o.numbers))
				} else {
					rec.Set(name, "")
				}
			}
		} else {
			for j, field := range row {
				rec.Set(int64(j+1), Cell(field, o.numbers))
			}
		}
		rows[i] = rec
	}
	return native.Array(rows)
}

func tableToGrid(site string, data *vm.Table, o options) [][]string {
	kind := "an array"
	var grid [][]string
	if o.header {
		if o.columns == nil {
			panic(vm.Errorf("%s: opts.columns is required when header is set (an ordered array of column names)", site))
		}
		kind = "a table when header is set"
		grid = append(grid, o.columns)
	}
	for i := int64(1); i <= data.Len(); i++ {
		rec, ok := data.Get(i).(*vm.Table)
		if !ok {
			panic(vm.Errorf("%s: row %d must be %s", site, i, kind))
		}
		var row []string
		if o.header {
			for _, name := range o.columns {
				row = append(row, Text(rec.Get(name)))
			}
		} else {
			for j := int64(1); j <= rec.Len(); j++ {
				row = append(row, Text(rec.Get(j)))
			}
		}
		grid = append(grid, row)
	}
	return grid
}
