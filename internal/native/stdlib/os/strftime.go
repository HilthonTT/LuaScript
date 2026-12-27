package os

import (
	"fmt"
	"strings"
	"time"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

// DateTable is the broken-down time os.date("*t") and time.date return.
func DateTable(t time.Time) *vm.Table {
	d := vm.NewTable(0, 9)
	d.Set("year", int64(t.Year()))
	d.Set("month", int64(t.Month()))
	d.Set("day", int64(t.Day()))
	d.Set("hour", int64(t.Hour()))
	d.Set("min", int64(t.Minute()))
	d.Set("sec", int64(t.Second()))
	d.Set("wday", int64(t.Weekday())+1)
	d.Set("yday", int64(t.YearDay()))
	d.Set("isdst", t.IsDST())
	return d
}

// layouts are the directives Go's time package can format itself.
var layouts = map[byte]string{
	'Y': "2006", 'y': "06", 'm': "01", 'B': "January", 'b': "Jan", 'h': "Jan",
	'd': "02", 'e': "_2", 'j': "002", 'H': "15", 'I': "03", 'M': "04", 'S': "05", 'p': "PM",
	'A': "Monday", 'a': "Mon", 'Z': "MST", 'z': "-0700",
	'c': "Mon Jan _2 15:04:05 2006", 'x': "01/02/06", 'X': "15:04:05",
	'D': "01/02/06", 'F': "2006-01-02", 'R': "15:04", 'T': "15:04:05", 'r': "03:04:05 PM",
}

func Strftime(format string, t time.Time) string {
	var b strings.Builder
	for i := 0; i < len(format); i++ {
		if format[i] != '%' || i+1 >= len(format) {
			b.WriteByte(format[i])
			continue
		}
		i++
		switch c := format[i]; c {
		case 'w':
			fmt.Fprint(&b, int(t.Weekday()))
		case 'u':
			fmt.Fprint(&b, (int(t.Weekday())+6)%7+1)
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		case '%':
			b.WriteByte('%')
		default:
			if layout, ok := layouts[c]; ok {
				b.WriteString(t.Format(layout))
			} else {
				b.WriteString(format[i-1 : i+1])
			}
		}
	}
	return b.String()
}
