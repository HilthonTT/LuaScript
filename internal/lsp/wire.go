// SPDX-FileCopyrightText: 2018 The Go Language Server Authors
// SPDX-License-Identifier: BSD-3-Clause

package lsp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// maxContentLength bounds what one message can make the server hold.
const maxContentLength = 128 << 20

// JSON-RPC and LSP error codes.
const (
	codeParseError       = -32700
	codeInvalidRequest   = -32600
	codeMethodNotFound   = -32601
	codeInvalidParams    = -32602
	codeInternalError    = -32603
	codeNotInitialized   = -32002
	codeRequestCancelled = -32800
	codeRequestFailed    = -32803
)

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *rpcError) Error() string { return e.Message }

// message is an incoming request, notification or response.
type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`

	err error // set when the message could not be read or decoded
}

// isCall reports whether the sender expects a response.
func (m *message) isCall() bool { return len(m.ID) > 0 && string(m.ID) != "null" }

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
	ID      json.RawMessage `json:"id"`
}

type notification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// readFrame returns the body of the next message. After an error the stream
// position is unknown, so no further message can be read. io.EOF means that
// the stream ended between two messages.
func readFrame(r *bufio.Reader) ([]byte, error) {
	length := -1
	for first := true; ; first = false {
		// ReadSlice fails on a line longer than the buffer, which bounds it.
		line, err := r.ReadSlice('\n')
		if err != nil {
			if err == io.EOF && !(first && len(line) == 0) {
				err = io.ErrUnexpectedEOF
			}
			if err == io.EOF {
				return nil, err
			}
			return nil, fmt.Errorf("reading header: %w", err)
		}
		header := strings.TrimSpace(string(line))
		if header == "" {
			break
		}
		name, value, ok := strings.Cut(header, ":")
		if !ok {
			return nil, fmt.Errorf("invalid header line %q", header)
		}
		if strings.EqualFold(strings.TrimSpace(name), "Content-Length") {
			length, err = strconv.Atoi(strings.TrimSpace(value))
			if err != nil || length < 0 || length > maxContentLength {
				return nil, fmt.Errorf("invalid Content-Length %q", value)
			}
		}
	}
	if length < 0 {
		return nil, errors.New("missing Content-Length header")
	}
	// ReadAll grows with the bytes that arrive, so a header that promises a
	// large body does not allocate one.
	body, err := io.ReadAll(io.LimitReader(r, int64(length)))
	if err == nil && len(body) < length {
		err = io.ErrUnexpectedEOF
	}
	if err != nil {
		return nil, fmt.Errorf("reading body: %w", err)
	}
	return body, nil
}

func decodeMessage(body []byte) *message {
	m := &message{}
	if err := json.Unmarshal(body, m); err != nil {
		code := codeInvalidRequest
		if !json.Valid(body) {
			code = codeParseError
		}
		return &message{err: &rpcError{code, err.Error()}}
	}
	validID := len(m.ID) == 0 || !strings.ContainsAny(string(m.ID[:1]), "{[tf")
	if !validID {
		m.ID = nil
	}
	if !validID || m.JSONRPC != "" && m.JSONRPC != "2.0" || m.Method == "" && len(m.ID) == 0 {
		m.err = &rpcError{codeInvalidRequest, "invalid JSON-RPC message"}
	}
	return m
}

func writeFrame(w io.Writer, v any) error {
	body, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = w.Write(append(fmt.Appendf(nil, "Content-Length: %d\r\n\r\n", len(body)), body...))
	return err
}
