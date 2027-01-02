// Package lsp implements the LuaScript language server (`luascript lsp`).
//
// One goroutine reads messages and a second one handles them in order, so a
// request always sees the document changes sent before it and no state needs a
// lock. Only cancellation overtakes the queue.
package lsp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"

	"github.com/hilthontt/luascript/v3/internal/formatter"
	"github.com/hilthontt/luascript/v3/internal/version"
)

type server struct {
	log      *slog.Logger
	out      io.Writer
	writeErr error
	docs     map[string]*document // by documentKey

	initialized, stopped bool

	pending sync.Map // id of each unanswered request -> whether it is cancelled
}

// handlers are the textDocument/ methods. A notification returns nil.
var handlers = map[string]func(*server, *params) any{
	"textDocument/didOpen":        (*server).didOpen,
	"textDocument/didChange":      (*server).didChange,
	"textDocument/didSave":        (*server).didSave,
	"textDocument/didClose":       (*server).didClose,
	"textDocument/hover":          (*server).hover,
	"textDocument/completion":     (*server).completion,
	"textDocument/formatting":     (*server).formatting,
	"textDocument/documentSymbol": (*server).documentSymbol,
	"textDocument/definition":     (*server).definition,
	"textDocument/references":     (*server).references,
	"textDocument/prepareRename":  (*server).prepareRename,
	"textDocument/rename":         (*server).rename,
	"textDocument/signatureHelp":  (*server).signatureHelp,
}

// unsupported are the standard requests that answer null: the server does not
// advertise them, but some clients send them regardless.
var unsupported = func() map[string]bool {
	set := map[string]bool{}
	for _, m := range strings.Fields(`
		callHierarchy/incomingCalls callHierarchy/outgoingCalls codeLens/resolve
		completionItem/resolve documentLink/resolve textDocument/codeAction
		textDocument/codeLens textDocument/colorPresentation textDocument/declaration
		 textDocument/documentColor textDocument/documentHighlight
		textDocument/documentLink textDocument/foldingRange textDocument/implementation
		textDocument/linkedEditingRange textDocument/moniker textDocument/onTypeFormatting
		textDocument/prepareCallHierarchy
		textDocument/rangeFormatting
		textDocument/semanticTokens/full textDocument/semanticTokens/full/delta
		textDocument/semanticTokens/range
		textDocument/typeDefinition textDocument/willSaveWaitUntil window/showDocument
		workspace/codeLens/refresh workspace/executeCommand workspace/semanticTokens/refresh
		workspace/symbol workspace/willCreateFiles workspace/willDeleteFiles
		workspace/willRenameFiles`) {
		set[m] = true
	}
	return set
}()

// Run serves one client until it sends exit or closes in. It returns nil if
// the client asked for a shutdown before exit, or closed in between messages.
func Run(ctx context.Context, logger *slog.Logger, in io.Reader, out io.Writer) error {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	s := &server{log: logger, out: out, docs: map[string]*document{}}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	queue := make(chan *message, 1024)
	go s.read(ctx, bufio.NewReader(in), queue)

	for s.writeErr == nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case m := <-queue:
			var bad *rpcError
			switch {
			case m.err == io.EOF:
				return nil
			case errors.As(m.err, &bad):
				if !m.isCall() {
					m.ID = json.RawMessage("null")
				}
				s.send(response{JSONRPC: "2.0", Error: bad, ID: m.ID})
			case m.err != nil:
				return m.err
			case m.Method == "exit":
				if !s.stopped {
					return errors.New("exit without a shutdown request")
				}
				return nil
			case m.Method != "": // else a response, but the server never calls the client
				s.handle(m)
			}
		}
	}
	return fmt.Errorf("writing to the client: %w", s.writeErr)
}

// read queues incoming messages until the stream fails.
func (s *server) read(ctx context.Context, in *bufio.Reader, queue chan<- *message) {
	for {
		var m *message
		body, err := readFrame(in)
		if err != nil {
			m = &message{err: err}
		} else {
			m = decodeMessage(body)
		}
		if m.err == nil && m.Method == "$/cancelRequest" {
			var target struct{ ID json.RawMessage }
			if json.Unmarshal(m.Params, &target) == nil {
				s.pending.CompareAndSwap(string(target.ID), false, true)
			}
			continue
		}
		if m.isCall() && m.Method != "" {
			s.pending.Store(string(m.ID), false)
		}
		select {
		case queue <- m:
		case <-ctx.Done():
			return
		}
		if err != nil {
			return
		}
	}
}

func (s *server) send(v any) {
	if s.writeErr == nil {
		s.writeErr = writeFrame(s.out, v)
	}
}

func (s *server) handle(m *message) {
	s.log.Debug("message", slog.String("method", m.Method), slog.String("id", string(m.ID)))
	cancelled := &rpcError{codeRequestCancelled, "cancelled JSON-RPC"}
	var result any
	err := cancelled
	if v, _ := s.pending.Load(string(m.ID)); v != true {
		result, err = s.dispatch(m)
	}
	if err != nil {
		s.log.Warn("message failed", slog.String("method", m.Method), slog.Any("error", err))
	}
	if !m.isCall() {
		return
	}
	if v, _ := s.pending.LoadAndDelete(string(m.ID)); v == true {
		err = cancelled
	}
	if err != nil {
		result = nil
	} else if result == nil {
		result = json.RawMessage("null")
	}
	s.send(response{JSONRPC: "2.0", Result: result, Error: err, ID: m.ID})
}

