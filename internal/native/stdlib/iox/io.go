package iox

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

func RegisterIOPreload(v *vm.VM) {
	native.Preload(v, "io", newIO)
}

// fileHandle is the state behind a file table. An unreachable handle needs no
// finalizer of its own: os.File closes itself.
type fileHandle struct {
	f             *os.File
	br            *bufio.Reader
	table         *vm.Table
	closed        bool
	isStd         bool
	removeOnClose bool
}

func openHandle(f *os.File) *fileHandle {
	h := &fileHandle{f: f, br: bufio.NewReader(f)}
	h.table = newFileTable(h)
	return h
}

func stdHandle(f *os.File, readable bool) *fileHandle {
	h := openHandle(f)
	h.isStd = true
	if !readable {
		h.br = nil
	}
	return h
}

func newIO() *vm.Table {
	methods := native.NewMethods("io.")
	m, _ := methods.Object()

	in, out := stdHandle(os.Stdin, true), stdHandle(os.Stdout, false)
	m.Set("stdin", in.table)
	m.Set("stdout", out.table)
	m.Set("stderr", stdHandle(os.Stderr, false).table)

	opened := func(f *os.File, err error) (*fileHandle, []vm.Value) {
		if err != nil {
			return nil, []vm.Value{nil, err.Error()}
		}
		h := openHandle(f)
		return h, []vm.Value{h.table}
	}

	methods.Add("open", func(_ *vm.VM, args []vm.Value) []vm.Value {
		_, res := opened(openMode(vm.StringArg("io.open", 1, args), vm.OptString("io.open", 2, args, "r")))
		return res
	})

	methods.Add("tmpfile", func(*vm.VM, []vm.Value) []vm.Value {
		h, res := opened(os.CreateTemp("", "lsc_tmp_*"))
		if h != nil {
			// Unlink it now where an open file can be, otherwise on close.
			h.removeOnClose = os.Remove(h.f.Name()) != nil
		}
		return res
	})

	methods.Add("lines", func(_ *vm.VM, args []vm.Value) []vm.Value {
		if len(args) == 0 || args[0] == nil {
			if in.closed || in.br == nil {
				panic(vm.Errorf("io.lines: default input is not readable"))
			}
			return linesIter("io:lines:iter", in, nil, false)
		}
		f, err := os.Open(vm.StringArg("io.lines", 1, args))
		if err != nil {
			panic(vm.Errorf("io.lines: %s", err.Error()))
		}
		return linesIter("io:lines:iter", openHandle(f), args[1:], true)
	})

	methods.Add("read", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return readFormats(in, args)
	})
	methods.Add("write", func(v *vm.VM, args []vm.Value) []vm.Value {
		if out.closed {
			panic(vm.Errorf("io.write: default output is closed"))
		}
		return out.write(v, args)
	})
	methods.Add("flush", func(*vm.VM, []vm.Value) []vm.Value {
		return out.flush()
	})

	methods.Add("close", func(_ *vm.VM, args []vm.Value) []vm.Value {
		h := out
		if len(args) >= 1 {
			h = handleFrom(args[0])
		}
		if h == nil {
			return []vm.Value{nil, "io.close: not a file handle"}
		}
		return h.close()
	})

	methods.Add("type", func(_ *vm.VM, args []vm.Value) []vm.Value {
		if len(args) > 0 {
			if h := handleFrom(args[0]); h != nil && h.closed {
				return []vm.Value{"closed file"}
			} else if h != nil {
				return []vm.Value{"file"}
			}
		}
		return []vm.Value{nil}
	})

	redirect := func(name string, current **fileHandle, open func(string) (*os.File, error)) {
		methods.Add(name, func(_ *vm.VM, args []vm.Value) []vm.Value {
			if len(args) == 0 || args[0] == nil {
				return []vm.Value{(*current).table}
			}
			if path, ok := args[0].(string); ok {
				f, err := open(path)
				if err != nil {
					panic(vm.Errorf("io.%s: %s", name, err.Error()))
				}
				*current = openHandle(f)
			} else if h := handleFrom(args[0]); h != nil {
				*current = h
			} else {
				panic(vm.Errorf("io.%s: expected file or filename", name))
			}
			return []vm.Value{(*current).table}
		})
	}
	redirect("input", &in, os.Open)
	redirect("output", &out, os.Create)
	return m.Table
}

