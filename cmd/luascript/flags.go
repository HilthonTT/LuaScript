package main

import (
	"flag"
	"fmt"
	"os"
)

// parseFlags parses a subcommand's arguments. When ok is false the subcommand
// ends with the exit code: 0 after -h, 2 after a mistake.
func parseFlags(fs *flag.FlagSet, argv []string) (code int, ok bool) {
	switch fs.Parse(argv) {
	case nil:
		return 0, true
	case flag.ErrHelp:
		return 0, false
	}
	return 2, false
}

// fail reports err on stderr under prefix and gives the exit code for it.
func fail(prefix string, err error) int {
	fmt.Fprintln(os.Stderr, prefix, err)
	return 1
}