// dispatch runs the handler of m. A panic fails that message only.
func (s *server) dispatch(m *message) (result any, err *rpcError) {
	defer func() {
		if r := recover(); r != nil {
			s.log.Error("panic", slog.Any("value", r), slog.String("stack", string(debug.Stack())))
			result, err = nil, &rpcError{codeInternalError, fmt.Sprintf("panic handling %q: %v", m.Method, r)}
		}
	}()

	switch {
	case s.stopped:
		return nil, &rpcError{codeInvalidRequest, "the server is shutting down"}
	case m.Method == "initialize":
		if s.initialized {
			return nil, &rpcError{codeInvalidRequest, "the server is already initialized"}
		}
		s.initialized = true
		return initializeResult{
			Capabilities: serverCapabilities{
				TextDocumentSync:   textDocumentSync{OpenClose: true, Change: 1, Save: saveOptions{true}},
				CompletionProvider: completionOptions{TriggerCharacters: []string{".", ":"}},
				Hover:              true,
				DocumentSymbol:     true,
				DocumentFormatting: true,
				Definition:         true,
				References:         true,
				Rename:             renameOptions{PrepareProvider: true},
				SignatureHelp:      signatureHelpOptions{TriggerCharacters: []string{"(", ","}},
			},
			ServerInfo: serverInfo{"luascript-lsp", version.GetVersionString()},
		}, nil
	case !s.initialized:
		return nil, &rpcError{codeNotInitialized, "the server is not initialized"}
	case m.Method == "shutdown":
		s.stopped = true
		return nil, nil
	case unsupported[m.Method]:
		return nil, nil
	}

	h, ok := handlers[m.Method]
	if !ok {
		if !m.isCall() {
			return nil, nil
		}
		return nil, &rpcError{codeMethodNotFound, "method not found: " + m.Method}
	}
	var p params
	if e := json.Unmarshal(m.Params, &p); e != nil {
		return nil, &rpcError{codeInvalidParams, e.Error()}
	}
	if p.TextDocument.URI == "" {
		return nil, &rpcError{codeInvalidParams, "missing textDocument.uri"}
	}
	result = h(s, &p)
	if failed, ok := result.(*rpcError); ok {
		return nil, failed
	}
	return result, nil
}

func (s *server) doc(p *params) *document { return s.docs[documentKey(p.TextDocument.URI)] }

func (s *server) didOpen(p *params) any {
	d := &document{uri: p.TextDocument.URI, version: p.TextDocument.Version}
	d.setText(p.TextDocument.Text)
	s.docs[documentKey(d.uri)] = d
	s.publish(d)
	return nil
}

func (s *server) didChange(p *params) any {
	if d := s.doc(p); d != nil && len(p.ContentChanges) > 0 {
		for _, c := range p.ContentChanges {
			d.apply(c)
		}
		d.version = p.TextDocument.Version
		s.publish(d)
	}
	return nil
}

func (s *server) didSave(p *params) any {
	if d := s.doc(p); d != nil {
		if p.Text != nil {
			d.setText(*p.Text)
		}
		s.publish(d)
		for _, other := range s.docs {
			if other != d {
				s.publish(other)
			}
		}
	}
	return nil
}

func (s *server) didClose(p *params) any {
	if d := s.doc(p); d != nil {
		delete(s.docs, documentKey(d.uri))
		s.sendDiagnostics(publishDiagnosticsParams{URI: d.uri, Diagnostics: []diagnostic{}})
	}
	return nil
}

func (s *server) publish(d *document) {
	diags := []diagnostic{}
	func() {
		// If a pass panics, the client still gets what the others found.
		defer func() {
			if r := recover(); r != nil {
				s.log.Error("panic in diagnostics", slog.Any("value", r), slog.String("stack", string(debug.Stack())))
			}
		}()
		d.diagnose(s.modules(d), func(x diagnostic) { diags = append(diags, x) })
	}()
	s.sendDiagnostics(publishDiagnosticsParams{d.uri, d.version, diags})
}

func (s *server) sendDiagnostics(p publishDiagnosticsParams) {
	s.send(notification{"2.0", "textDocument/publishDiagnostics", p})
}

func (s *server) hover(p *params) any {
	d := s.doc(p)
	if d == nil {
		return nil
	}
	start, end := wordAt(d.text, d.offset(p.Position))
	if start == end {
		return nil
	}
	word, docs := d.text[start:end], builtins().hover
	text, ok := docs[namespaceBefore(d.text, start)+"."+word]
	if !ok {
		text, ok = docs[word]
	}
	if !ok {
		return nil
	}
	return hover{markdown(text), textRange{d.position(start), d.position(end)}}
}

func (s *server) completion(p *params) any {
	if d := s.doc(p); d != nil {
		start := identStart(d.text, d.offset(p.Position))
		if items := builtins().members[namespaceBefore(d.text, start)]; items != nil {
			return completionList{Items: items}
		}
	}
	return completionList{Items: builtins().top}
}

func (s *server) formatting(p *params) any {
	d := s.doc(p)
	if d == nil {
		return nil
	}
	opts := formatter.Options{Width: 80, Indent: 2}
	if n := p.Options.TabSize; n > 0 {
		opts.Indent = int(min(n, 16))
	}
	out, err := formatter.Format(strings.ReplaceAll(d.text, "\r\n", "\n"), opts)
	if err != nil {
		s.log.Debug("format failed", slog.Any("error", err))
		return nil
	}
	if strings.Contains(d.text, "\r\n") {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	if out == d.text {
		return nil
	}
	return []textEdit{{textRange{End: d.position(len(d.text))}, out}}
}

func (s *server) documentSymbol(p *params) any {
	if d := s.doc(p); d != nil {
		if syms := d.symbols(); syms != nil {
			return syms
		}
	}
	return nil
}
