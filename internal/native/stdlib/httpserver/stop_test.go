package httpserver

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

// listen used to return as soon as :stop() began, so the request that asked
// for the stop, and any queued behind it, never got an answer.
func TestStopAnswersAcceptedRequests(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := l.Addr().String()
	l.Close()

	chunks, err := compiler.CompileToInstructions(fmt.Sprintf(`
		local s = require("httpserver").new()
		s:get("/up", function() return "up" end)
		s:get("/stop", function()
			s:stop()
			s:stop()
			local t = os_clock() + 0.1
			while os_clock() < t do end
			return "bye"
		end)
		s:listen(%q)
	`, addr), parser.NormalMode)
	if err != nil {
		t.Fatal(err)
	}
	v := vm.New()
	RegisterHTTPServerPreload(v)
	start := time.Now()
	v.Globals.Set("os_clock", &vm.GoFunc{Name: "os_clock", Fn: func(*vm.VM, []vm.Value) []vm.Value {
		return []vm.Value{time.Since(start).Seconds()}
	}})
	finished := make(chan error, 1)
	go func() { finished <- v.Run(chunks[0]) }()

	client := &http.Client{Timeout: 5 * time.Second}
	get := func(path string) (string, error) {
		r, err := client.Get("http://" + addr + path)
		if err != nil {
			return "", err
		}
		defer r.Body.Close()
		b, err := io.ReadAll(r.Body)
		return string(b), err
	}
	for i := 0; ; i++ {
		if _, err = get("/up"); err == nil {
			break
		}
		if i == 100 {
			t.Fatalf("server never came up: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
	if body, err := get("/stop"); body != "bye" || err != nil {
		t.Errorf("GET /stop = %q, %v; want the handler's own response", body, err)
	}
	select {
	case err := <-finished:
		if err != nil {
			t.Errorf("listen returned %v", err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("listen did not return after stop")
	}
}

func TestHandlerErrorIsNotSentToClient(t *testing.T) {
	v := loadHandlers(t, `bad = function() error("password=hunter2") end`)
	got := dispatch(v, v.Globals.Get("bad"), nil, vm.NewTable(0, 0))
	if got.status != http.StatusInternalServerError || strings.Contains(got.body, "hunter2") {
		t.Errorf("response = %d %q, want a 500 without the error text", got.status, got.body)
	}
}

func TestNormalizeAcceptsNumbers(t *testing.T) {
	headers := vm.NewTable(0, 1)
	headers.Set("Retry-After", int64(30))
	tbl := vm.NewTable(0, 3)
	tbl.Set("status", 404.0)
	tbl.Set("body", int64(42))
	tbl.Set("headers", headers)
	got := normalize(tbl)
	if got.status != 404 || got.body != "42" || got.headers["Retry-After"] != "30" {
		t.Errorf("normalize = %+v, want status 404, body 42, Retry-After 30", got)
	}
}
