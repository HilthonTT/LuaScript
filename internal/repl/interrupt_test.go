package repl

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hilthontt/luascript/v3/internal/vm"
)

func TestCtrlCStopsTheChunkButNotTheSession(t *testing.T) {
	v := vm.New()
	e := newEngine(v)
	exec := func(src string, signals chan os.Signal, restore func()) error {
		chunks, err := e.compile(src)
		if err != nil {
			t.Fatal(err)
		}
		return interruptOn(v, signals, restore, func() error { return e.runMain(chunks[0]) })
	}

	signals, restored := make(chan os.Signal, 1), make(chan struct{})
	time.AfterFunc(20*time.Millisecond, func() { signals <- os.Interrupt })
	err := exec(`n = 0 while true do n = n + 1 end`, signals, func() { close(restored) })
	if err == nil || !strings.Contains(err.Error(), "interrupted") {
		t.Fatalf("err = %v", err)
	}
	select {
	case <-restored:
	default:
		t.Error("a second Ctrl+C would not end the process")
	}

	if err := exec(`assert(n > 0) for i = 1, 10 do n = i end`, make(chan os.Signal), func() {}); err != nil {
		t.Errorf("the session is not usable afterwards: %v", err)
	}
}

func TestExecFileContextStopsTheScript(t *testing.T) {
	p := filepath.Join(t.TempDir(), "loop.lsc")
	if err := os.WriteFile(p, []byte("while true do end"), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeoutCause(t.Context(), 20*time.Millisecond, errors.New("too slow"))
	defer cancel()
	if err := new(REPL).ExecFileContext(ctx, p); err == nil || !strings.Contains(err.Error(), "loop.lsc:1: too slow") {
		t.Errorf("err = %v", err)
	}
}
