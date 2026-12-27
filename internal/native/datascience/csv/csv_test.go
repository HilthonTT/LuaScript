package csv

import (
	"reflect"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

func TestParseBasic(t *testing.T) {
	grid, err := Parse("a,b,c\n1,2,3\n4,5,6\n", ',')
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"a", "b", "c"}, {"1", "2", "3"}, {"4", "5", "6"}}
	if !reflect.DeepEqual(grid, want) {
		t.Fatalf("got %v, want %v", grid, want)
	}
}

func TestParseQuotedAndDelimiter(t *testing.T) {
	grid, err := Parse("name;note\nAda;\"hello, world\"\n", ';')
	if err != nil {
		t.Fatal(err)
	}
	if grid[1][1] != "hello, world" {
		t.Fatalf("quoted field not preserved: %q", grid[1][1])
	}
}

func TestStringifyRoundTrip(t *testing.T) {
	grid := [][]string{{"x", "y"}, {"1", "two, with comma"}}
	text, err := Stringify(grid, ',')
	if err != nil {
		t.Fatal(err)
	}
	back, err := Parse(text, ',')
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back, grid) {
		t.Fatalf("round trip mismatch: %v vs %v", back, grid)
	}
}

func TestCellNumberParsing(t *testing.T) {
	if v := Cell("42", true); v != int64(42) {
		t.Fatalf("expected int64(42), got %T(%v)", v, v)
	}
	if v := Cell("3.14", true); v != 3.14 {
		t.Fatalf("expected 3.14, got %v", v)
	}
	if v := Cell("hello", true); v != "hello" {
		t.Fatalf("expected string passthrough, got %v", v)
	}
	if v := Cell("42", false); v != "42" {
		t.Fatalf("expected raw string when numbers off, got %v", v)
	}
}

func TestByteOrderMarkIsNotPartOfTheHeader(t *testing.T) {
	grid, err := Parse("\ufeffid,x\n1,2\n", ',')
	if err != nil || grid[0][0] != "id" {
		t.Errorf("first header = %q (%v), want id", grid[0][0], err)
	}
}

func TestMissingFieldsAreEmpty(t *testing.T) {
	rec := vm.NewTable(0, 1)
	rec.Set("a", int64(1))
	data := vm.NewTable(1, 0)
	data.Set(int64(1), rec)
	grid := tableToGrid("csv.stringify", data, options{header: true, columns: []string{"a", "b"}})
	if got := grid[1]; got[0] != "1" || got[1] != "" {
		t.Errorf("row = %q, want a missing value as an empty field, not the text nil", got)
	}
}
