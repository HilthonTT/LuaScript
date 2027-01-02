package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"
)

// wire drives a running server over its real stdio framing.
type wire struct {
	t    *testing.T
	in   io.WriteCloser
	out  chan string // message bodies, in the order the server wrote them
	exit chan error  // Run's result
	id   int
}

func start(t *testing.T) *wire {
	t.Helper()
	inR, inW := io.Pipe()
	outR, outW := io.Pipe()
	w := &wire{t: t, in: inW, out: make(chan string, 1024), exit: make(chan error, 1)}
	go func() {
		w.exit <- Run(context.Background(), nil, inR, outW)
		outW.Close()
	}()
	go func() {
		defer close(w.out)
		r := bufio.NewReader(outR)
		for {
			var n int
			if _, err := fmt.Fscanf(r, "Content-Length: %d\r\n\r\n", &n); err != nil {
				return
			}
			body := make([]byte, n)
			if _, err := io.ReadFull(r, body); err != nil {
				return
			}
			w.out <- string(body)
		}
	}()
	t.Cleanup(func() { inW.Close(); outR.Close() })
	return w
}

// open starts a server and completes the handshake.
func open(t *testing.T) *wire {
	t.Helper()
	w := start(t)
	w.call("initialize", `{"processId":null,"rootUri":null,"capabilities":{}}`)
	w.notify("initialized", `{}`)
	return w
}

func (w *wire) raw(s string) {
	w.t.Helper()
	if _, err := io.WriteString(w.in, s); err != nil {
		w.t.Fatalf("write: %v", err)
	}
}

func (w *wire) send(body string) {
	w.t.Helper()
	w.raw(fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(body), body))
}

func (w *wire) notify(method, params string) {
	w.t.Helper()
	w.send(fmt.Sprintf(`{"jsonrpc":"2.0","method":%q,"params":%s}`, method, params))
}

func (w *wire) next() string {
	w.t.Helper()
	select {
	case m, ok := <-w.out:
		if !ok {
			w.t.Fatal("server closed its output")
		}
		return m
	case <-time.After(10 * time.Second):
		w.t.Fatal("timed out waiting for the server")
	}
	return ""
}

func (w *wire) want(body string) {
	w.t.Helper()
	if got := w.next(); got != body {
		w.t.Fatalf("got  %s\nwant %s", got, body)
	}
}