func handleFrom(v vm.Value) *fileHandle {
	if t, ok := v.(*vm.Table); ok {
		h, _ := t.Get("__handle").(*fileHandle)
		return h
	}
	return nil
}

func newFileTable(h *fileHandle) *vm.Table {
	methods := native.NewMethods("file:")
	methods.Method("read", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return readFormats(h, args[1:])
	})
	methods.Method("write", func(v *vm.VM, args []vm.Value) []vm.Value {
		return h.write(v, args[1:])
	})
	methods.Method("lines", func(_ *vm.VM, args []vm.Value) []vm.Value {
		if h.br == nil {
			panic(vm.Errorf("file:lines: file is not readable"))
		}
		return linesIter("file:lines:iter", h, args[1:], false)
	})
	methods.Method("seek", func(_ *vm.VM, args []vm.Value) []vm.Value {
		whence := vm.OptString("file:seek", 2, args, "cur")
		w, ok := map[string]int{"set": io.SeekStart, "cur": io.SeekCurrent, "end": io.SeekEnd}[whence]
		if !ok {
			return []vm.Value{nil, "invalid whence: " + whence}
		}
		pos, err := h.seek(vm.OptInt("file:seek", 3, args, 0), w)
		if err != nil {
			return []vm.Value{nil, err.Error()}
		}
		return []vm.Value{pos}
	})
	methods.Method("flush", func(*vm.VM, []vm.Value) []vm.Value { return h.flush() })
	methods.Method("close", func(*vm.VM, []vm.Value) []vm.Value { return h.close() })

	t, mt := methods.Object()
	t.Set("__handle", h)
	// `local f <close> = io.open(path)`: Lua 5.4 file handles close when
	// their to-be-closed variable goes out of scope. A handle the script
	// already closed explicitly is left alone, so this never raises.
	mt.Add("__close", func(*vm.VM, []vm.Value) []vm.Value {
		if !h.closed {
			h.close()
		}
		return nil
	})
	return t.Table
}

// seek moves relative to what the script has consumed, which is behind the
// file's own offset by whatever sits in the read buffer.
func (h *fileHandle) seek(offset int64, whence int) (int64, error) {
	if h.br != nil && whence == io.SeekCurrent {
		offset -= int64(h.br.Buffered())
	}
	pos, err := h.f.Seek(offset, whence)
	if err == nil && h.br != nil {
		h.br.Reset(h.f)
	}
	return pos, err
}

func (h *fileHandle) write(v *vm.VM, values []vm.Value) []vm.Value {
	if h.closed {
		return []vm.Value{nil, "file is closed"}
	}
	if h.br != nil && h.br.Buffered() > 0 {
		if _, err := h.seek(0, io.SeekCurrent); err != nil {
			return []vm.Value{nil, err.Error()}
		}
	}
	for _, value := range values {
		if _, err := h.f.WriteString(vm.ToStringMM(v, value)); err != nil {
			return []vm.Value{nil, err.Error()}
		}
	}
	return []vm.Value{h.table}
}

func (h *fileHandle) flush() []vm.Value {
	if !h.closed && !h.isStd {
		if err := h.f.Sync(); err != nil {
			return []vm.Value{nil, err.Error()}
		}
	}
	return []vm.Value{h.table}
}

func (h *fileHandle) close() []vm.Value {
	switch {
	case h.closed:
		return []vm.Value{nil, "file is already closed"}
	case h.isStd:
		return []vm.Value{true}
	}
	err := h.f.Close()
	h.closed = true
	if h.removeOnClose {
		_ = os.Remove(h.f.Name())
	}
	if err != nil {
		return []vm.Value{nil, err.Error()}
	}
	return []vm.Value{true}
}

