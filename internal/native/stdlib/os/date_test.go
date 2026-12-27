package os

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

func TestDateTableDST(t *testing.T) {
	for _, tc := range []struct {
		zone  string
		month time.Month
		want  bool
	}{
		{"Europe/Brussels", time.July, true}, {"Europe/Brussels", time.January, false},
		// Comparing with January got the southern hemisphere backwards.
		{"Australia/Sydney", time.July, false}, {"Australia/Sydney", time.January, true},
	} {
		loc, err := time.LoadLocation(tc.zone)
		if err != nil {
			t.Fatal(err)
		}
		if got := DateTable(time.Date(2026, tc.month, 15, 12, 0, 0, 0, loc)).Get("isdst"); got != tc.want {
			t.Errorf("isdst in %s, %s = %v, want %v", tc.zone, tc.month, got, tc.want)
		}
	}
}

func TestStrftime(t *testing.T) {
	at := time.Date(2026, time.March, 1, 0, 5, 9, 0, time.UTC) // a Sunday
	for format, want := range map[string]string{
		"%Y-%m-%d %H:%M:%S": "2026-03-01 00:05:09",
		"%F %T":             "2026-03-01 00:05:09",
		"%D %R|%r":          "03/01/26 00:05|12:05:09 AM",
		"%e|%j|%I %p":       " 1|060|12 AM",
		"%a %A %b %B %w %u": "Sun Sunday Mar March 0 7",
		"%c":                "Sun Mar  1 00:05:09 2026",
		"100%% %Q %":        "100% %Q %",
	} {
		if got := Strftime(format, at); got != want {
			t.Errorf("Strftime(%q) = %q, want %q", format, got, want)
		}
	}
}

func TestExitCode(t *testing.T) {
	for _, tc := range []struct {
		args []vm.Value
		want int
	}{{nil, 0}, {[]vm.Value{nil}, 0}, {[]vm.Value{true}, 0}, {[]vm.Value{false}, 1}, {[]vm.Value{int64(3)}, 3}} {
		if got := exitCode(tc.args); got != tc.want {
			t.Errorf("exitCode(%v) = %d, want %d", tc.args, got, tc.want)
		}
	}
}

func TestDateAcceptsNilTime(t *testing.T) {
	date := newOS().Metatable().Get("__index").(*vm.Table).Get("date").(*vm.GoFunc)
	if got := date.Fn(nil, []vm.Value{"%Y", nil})[0]; got != time.Now().Format("2006") {
		t.Errorf("os.date(\"%%Y\", nil) = %v, want this year", got)
	}
}

// cmd.exe received \"a b\" because exec escapes quotes the C runtime's way.
func TestShellCommandKeepsQuotes(t *testing.T) {
	if runtime.GOOS != "windows" {
		if _, err := exec.LookPath("sh"); err != nil {
			t.Skip("no sh")
		}
	}
	out, err := shellCommand(`echo "a b"`).CombinedOutput()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(out), `\`) || !strings.Contains(string(out), "a b") {
		t.Errorf("echo printed %q", out)
	}
}