// call sends a request and returns the raw result, or the raw error object.
func (w *wire) call(method, params string) string {
	w.t.Helper()
	w.id++
	if params != "" {
		params = `,"params":` + params
	}
	w.send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q%s}`, w.id, method, params))
	var m struct {
		ID            int
		Result, Error json.RawMessage
	}
	body := w.next()
	if err := json.Unmarshal([]byte(body), &m); err != nil || m.ID != w.id {
		w.t.Fatalf("%s: reply %s does not answer id %d (%v)", method, body, w.id, err)
	}
	if m.Error != nil {
		return string(m.Error)
	}
	return string(m.Result)
}

func (w *wire) wantCall(method, params, result string) {
	w.t.Helper()
	if got := w.call(method, params); got != result {
		w.t.Fatalf("%s:\ngot  %s\nwant %s", method, got, result)
	}
}

const testURI = "file:///c%3A/t.lsc"

const doc = `{"textDocument":{"uri":"` + testURI + `"}`

func at(line, char int) string {
	return fmt.Sprintf(`%s,"position":{"line":%d,"character":%d}}`, doc, line, char)
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// didOpen opens testURI and returns the diagnostics published for it.
func (w *wire) didOpen(text string) string {
	w.t.Helper()
	w.notify("textDocument/didOpen", fmt.Sprintf(
		`{"textDocument":{"uri":%q,"languageId":"luascript","version":1,"text":%s}}`, testURI, quote(text)))
	return w.next()
}

func (w *wire) didChange(version int, change string) string {
	w.t.Helper()
	w.notify("textDocument/didChange", fmt.Sprintf(
		`{"textDocument":{"uri":%q,"version":%d},"contentChanges":[%s]}`, testURI, version, change))
	return w.next()
}

func (w *wire) wait() error {
	w.t.Helper()
	select {
	case err := <-w.exit:
		return err
	case <-time.After(10 * time.Second):
		w.t.Fatal("server did not exit")
	}
	return nil
}

func rng(l1, c1, l2, c2 int) string {
	return fmt.Sprintf(`{"start":{"line":%d,"character":%d},"end":{"line":%d,"character":%d}}`, l1, c1, l2, c2)
}

func published(version int, diags string) string {
	v := ""
	if version > 0 {
		v = fmt.Sprintf(`"version":%d,`, version)
	}
	return fmt.Sprintf(`{"jsonrpc":"2.0","method":"textDocument/publishDiagnostics","params":{"uri":%q,%s"diagnostics":[%s]}}`,
		testURI, v, diags)
}

// TestSession pins the wire format of a whole editing session, byte for byte.
func TestSession(t *testing.T) {
	w := start(t)
	got := w.call("initialize", `{"processId":null,"rootUri":null,"capabilities":{}}`)
	got = regexp.MustCompile(`"version":"[^"]+"`).ReplaceAllString(got, `"version":"V"`)
	if want := `{"capabilities":{"textDocumentSync":{"openClose":true,"change":1,"save":{"includeText":true}},` +
		`"completionProvider":{"triggerCharacters":[".",":"]},"hoverProvider":true,"documentSymbolProvider":true,` +
		`"documentFormattingProvider":true,"definitionProvider":true,"referencesProvider":true,"renameProvider":{"prepareProvider":true},"signatureHelpProvider":{"triggerCharacters":["(",","]}},"serverInfo":{"name":"luascript-lsp","version":"V"}}`; got != want {
		t.Fatalf("initialize:\ngot  %s\nwant %s", got, want)
	}
	w.notify("initialized", `{}`)

	typeErr := `{"range":` + rng(0, 0, 0, 22) + `,"severity":1,"code":"incompat-assign","source":"luascript-types",` +
		`"message":"Type \"string\" could not be converted into \"number\" at line 1"}`
	lint := `{"range":` + rng(1, 0, 1, 22) + `,"severity":2,"code":"unused-local","source":"luascript-lint",` +
		`"message":"local 'f' is never used"}`
	src := "local  x: number = \"a\"\nlocal function f() end\nprint( math.floor(x) )\n"
	if got := w.didOpen(src); got != published(1, typeErr+","+lint) {
		t.Fatalf("didOpen diagnostics: %s", got)
	}

	hover := "```luascript\nmath.floor(x): number\n```\n\nThe largest integer not greater than x."
	w.wantCall("textDocument/hover", at(2, 14),
		`{"contents":{"kind":"markdown","value":`+quote(hover)+`},"range":`+rng(2, 12, 2, 17)+`}`)
	w.wantCall("textDocument/hover", at(2, 20), "null")

	members, all := w.call("textDocument/completion", at(2, 12)), w.call("textDocument/completion", at(1, 0))
	for _, c := range []struct{ list, prefix, item string }{
		{members, `{"isIncomplete":false,"items":[{`, `{"detail":"math.floor(x): number","documentation":{"kind":"markdown","value":"The largest integer not greater than x."},"kind":3,"label":"floor"}`},
		{all, `{"isIncomplete":false,"items":[{"detail":"keyword","kind":14,"label":"and"},`, `"kind":9,"label":"json"}`},
	} {
		if !strings.HasPrefix(c.list, c.prefix) || !strings.Contains(c.list, c.item) {
			t.Errorf("completion lacks %s or %s: %.300s", c.prefix, c.item, c.list)
		}
	}
	if strings.Contains(members, `"label":"local"`) {
		t.Error("completion after math. offers keywords")
	}

	w.wantCall("textDocument/documentSymbol", doc+"}",
		`[{"name":"x","kind":13,"location":{"uri":"`+testURI+`","range":`+rng(0, 0, 0, 22)+`}},`+
			`{"name":"f","kind":12,"location":{"uri":"`+testURI+`","range":`+rng(1, 0, 1, 22)+`}}]`)

	formatted := "local x: number = \"a\"\nlocal function f()\nend\nprint(math.floor(x))\n"
	format := doc + `,"options":{"tabSize":2,"insertSpaces":true}}`
	w.wantCall("textDocument/formatting", format, `[{"range":`+rng(0, 0, 3, 0)+`,"newText":`+quote(formatted)+`}]`)

	if got := w.didChange(2, `{"text":`+quote(formatted)+`}`); !strings.Contains(got, `"version":2`) {
		t.Errorf("didChange diagnostics: %s", got)
	}
	w.wantCall("textDocument/formatting", format, "null")

	if got := w.didChange(3, `{"text":"local function f(\n"}`); !strings.Contains(got,
		`"diagnostics":[{"range":`+rng(1, 0, 1, 1)+`,"severity":1,"code":"syntax","source":"luascript","message":"function: expected`) {
		t.Errorf("syntax diagnostics: %s", got)
	}
	w.wantCall("textDocument/documentSymbol", doc+"}", "null")

	w.notify("textDocument/didSave", doc+`,"text":"print(1)\n"}`)
	w.want(published(3, ""))

	w.wantCall("shutdown", "", "null")
	w.send(`{"jsonrpc":"2.0","method":"exit"}`)
	w.in.Close()
	w.wait()
}

