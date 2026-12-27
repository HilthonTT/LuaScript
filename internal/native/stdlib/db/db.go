package db

import (
	"database/sql"
	"math"
	"reflect"
	"strconv"
	"strings"
	"time"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterDBPreload(v *vm.VM) {
	native.Preload(v, "db", func() *vm.Table {
		mod := native.NewMethods("db.")
		mod.Set("VERSION", "0.2.0")
		mod.Add("open", dbOpen)
		mod.Add("drivers", dbDrivers)
		mod.Add("placeholder", dbPlaceholder)
		return mod.Table
	})
}

func dbDrivers(_ *vm.VM, _ []vm.Value) []vm.Value {
	return []vm.Value{native.Array(availableDrivers())}
}

func dbPlaceholder(_ *vm.VM, args []vm.Value) []vm.Value {
	name := vm.StringArg("db.placeholder", 1, args)
	n := vm.OptInt("db.placeholder", 2, args, 1)
	if n < 1 {
		panic(vm.Errorf("db.placeholder: index must be >= 1, got %d", n))
	}
	resolved, err := resolveDriver(name)
	if err != nil {
		resolved = strings.ToLower(name)
	}
	return []vm.Value{placeholder(resolved, int(n))}
}

func dbOpen(_ *vm.VM, args []vm.Value) []vm.Value {
	driverName := vm.StringArg("db.open", 1, args)
	dataSource := vm.StringArg("db.open", 2, args)

	resolved, err := resolveDriver(driverName)
	native.Must("db.open", err)

	handle, err := sql.Open(resolved, dataSource)
	native.Must("db.open", err)
	if isSQLite(resolved) && isMemoryDSN(dataSource) {
		handle.SetMaxOpenConns(1)
	}
	if err := handle.Ping(); err != nil {
		_ = handle.Close()
		panic(vm.Errorf("db.open: %s", err.Error()))
	}
	return []vm.Value{newConn(handle, resolved)}
}

func newConn(handle *sql.DB, driver string) *vm.Table {
	methods := native.NewMethods("db:")

	methods.Add("exec", func(_ *vm.VM, a []vm.Value) []vm.Value {
		query := vm.StringArg("db:exec", 2, a)
		bindArgs := toDriverArgs(a[2:])

		res, err := handle.Exec(query, bindArgs...)
		native.Must("db:exec", err)
		n, _ := res.RowsAffected()
		id, _ := res.LastInsertId()
		return []vm.Value{n, id}
	})

	methods.Add("placeholder", func(_ *vm.VM, a []vm.Value) []vm.Value {
		n := vm.OptInt("db:placeholder", 2, a, 1)
		if n < 1 {
			panic(vm.Errorf("db:placeholder: index must be >= 1, got %d", n))
		}
		return []vm.Value{placeholder(driver, int(n))}
	})

	methods.Add("query", func(_ *vm.VM, a []vm.Value) []vm.Value {
		query := vm.StringArg("db:query", 2, a)
		bindArgs := toDriverArgs(a[2:])

		rows, err := handle.Query(query, bindArgs...)
		native.Must("db:query", err)
		defer rows.Close()

		cols, err := rows.Columns()
		native.Must("db:query columns", err)
		colTypes := columnTypeNames(rows, len(cols))

		out := vm.NewTable(0, 0)
		idx := int64(1)
		for rows.Next() {
			scan := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range scan {
				ptrs[i] = &scan[i]
			}
			native.Must("db:query scan", rows.Scan(ptrs...))

			row := vm.NewTable(0, len(cols))
			for i, name := range cols {
				row.Set(name, coerceColumn(colTypes[i], scan[i]))
			}
			out.Set(idx, row)
			idx++
		}
		native.Must("db:query iter", rows.Err())
		return []vm.Value{out}
	})

	methods.Add("ping", func(_ *vm.VM, _ []vm.Value) []vm.Value {
		native.Must("db:ping", handle.Ping())
		return nil
	})

	methods.Add("close", func(_ *vm.VM, _ []vm.Value) []vm.Value {
		native.Must("db:close", handle.Close())
		return nil
	})

	conn, _ := methods.Object()
	conn.Set("driver", driver)
	return conn.Table
}

func toDriverArgs(vals []vm.Value) []any {
	out := make([]any, len(vals))
	for i, v := range vals {
		switch x := v.(type) {
		case nil, bool, int64, float64, string:
			out[i] = x
		default:
			out[i] = vm.ToString(v)
		}
	}
	return out
}

func columnTypeNames(rows *sql.Rows, n int) []string {
	out := make([]string, n)
	types, err := rows.ColumnTypes()
	if err != nil {
		return out
	}
	for i := range out {
		if i < len(types) {
			out[i] = strings.ToUpper(types[i].DatabaseTypeName())
		}
	}
	return out
}

func coerceColumn(dbType string, v any) vm.Value {
	raw, isBytes := v.([]byte)
	if !isBytes || dbType == "" {
		return goToLua(v)
	}
	text := string(raw)
	switch dbType {
	case "TINYINT", "SMALLINT", "MEDIUMINT", "INT", "INTEGER", "BIGINT",
		"INT2", "INT4", "INT8", "SERIAL", "BIGSERIAL", "SMALLSERIAL",
		"YEAR", "UNSIGNED BIGINT", "UNSIGNED INT":
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n
		}
	case "FLOAT", "DOUBLE", "REAL", "FLOAT4", "FLOAT8", "DOUBLE PRECISION":
		if f, err := strconv.ParseFloat(text, 64); err == nil {
			return f
		}
	case "BOOL", "BOOLEAN":
		switch text {
		case "1", "t", "true", "TRUE":
			return true
		case "0", "f", "false", "FALSE":
			return false
		}
	}
	return goToLua(v)
}

func goToLua(v any) vm.Value {
	switch x := v.(type) {
	case nil, bool, int64, float64, string:
		return x
	case []byte:
		return string(x)
	case time.Time:
		return x.Format(time.RFC3339Nano)
	}
	// Drivers also return narrower numbers, such as MySQL's float32.
	switch r := reflect.ValueOf(v); {
	case r.CanInt():
		return r.Int()
	case r.CanUint() && r.Uint() <= math.MaxInt64:
		return int64(r.Uint())
	case r.CanFloat():
		f, _ := strconv.ParseFloat(strconv.FormatFloat(r.Float(), 'g', -1, r.Type().Bits()), 64)
		return f // 0.1 rather than 0.10000000149011612
	}
	return vm.ToString(v)
}