func linesIter(name string, h *fileHandle, formats []vm.Value, closeAtEOF bool) []vm.Value {
	return []vm.Value{&vm.GoFunc{Name: name, Fn: func(*vm.VM, []vm.Value) []vm.Value {
		if h.closed {
			return []vm.Value{nil}
		}
		res := readFormats(h, formats)
		if closeAtEOF && res[0] == nil {
			h.close()
		}
		return res
	}}}
}

// readFormats reads one value per format, stopping with a nil at the first
// that fails.
func readFormats(h *fileHandle, formats []vm.Value) []vm.Value {
	if h.closed {
		return []vm.Value{nil, "file is closed"}
	}
	if h.br == nil {
		return []vm.Value{nil, "file is not readable"}
	}
	if len(formats) == 0 {
		formats = []vm.Value{"l"}
	}
	out := make([]vm.Value, 0, len(formats))
	for _, f := range formats {
		v := readFormat(h.br, f)
		out = append(out, v)
		if v == nil {
			break
		}
	}
	return out
}

func readFormat(br *bufio.Reader, format vm.Value) vm.Value {
	if s, ok := format.(string); ok {
		switch strings.TrimPrefix(s, "*") {
		case "l", "L":
			line, err := br.ReadString('\n')
			if err != nil && line == "" {
				return nil
			}
			if !strings.HasSuffix(s, "L") {
				line = strings.TrimRight(strings.TrimSuffix(line, "\n"), "\r")
			}
			return line
		case "a":
			data, _ := io.ReadAll(br)
			return string(data)
		case "n":
			return readNumber(br)
		}
		panic(vm.Errorf("io.read: invalid format %q", s))
	}
	n, ok := vm.ToInteger(format)
	if !ok {
		panic(vm.Errorf("io.read: invalid format"))
	}
	if n < 0 {
		panic(vm.Errorf("io.read: invalid format (negative count)"))
	}
	if n == 0 { // a test for end of file
		if _, err := br.Peek(1); err != nil {
			return nil
		}
		return ""
	}
	data, err := io.ReadAll(io.LimitReader(br, n))
	if err != nil {
		panic(vm.Errorf("io.read: %s", err.Error()))
	}
	if len(data) == 0 {
		return nil
	}
	return string(data)
}

func openMode(path, mode string) (*os.File, error) {
	flag, ok := map[string]int{
		"r":  os.O_RDONLY,
		"w":  os.O_WRONLY | os.O_CREATE | os.O_TRUNC,
		"a":  os.O_WRONLY | os.O_CREATE | os.O_APPEND,
		"r+": os.O_RDWR,
		"w+": os.O_RDWR | os.O_CREATE | os.O_TRUNC,
		"a+": os.O_RDWR | os.O_CREATE | os.O_APPEND,
	}[strings.TrimSuffix(mode, "b")]
	if !ok {
		return nil, fmt.Errorf("invalid mode: %q", strings.TrimSuffix(mode, "b"))
	}
	return os.OpenFile(path, flag, 0644)
}

// maxNumeral is Lua's own limit on how much text a "n" read consumes.
const maxNumeral = 200

// readNumber consumes the longest prefix that looks like a Lua numeral and
// returns its value, or nil if that prefix is not one.
func readNumber(br *bufio.Reader) vm.Value {
	var text []byte
	accept := func(set string) bool {
		c, err := br.ReadByte()
		if err != nil {
			return false
		}
		if len(text) >= maxNumeral || strings.IndexByte(set, c) < 0 {
			_ = br.UnreadByte()
			return false
		}
		text = append(text, c)
		return true
	}
	for accept(" \t\n\r\f\v") {
		text = text[:0]
	}
	digits, exponent := "0123456789", "eE"
	accept("+-")
	if accept("0") && accept("xX") {
		digits, exponent = digits+"abcdefABCDEF", "pP"
	}
	run := func(set string) {
		for accept(set) {
		}
	}
	run(digits)
	if accept(".") {
		run(digits)
	}
	if accept(exponent) {
		accept("+-")
		run("0123456789")
	}
	i, f, isInt, ok := vm.ToNumber(string(text))
	switch {
	case !ok:
		return nil
	case isInt:
		return i
	}
	return f
}
