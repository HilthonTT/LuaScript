package compression

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"compress/zlib"
	"errors"
	"io"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/native"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

const maxDecodeBytes = 256 << 20

func inflate(site string, r io.Reader) (string, error) {
	out, err := io.ReadAll(io.LimitReader(r, maxDecodeBytes+1))
	if err != nil {
		return "", err
	}
	if int64(len(out)) > maxDecodeBytes {
		return "", vm.Errorf("%s: decompressed output exceeds %d bytes", site, int64(maxDecodeBytes))
	}
	return string(out), nil
}

func addStdCodecs(methods native.Methods) {
	codec := func(name string, newWriter func(io.Writer, int) (io.WriteCloser, error), newReader func(io.Reader) (io.ReadCloser, error)) {
		encode, decode := "compression."+name+"_encode", "compression."+name+"_decode"
		methods.Add(name+"_encode", func(_ *vm.VM, args []vm.Value) []vm.Value {
			data := vm.StringArg(encode, 1, args)
			var buf bytes.Buffer
			w, err := newWriter(&buf, optLevel(encode, 2, args))
			native.Must(encode, err)
			_, err = io.WriteString(w, data)
			native.Must(encode, errors.Join(err, w.Close()))
			return []vm.Value{buf.String()}
		})
		methods.Add(name+"_decode", func(_ *vm.VM, args []vm.Value) []vm.Value {
			r, err := newReader(strings.NewReader(vm.StringArg(decode, 1, args)))
			native.Must(decode, err)
			out, err := inflate(decode, r)
			native.Must(decode, err)
			return []vm.Value{out}
		})
	}
	codec("gzip",
		func(w io.Writer, level int) (io.WriteCloser, error) { return gzip.NewWriterLevel(w, level) },
		func(r io.Reader) (io.ReadCloser, error) { return gzip.NewReader(r) })
	codec("zlib",
		func(w io.Writer, level int) (io.WriteCloser, error) { return zlib.NewWriterLevel(w, level) },
		zlib.NewReader)
	codec("deflate",
		func(w io.Writer, level int) (io.WriteCloser, error) { return flate.NewWriter(w, level) },
		func(r io.Reader) (io.ReadCloser, error) { return flate.NewReader(r), nil })

	methods.Add("rle_encode", func(_ *vm.VM, args []vm.Value) []vm.Value {
		return []vm.Value{string(rleEncode([]byte(vm.StringArg("compression.rle_encode", 1, args))))}
	})
	methods.Add("rle_decode", func(_ *vm.VM, args []vm.Value) []vm.Value {
		out, err := rleDecode("compression.rle_decode", []byte(vm.StringArg("compression.rle_decode", 1, args)))
		if err != nil {
			panic(err)
		}
		return []vm.Value{string(out)}
	})
}

func optLevel(site string, n int, args []vm.Value) int {
	if n < 1 || n > len(args) || args[n-1] == nil {
		return flate.DefaultCompression
	}
	lvl := vm.IntArg(site, n, args)
	if lvl < int64(flate.HuffmanOnly) || lvl > int64(flate.BestCompression) {
		panic(vm.Errorf("%s: level %d out of range (%d..%d)", site, lvl, flate.HuffmanOnly, flate.BestCompression))
	}
	return int(lvl)
}
