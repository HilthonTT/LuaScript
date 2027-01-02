package repl

import (
	"bufio"
	"io"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

var ansi = regexp.MustCompile("\033\\[[0-9;]*[A-Za-z]")

func session(t *testing.T, lines ...string) (stdout, stderr string) {
	t.Helper()
	errFile, err := os.CreateTemp(t.TempDir(), "stderr")
	if err != nil {
		t.Fatal(err)
	}
	defer errFile.Close()
	old := os.Stderr
	os.Stderr = errFile
	defer func() { os.Stderr = old }()

	var out strings.Builder
	v := vm.New()
	in := bufio.NewScanner(strings.NewReader(strings.Join(lines, "\n")))
	r := &REPL{engine: newEngine(v), vm: v, out: &out, rl: &plainLineReader{sc: in, out: &out, prompt: promptReady}}
	r.AddPostInit(nil)
	r.AddPostInit(func(v *vm.VM) { v.Globals.Set("host", "ready") })
	r.Start()

	if _, err := errFile.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(errFile)
	if err != nil {
		t.Fatal(err)
	}
	return ansi.ReplaceAllString(out.String(), ""), ansi.ReplaceAllString(string(b), "")
}

func TestSession(t *testing.T) {
	for name, c := range map[string]struct {
		lines       []string
		out, errors []string
	}{
		"expression":       {[]string{"1 + 2"}, []string{"=> 3\n", "Goodbye!"}, nil},
		"several results":  {[]string{"1, nil, 'x'"}, []string{"=> 1\tnil\tx\n"}, nil},
		"tostring":         {[]string{"setmetatable({}, { __tostring = function() return 'me' end })"}, []string{"=> me\n"}, nil},
		"locals persist":   {[]string{"local x = 20", "", "x = x + 1", "x * 2"}, []string{"=> 42\n"}, nil},
		"continuation":     {[]string{"function f(a)", "  return a * 2", "end", "f(4)"}, []string{contPromptText, "=> 8\n"}, nil},
		"host":             {[]string{"host"}, []string{"=> ready\n"}, nil},
		"reset":            {[]string{"y = 1", "reset", "y", "host"}, []string{"state reset", "=> nil\n", "=> ready\n"}, nil},
		"runtime error":    {[]string{"error('boom')", "1 + 1"}, []string{"=> 2\n"}, []string{"luascript: ", "boom"}},
		"statement error":  {[]string{"do error('boom') end", "1 + 1"}, []string{"=> 2\n"}, []string{"boom"}},
		"syntax error":     {[]string{"local = 1", "1 + 1"}, []string{"=> 2\n"}, []string{"expected identifier"}},
		"late error":       {[]string{"do", "local = 1", "1 + 1"}, []string{"=> 2\n"}, []string{"expected identifier"}},
		"error in a block": {[]string{"do", "error('boom')", "end", "1 + 1"}, []string{"=> 2\n"}, []string{"boom"}},
		"type error":       {[]string{"local s: string = 1", "1 + 1"}, []string{"=> 2\n"}, []string{"type-error: Type \"number\""}},
		"unfinished":       {[]string{"do"}, []string{"Goodbye!"}, []string{"luascript: "}},
		"exit":             {[]string{"exit", "1 + 2"}, []string{"Goodbye!"}, nil},
		"help":             {[]string{"help"}, []string{"Commands", "Key bindings", "Ctrl+C"}, nil},
		"doc index":        {[]string{"doc"}, []string{"math"}, nil},
		"doc topic":        {[]string{"doc math"}, []string{"floor"}, nil},
		"doc entry":        {[]string{"doc math.floor"}, []string{"The largest integer"}, nil},
		"doc typo":         {[]string{"doc math.flor"}, []string{`no documentation for "math.flor"`}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			out, errs := session(t, c.lines...)
			rest := out
			for _, want := range c.out {
				_, after, ok := strings.Cut(rest, want)
				if !ok {
					t.Fatalf("output lacks %q:\n%s", want, out)
				}
				rest = after
			}
			for _, want := range c.errors {
				if !strings.Contains(errs, want) {
					t.Errorf("stderr lacks %q:\n%s", want, errs)
				}
			}
			if len(c.errors) == 0 && errs != "" {
				t.Errorf("unexpected errors: %s", errs)
			}
			if name == "exit" && strings.Contains(out, "=> 3") {
				t.Error("the session went on after exit")
			}
		})
	}
}

var contPromptText = ansi.ReplaceAllString(contPrompt, "")
