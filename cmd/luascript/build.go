package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/diag"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
	"github.com/hilthontt/luascript/v3/internal/version"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

const (
	trailerMagic    = "LUASCRIPT01"
	trailerMagicLen = len(trailerMagic)
	trailerFixedLen = trailerMagicLen + 8 + 2

	maxPayloadBytes = 64 * 1024 * 1024
	maxVersionBytes = 256
)

// trailer locates the script appended to a bundled binary, which ends with the
// script, the version, the length of each, and the magic.
type trailer struct {
	scriptOff, versionOff int64
	scriptLen, versionLen int64
}

func readTrailer(r io.ReaderAt, size int64) (t trailer, found bool, err error) {
	if size < int64(trailerFixedLen) {
		return t, false, nil
	}
	tail := make([]byte, trailerFixedLen)
	if _, err := r.ReadAt(tail, size-int64(trailerFixedLen)); err != nil {
		return t, false, fmt.Errorf("read trailer: %w", err)
	}
	if string(tail[10:]) != trailerMagic {
		return t, false, nil
	}
	scriptLen := binary.LittleEndian.Uint64(tail[2:])
	if scriptLen > maxPayloadBytes {
		return t, false, fmt.Errorf("embedded script too large: %d bytes", scriptLen)
	}
	t.scriptLen, t.versionLen = int64(scriptLen), int64(binary.LittleEndian.Uint16(tail))
	if t.versionLen == 0 || t.versionLen > maxVersionBytes {
		return t, false, fmt.Errorf("invalid embedded version length: %d", t.versionLen)
	}
	t.versionOff = size - int64(trailerFixedLen) - t.versionLen
	t.scriptOff = t.versionOff - t.scriptLen
	if t.scriptOff < 0 {
		return t, false, fmt.Errorf("trailer claims more bytes (%d) than file holds (%d)", size-t.scriptOff, size)
	}
	return t, true, nil
}

func readPayloadFrom(r io.ReaderAt, size int64) (string, bool, error) {
	t, found, err := readTrailer(r, size)
	if !found {
		return "", false, err
	}
	data := make([]byte, t.scriptLen+t.versionLen)
	if _, err := r.ReadAt(data, t.scriptOff); err != nil {
		return "", false, fmt.Errorf("read embedded script: %w", err)
	}
	if ver := string(data[t.scriptLen:]); ver != version.Version {
		return "", false, fmt.Errorf("bundled with luascript %q, this is luascript %q", ver, version.Version)
	}
	return string(data[:t.scriptLen]), true, nil
}

// stubOffsetFrom gives the length of the interpreter without any payload.
func stubOffsetFrom(r io.ReaderAt, size int64) (int64, error) {
	t, found, err := readTrailer(r, size)
	if err != nil || !found {
		return size, err
	}
	return t.scriptOff, nil
}

func readEmbeddedPayload() (string, bool, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", false, err
	}
	f, err := os.Open(exe)
	if err != nil {
		return "", false, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return "", false, err
	}
	return readPayloadFrom(f, info.Size())
}

func runBundled(src string) int {
	v := vm.New()
	registerAllNatives(v)
	var tests scriptTestTracker
	tests.install(v)

	chunks, err := compiler.CompileToInstructions(src, parser.NormalMode)
	if err != nil {
		return fail("luascript:", err)
	}
	if len(chunks) == 0 {
		return 0
	}
	return scriptExitCode(v.Run(chunks[0]), &tests)
}

func runBuild(argv []string) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	out := fs.String("o", "", "output binary path (required)")
	if code, ok := parseFlags(fs, argv); !ok {
		return code
	}
	args := fs.Args()
	if len(args) != 1 || *out == "" {
		fmt.Fprintln(os.Stderr, "usage: luascript build -o <output> <script.lsc>")
		return 2
	}
	scriptPath := args[0]

	src, err := os.ReadFile(scriptPath)
	if err != nil {
		return fail("build:", err)
	}

	if len(src) > maxPayloadBytes {
		return fail("build:", fmt.Errorf("%s is larger than the %d bytes a bundle can hold", scriptPath, maxPayloadBytes))
	}
	if sameFile(scriptPath, *out) {
		return fail("build:", fmt.Errorf("the output %s is the script itself", *out))
	}

	if _, _, err := compiler.CompileFile(string(src), compiler.FileModules(filepath.Dir(scriptPath))); err != nil {
		return fail("build:", diag.InFile(err, scriptPath))
	}

	exe, err := os.Executable()
	if err != nil {
		return fail("build: locate luascript:", err)
	}
	stubAll, err := os.ReadFile(exe)
	if err != nil {
		return fail("build: read luascript:", err)
	}

	stubLen, err := stubOffsetFrom(bytes.NewReader(stubAll), int64(len(stubAll)))
	if err != nil {
		return fail("build: inspect luascript:", err)
	}
	stub := stubAll[:stubLen]

	buf := make([]byte, 0, len(stub)+len(src)+len(version.Version)+trailerFixedLen)
	buf = append(buf, stub...)
	buf = append(buf, src...)
	buf = append(buf, version.Version...)
	buf = binary.LittleEndian.AppendUint16(buf, uint16(len(version.Version)))
	buf = binary.LittleEndian.AppendUint64(buf, uint64(len(src)))
	buf = append(buf, trailerMagic...)

	err = os.WriteFile(*out, buf, 0o755)
	if err == nil {
		err = os.Chmod(*out, 0o755) // an existing file kept its old mode
	}
	if err != nil {
		return fail("build: write output:", err)
	}
	return 0
}

func sameFile(a, b string) bool {
	infoA, errA := os.Stat(a)
	infoB, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(infoA, infoB)
}
