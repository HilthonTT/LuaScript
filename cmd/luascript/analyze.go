package main

import (
	"flag"
	"fmt"
	"io"

	"os"

	"github.com/hilthontt/luascript/v3/internal/compiler/analyze"
)

func runAnalyze(argv []string) int {
	fs := flag.NewFlagSet("analyze", flag.ContinueOnError)
	maxComplexity := fs.Int("max-complexity", 10,
		"complexity threshold above which a function is flagged")
	if code, ok := parseFlags(fs, argv); !ok {
		return code
	}

	args := fs.Args()
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: luascript analyze [-max-complexity N] <script.lsc>")
		return 2
	}

	src, err := os.ReadFile(args[0])
	if err != nil {
		return fail("analyze:", err)
	}

	report, err := analyze.Analyze(string(src), analyze.Options{MaxComplexity: *maxComplexity})
	if err != nil {
		return fail("analyze: parse:", err)
	}

	io.WriteString(os.Stdout, report.String())
	if len(report.Findings) > 0 {
		return 1
	}
	return 0
}
