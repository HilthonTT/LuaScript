package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/hilthontt/luascript/v3/internal/bonsai"
	"github.com/hilthontt/luascript/v3/internal/formatter"
	"github.com/hilthontt/luascript/v3/internal/gctune"
	"github.com/hilthontt/luascript/v3/internal/repl"
	"github.com/hilthontt/luascript/v3/internal/version"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

const timeoutGrace = time.Second

func main() {
	payload, ok, err := readEmbeddedPayload()
	if err != nil {
		fmt.Fprintln(os.Stderr, "luascript:", err)
		os.Exit(1)
	}
	if ok {
		os.Exit(runBundled(payload))
	}
	os.Exit(run(os.Args[1:]))
}

var subcommands = map[string]func(argv []string) int{
	"analyze": runAnalyze,
	"build":   runBuild,
	"doc":     runDoc,
	"fmt":     runFmt,
	"lsp":     runLSP,
	"man":     runDoc,
	"pkg":     runPkg,
	"profile": runProfile,
	"test":    runTest,
}

func run(argv []string) int {
	if len(argv) > 0 {
		if sub, ok := subcommands[argv[0]]; ok {
			return sub(argv[1:])
		}
	}

	fs := flag.NewFlagSet("luascript", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, `usage: luascript [flags] [script.lsc]

With no script, starts the REPL.

Subcommands:
  doc [topic]     stdlib reference (alias: man); "doc -k text" searches
  fmt [-w] file   format a source file
  build -o out    bundle a script and the interpreter into one executable
  test [path...]  run *_test.lsc files; "-run pat" filters, "-v" is verbose
  analyze file    static analysis
  profile file    collect a CPU profile for PGO
  pkg             package manifest / lockfile commands
  lsp             run the language server on stdio

Flags:
`)
		fs.PrintDefaults()
	}
	interactive := fs.Bool("i", false, "start the interactive REPL even if a script is given")
	showVersion := fs.Bool("v", false, "print version and exit")
	growBonsai := fs.Bool("bonsai", false, "grow an ASCII bonsai tree and exit")
	bonsaiSeed := fs.Int64("seed", 0, "rng seed for -bonsai (0 = random)")
	bonsaiPrint := fs.Bool("bonsai-print", false, "with -bonsai: print the tree to stdout instead of staying in the alt-screen")
	bonsaiLive := fs.Bool("bonsai-live", false, "with -bonsai: animate growth step-by-step")
	bonsaiMsg := fs.String("bonsai-msg", "", "with -bonsai: attach a message next to the tree")
	watch := fs.Bool("watch", false, "re-run file on every save")
	timed := fs.Bool("time", false, "print execution time after the program finishes")
	timeout := fs.Duration("timeout", 0, "stop the script after this long, e.g. 30s (0 = no limit)")
	dis := fs.Bool("dis", false, "Disassemble a .lsc file")
	gcPercent := fs.Int("gc-percent", 0, "set GOGC for the run (0 = leave default; negative disables GC)")
	memLimit := fs.Int64("mem-limit", 0, "soft heap memory limit in bytes (0 = unlimited)")

	if code, ok := parseFlags(fs, argv); !ok {
		return code
	}

	switch {
	case *showVersion:
		fmt.Println(version.GetVersionString())
		return 0
	case *growBonsai:
		if err := bonsai.Run(bonsai.Options{
			Seed:    *bonsaiSeed,
			Print:   *bonsaiPrint,
			Live:    *bonsaiLive,
			Message: *bonsaiMsg,
		}); err != nil {
			return fail("bonsai:", err)
		}
		return 0
	}

	if *timeout > 0 && *watch {
		fmt.Fprintln(os.Stderr, "luascript: --timeout and --watch are mutually exclusive")
		return 2
	}
	if *timed && *watch {
		fmt.Fprintln(os.Stderr, "luascript: --time and --watch are mutually exclusive")
		return 2
	}

	args := fs.Args()
	if (*timed || *watch) && len(args) == 0 {
		fmt.Fprintln(os.Stderr, "luascript: --time and --watch require a script file")
		return 2
	}

	gctune.Apply(gctune.Options{Percent: *gcPercent, MemoryLimit: *memLimit})

	v := vm.New()
	r := repl.NewREPL(v, os.Stdin, os.Stdout)
	for _, reg := range nativeRegistrars {
		r.AddPostInit(reg)
	}
	var tests scriptTestTracker
	r.AddPostInit(tests.install)

	if *interactive && len(args) > 0 {
		fmt.Fprintln(os.Stderr, "luascript: -i takes no script argument")
		return 2
	}
	if *interactive || len(args) == 0 {
		r.Start()
		return 0
	}

	file := args[0]
	ctx := context.Background()
	if *timeout > 0 {
		expired := fmt.Errorf("script timed out after %s", *timeout)
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeoutCause(ctx, *timeout, expired)
		defer cancel()
		killer := time.AfterFunc(*timeout+timeoutGrace, func() { os.Exit(fail("luascript:", expired)) })
		defer killer.Stop()
	}
	switch {
	case *dis:
		r.DisassembleFile(file)
	case *watch:
		if err := r.WatchFile(file); err != nil {
			return fail("luascript:", err)
		}
	case *timed:
		start := time.Now()
		err := r.ExecFileContext(ctx, file)
		fmt.Fprintf(os.Stdout, "Execution time: %v\n", time.Since(start))
		return scriptExitCode(err, &tests)
	default:
		return scriptExitCode(r.ExecFileContext(ctx, file), &tests)
	}
	return 0
}

// scriptExitCode maps a script run to the process status: 1 if it failed to
// compile or run, or if any `require("test")` test in it failed.
func scriptExitCode(err error, tests *scriptTestTracker) int {
	if err != nil {
		return fail("luascript:", err)
	}
	if tests.failed() {
		return 1
	}
	return 0
}

func runFmt(argv []string) int {
	fs := flag.NewFlagSet("fmt", flag.ContinueOnError)
	write := fs.Bool("w", false, "write the formatted output back to the source file (no-op with stdin)")
	width := fs.Int("width", 80, "target line width")
	indent := fs.Int("indent", 2, "spaces per indent level")
	if code, ok := parseFlags(fs, argv); !ok {
		return code
	}
	files := fs.Args()
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "usage: luascript fmt [-w] [-width N] [-indent N] file.lsc... | -")
		return 2
	}
	opts := formatter.Options{Width: *width, Indent: *indent}
	exit := 0
	for _, path := range files {
		read, name := os.ReadFile, path
		if path == "-" {
			read, name = func(string) ([]byte, error) { return io.ReadAll(os.Stdin) }, "stdin"
		}
		src, err := read(path)
		if err != nil {
			exit = fail("fmt:", err)
			continue
		}
		out, err := formatter.Format(string(src), opts)
		if err != nil {
			exit = fail("fmt: "+name+":", err)
			continue
		}
		if *write && path != "-" {
			if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
				exit = fail("fmt: write "+path+":", err)
			}
			continue
		}
		io.WriteString(os.Stdout, out)
	}
	return exit
}
