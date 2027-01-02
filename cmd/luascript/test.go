package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/hilthontt/luascript/v3/internal/testrunner"
)

func runTest(argv []string) int {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, `usage: luascript test [flags] [path...]

Runs every *`+testrunner.Suffix+` file under the given paths (default ".").
A path naming a file directly is run whether or not it matches that suffix.

Flags:
`)
		fs.PrintDefaults()
	}
	run := fs.String("run", "", "run only tests whose name matches this Lua pattern or substring")
	verbose := fs.Bool("v", false, "report every test, not just failures")
	failfast := fs.Bool("failfast", false, "stop at the first failure")
	list := fs.Bool("list", false, "list the tests that would run without running them")
	cover := fs.Bool("cover", false, "report line coverage of the modules the tests load")
	coverProfile := fs.String("coverprofile", "", "write line coverage to this `file` in LCOV format (implies -cover)")
	timeout := fs.Duration("timeout", 0, "fail a test that runs longer than this, e.g. 10s (0 = no limit)")
	noColor := fs.Bool("no-color", false, "disable ANSI colour in the report")
	if code, ok := parseFlags(fs, argv); !ok {
		return code
	}

	opts := testrunner.Options{
		Paths:           fs.Args(),
		Filter:          *run,
		Verbose:         *verbose,
		FailFast:        *failfast,
		List:            *list,
		Cover:           *cover,
		CoverProfile:    *coverProfile,
		Timeout:         *timeout,
		Out:             os.Stdout,
		RegisterNatives: registerAllNatives,
	}
	opts.Color = !*noColor && testrunner.ColorAuto(opts.Out)

	summary, err := testrunner.Run(opts)
	if err != nil {
		fmt.Fprintln(os.Stderr, "test:", err)
		return 2
	}
	if !summary.OK() {
		return 1
	}
	return 0
}