// TestUnsupportedRequests covers standard requests the server does not
// advertise: they answer null rather than fail.
func TestUnsupportedRequests(t *testing.T) {
	w := open(t)
	for _, m := range []string{
		"textDocument/codeAction",
		"textDocument/codeLens",
		"textDocument/colorPresentation",
		"textDocument/declaration",
		"textDocument/documentColor",
		"textDocument/documentHighlight",
		"textDocument/documentLink",
		"textDocument/foldingRange",
		"textDocument/implementation",
		"textDocument/onTypeFormatting",
		"textDocument/rangeFormatting",
		"textDocument/typeDefinition",
		"textDocument/willSaveWaitUntil",
		"textDocument/prepareCallHierarchy",
		"textDocument/semanticTokens/full",
		"textDocument/semanticTokens/full/delta",
		"textDocument/semanticTokens/range",
		"textDocument/linkedEditingRange",
		"textDocument/moniker",
		"codeLens/resolve",
		"completionItem/resolve",
		"documentLink/resolve",
		"workspace/executeCommand",
		"workspace/symbol",
		"window/showDocument",
		"workspace/willCreateFiles",
		"workspace/willRenameFiles",
		"workspace/willDeleteFiles",
		"workspace/codeLens/refresh",
		"callHierarchy/incomingCalls",
		"callHierarchy/outgoingCalls",
		"workspace/semanticTokens/refresh",
	} {
		params := "{}"
		if strings.HasSuffix(m, "/refresh") {
			params = ""
		}
		w.wantCall(m, params, "null")
	}
	for _, m := range []string{
		"$/setTrace", "$/logTrace", "window/workDoneProgress/cancel", "textDocument/willSave",
		"workspace/didChangeConfiguration", "workspace/didChangeWatchedFiles", "workspace/didChangeWorkspaceFolders",
		"workspace/didCreateFiles", "workspace/didRenameFiles", "workspace/didDeleteFiles",
	} {
		w.notify(m, "{}")
	}
	w.wantCall("shutdown", "", "null")
}

// TestPositionsAreUTF16 uses text whose bytes, runes and UTF-16 units differ.
func TestPositionsAreUTF16(t *testing.T) {
	w := open(t)
	line := `print("é😀", math.floor(1), )` // é: 2 bytes, 1 unit; 😀: 4 bytes, 2 units
	if got := w.didOpen(line); !strings.Contains(got, `"range":`+rng(0, 28, 0, 29)) {
		t.Errorf("syntax error range: %s", got)
	}
	if got := w.call("textDocument/hover", at(0, 19)); !strings.Contains(got, `"range":`+rng(0, 18, 0, 23)) {
		t.Errorf("hover: %s", got)
	}
	if got := w.call("textDocument/completion", at(0, 18)); !strings.Contains(got, `"label":"floor"`) {
		t.Errorf("completion after math.: %.200s", got)
	}
	got := w.didChange(2, `{"text":"local s: number = \"é😀\"  "}`)
	if !strings.Contains(got, `"range":`+rng(0, 0, 0, 25)) {
		t.Errorf("type error range: %s", got)
	}
	got = w.call("textDocument/formatting", doc+`,"options":{"tabSize":2}}`)
	if !strings.Contains(got, `"range":`+rng(0, 0, 0, 25)) {
		t.Errorf("formatting range: %s", got)
	}
}

