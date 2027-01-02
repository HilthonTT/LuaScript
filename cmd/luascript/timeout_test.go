package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestTimeoutFlag(t *testing.T) {
	if script := os.Getenv("LUASCRIPT_TIMEOUT_TEST"); script != "" {
		os.Exit(run([]string{"-timeout", "100ms", script}))
	}
	for _, tc := range []struct {
		name, src, want string
		code            int
	}{
		{"loop", `while true do pcall(function() while true do end end) end`, "loop.lsc:1: script timed out after 100ms", 1},
		{"sleep", `require("time").sleep(60)`, "script timed out after 100ms", 1},
		{"blocked", `io.read()`, "luascript: script timed out after 100ms", 1},
		{"fast", `print("done")`, "done", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestTimeoutFlag$")
			cmd.Env = append(os.Environ(), "LUASCRIPT_TIMEOUT_TEST="+writeScript(t, tc.name+".lsc", tc.src))
			if _, err := cmd.StdinPipe(); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			out, _ := cmd.CombinedOutput()
			if code := cmd.ProcessState.ExitCode(); code != tc.code || !strings.Contains(string(out), tc.want) {
				t.Errorf("exit code %d, want %d; output %q lacks %q", code, tc.code, out, tc.want)
			}
			if took := time.Since(start); took > 20*time.Second {
				t.Errorf("took %s", took)
			}
		})
	}
	if code := run([]string{"-timeout", "1s", "-watch", "x.lsc"}); code != 2 {
		t.Errorf("-timeout with -watch: exit code %d, want 2", code)
	}
}