func TestCRLFDocuments(t *testing.T) {
	w := open(t)
	got := w.didOpen("-- héllo\r\nlocal x: number = \"a\"\r\nprint( x )\r\n")
	if !strings.Contains(got, `"range":`+rng(1, 0, 1, 21)) {
		t.Errorf("type error range: %s", got)
	}
	format := doc + `,"options":{"tabSize":2}}`
	formatted := "-- héllo\r\nlocal x: number = \"a\"\r\nprint(x)\r\n"
	w.wantCall("textDocument/formatting", format, `[{"range":`+rng(0, 0, 3, 0)+`,"newText":`+quote(formatted)+`}]`)
	w.didChange(2, `{"text":`+quote(formatted)+`}`)
	w.wantCall("textDocument/formatting", format, "null")

	// A lone \r ends a line too.
	if got := w.didChange(3, `{"text":"local a = 1\rlocal x: number = \"a\"\rprint(a, x)"}`); !strings.Contains(got, `"range":`+rng(1, 0, 1, 21)) {
		t.Errorf("type error range with \\r: %s", got)
	}
}

func TestRangedChanges(t *testing.T) {
	w := open(t)
	w.didOpen("print('😀', a)\r\nprint(b)\r\n")
	w.didChange(2, `{"range":`+rng(0, 12, 0, 13)+`,"text":"c"},{"range":`+rng(1, 6, 1, 99)+`,"text":"math.pi)\r\nprint(1)"}`)
	got := w.call("textDocument/formatting", doc+`,"options":{"tabSize":2}}`)
	if want := `"newText":"print(\"😀\", c)\r\nprint(math.pi)\r\nprint(1)\r\n"`; !strings.Contains(got, want) {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestDidCloseClearsDiagnostics(t *testing.T) {
	w := open(t)
	w.didOpen("local x: number = 'a'")
	w.notify("textDocument/didClose", doc+"}")
	w.want(published(0, ""))
	// Late messages about a closed document must not bring them back.
	w.notify("textDocument/didChange", `{"textDocument":{"uri":"`+testURI+`","version":2},"contentChanges":[{"text":"("}]}`)
	w.notify("textDocument/didSave", doc+`,"text":"("}`)
	w.wantCall("textDocument/hover", at(0, 0), "null")
}

func TestSaveOfEmptiedDocument(t *testing.T) {
	w := open(t)
	w.didOpen("(")
	w.notify("textDocument/didSave", doc+`,"text":""}`)
	w.want(published(1, ""))
}

// TestURISpellings opens a file under one spelling of its URI and refers to it
// by others. The server answers with the spelling used to open it.
func TestURISpellings(t *testing.T) {
	w := open(t)
	w.didOpen("print(1)")
	for _, uri := range []string{testURI, "file:///C:/t.lsc", "file:///c:/t.lsc", "file:///C%3a/t.lsc"} {
		if got := w.call("textDocument/hover", strings.Replace(at(0, 1), testURI, uri, 1)); !strings.Contains(got, "print") {
			t.Errorf("hover via %s: %s", uri, got)
		}
	}
	w.notify("textDocument/didClose", `{"textDocument":{"uri":"file:///C:/t.lsc"}}`)
	w.want(published(0, ""))
}

func TestFormattingClampsTabSize(t *testing.T) {
	w := open(t)
	w.didOpen("do print(1) end")
	got := w.call("textDocument/formatting", doc+`,"options":{"tabSize":4294967295}}`)
	if !strings.Contains(got, `do\n`+strings.Repeat(" ", 16)+"print") {
		t.Errorf("got %.300s", got)
	}
}

func wantError(t *testing.T, got string, code int) {
	t.Helper()
	if !strings.HasPrefix(got, fmt.Sprintf(`{"code":%d,"message":"`, code)) {
		t.Errorf("got %s, want error %d", got, code)
	}
}

func TestUnknownMethods(t *testing.T) {
	w := open(t)
	w.notify("luascript/unknown", "{}")
	w.notify("$/unknown", "{}")
	for _, params := range []string{"", "{}", "[1]"} {
		wantError(t, w.call("luascript/unknown", params), codeMethodNotFound)
	}
	wantError(t, w.call("$/unknown", ""), codeMethodNotFound)
}

func TestLifecycle(t *testing.T) {
	w := start(t)
	wantError(t, w.call("textDocument/hover", at(0, 0)), codeNotInitialized)
	wantError(t, w.call("shutdown", ""), codeNotInitialized)
	w.call("initialize", "{}")
	wantError(t, w.call("initialize", "{}"), codeInvalidRequest)
	w.wantCall("shutdown", "{}", "null") // some clients send params
	wantError(t, w.call("textDocument/hover", at(0, 0)), codeInvalidRequest)
}

// TestMalformedMessages checks that a bad message costs its sender an error
// reply, not the connection.
func TestMalformedMessages(t *testing.T) {
	w := open(t)
	for _, c := range []struct {
		body, id string
		code     int
	}{
		{`{"jsonrpc":"2.0","id":1,`, "null", codeParseError},
		{"", "null", codeParseError},
		{"[]", "null", codeInvalidRequest},
		{`{"jsonrpc":"2.0"}`, "null", codeInvalidRequest},
		{`{"jsonrpc":"2.0","id":{},"method":"shutdown"}`, "null", codeInvalidRequest},
		{`{"jsonrpc":"1.0","id":7,"method":"shutdown"}`, "7", codeInvalidRequest},
		{`{"jsonrpc":"2.0","id":7,"method":"textDocument/hover"}`, "7", codeInvalidParams},
		{`{"jsonrpc":"2.0","id":7,"method":"textDocument/hover","params":{}}`, "7", codeInvalidParams},
		{`{"jsonrpc":"2.0","id":7,"method":"textDocument/hover","params":[1]}`, "7", codeInvalidParams},
		{`{"jsonrpc":"2.0","id":7,"method":"textDocument/hover","params":` + at(-1, 0) + `}`, "7", codeInvalidParams},
	} {
		w.send(c.body)
		got := w.next()
		if !strings.HasPrefix(got, fmt.Sprintf(`{"jsonrpc":"2.0","error":{"code":%d,`, c.code)) ||
			!strings.HasSuffix(got, `,"id":`+c.id+"}") {
			t.Errorf("%s: got %s, want error %d for id %s", c.body, got, c.code, c.id)
		}
	}
	w.send(`{"jsonrpc":"2.0","id":99,"result":null}`) // an unexpected response
	w.notify("textDocument/didOpen", "[]")

	// The id comes back as it was sent.
	for _, id := range []string{`"a"`, `""`, "0", "9007199254740993"} {
		w.send(`{"jsonrpc":"2.0","id":` + id + `,"method":"workspace/symbol"}`)
		w.want(`{"jsonrpc":"2.0","result":null,"id":` + id + "}")
	}
}

func TestFraming(t *testing.T) {
	const body = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`
	w := start(t)
	w.raw(fmt.Sprintf("Content-Type: application/vscode-jsonrpc; charset=utf-8\r\ncontent-length:%d\r\n\r\n%s", len(body), body))
	if got := w.next(); !strings.Contains(got, "capabilities") {
		t.Errorf("got %s", got)
	}

	for _, in := range []string{
		"Content-Length: 134217729\r\n\r\n",
		"Content-Length: -1\r\n\r\n",
		"Content-Length: 99999999999999999999\r\n\r\n",
		"Content-Type: x\r\n\r\n",
		"no colon\r\n\r\n",
		"Content-Length: 10\r\n\r\n{}",
		"Content-Len",
	} {
		if err := Run(context.Background(), nil, io.NopCloser(strings.NewReader(in)), nopWriter{io.Discard}); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
	// An endless header line fails without being buffered whole.
	w = start(t)
	go io.WriteString(w.in, strings.Repeat("x", 1<<16))
	if err := w.wait(); err == nil {
		t.Error("endless header: no error")
	}
}

type nopWriter struct{ io.Writer }

func (nopWriter) Close() error { return nil }

func frames(bodies ...string) io.ReadCloser {
	var b strings.Builder
	for _, body := range bodies {
		fmt.Fprintf(&b, "Content-Length: %d\r\n\r\n%s", len(body), body)
	}
	return io.NopCloser(strings.NewReader(b.String()))
}

// TestExit checks how a session ends. The client keeps stdin open after exit,
// so the server must not wait for its end.
func TestExit(t *testing.T) {
	w := open(t)
	w.call("shutdown", "")
	w.send(`{"jsonrpc":"2.0","method":"exit"}`)
	if err := w.wait(); err != nil {
		t.Errorf("exit after shutdown: %v", err)
	}

	w = open(t)
	w.send(`{"jsonrpc":"2.0","method":"exit"}`)
	if err := w.wait(); err == nil {
		t.Error("exit without shutdown: no error")
	}

	// Everything sent before the end of input is still answered.
	var out strings.Builder
	in := frames(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`, `{"jsonrpc":"2.0","id":2,"method":"workspace/symbol","params":{}}`)
	if err := Run(context.Background(), nil, in, nopWriter{&out}); err != nil || !strings.Contains(out.String(), `"id":2}`) {
		t.Errorf("end of input: %v, output %q", err, out.String())
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	inR, inW := io.Pipe()
	defer inW.Close()
	if err := Run(ctx, nil, inR, nopWriter{io.Discard}); err != context.Canceled {
		t.Errorf("cancelled context: %v", err)
	}
}

// handler installs a handler for the duration of a test.
func handler(t *testing.T, method string, f func(*server, *params) any) {
	handlers[method] = f
	t.Cleanup(func() { delete(handlers, method) })
}

func TestCancelRequest(t *testing.T) {
	entered, release := make(chan bool), make(chan bool)
	handler(t, "test/block", func(*server, *params) any { entered <- true; <-release; return 1 })
	w := open(t)
	w.send(`{"jsonrpc":"2.0","id":10,"method":"test/block","params":` + doc + "}}")
	<-entered
	w.send(`{"jsonrpc":"2.0","id":"x","method":"workspace/symbol"}`)
	w.send(`{"jsonrpc":"2.0","id":12,"method":"workspace/symbol"}`)
	for _, id := range []string{"10", `"x"`, "77"} {
		w.notify("$/cancelRequest", `{"id":`+id+"}")
	}
	w.send("{") // a pipe write returns once it is read, so the cancellations are in
	close(release)
	for _, id := range []string{"10", `"x"`} {
		w.want(`{"jsonrpc":"2.0","error":{"code":-32800,"message":"cancelled JSON-RPC"},"id":` + id + "}")
	}
	w.want(`{"jsonrpc":"2.0","result":null,"id":12}`)
}

func TestPanicFailsOneMessage(t *testing.T) {
	handler(t, "test/panic", func(*server, *params) any { panic("boom") })
	w := open(t)
	wantError(t, w.call("test/panic", doc+"}"), codeInternalError)
	w.notify("test/panic", doc+"}")
	w.wantCall("workspace/symbol", "{}", "null")
}

// TestPipelinedMessages sends a burst without waiting for replies; run it with
// -race. Each hover must see the text of the change just before it.
func TestPipelinedMessages(t *testing.T) {
	w := open(t)
	w.didOpen("")
	const n = 300
	go func() {
		for i := range n {
			change := fmt.Sprintf(`{"jsonrpc":"2.0","method":"textDocument/didChange","params":{"textDocument":{"uri":%q,"version":%d},"contentChanges":[{"text":%q}]}}`,
				testURI, i+2, strings.Repeat(" ", i)+"print(1)")
			hover := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"textDocument/hover","params":%s}`, i+100, at(0, i+1))
			cancel := `{"jsonrpc":"2.0","method":"$/cancelRequest","params":{"id":1}}`
			io.Copy(w.in, frames(change, hover, cancel))
		}
	}()
	for i := range n {
		w.want(published(i+2, ""))
		if got := w.next(); !strings.Contains(got, `"range":`+rng(0, i, 0, i+5)) || !strings.HasSuffix(got, fmt.Sprintf(`"id":%d}`, i+100)) {
			t.Fatalf("hover %d: %s", i, got)
		}
	}
}
