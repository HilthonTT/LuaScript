package bccache

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/bytecode"
	"github.com/hilthontt/luascript/v3/internal/version"
)

var buildStamp = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	fi, err := os.Stat(exe)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d:%d", fi.Size(), fi.ModTime().UnixNano())
})

func Disabled() bool {
	return os.Getenv("LUASCRIPT_NOCACHE") != ""
}

func CompileCached(src string, mods *compiler.Modules) (*bytecode.InstructionSet, error) {
	path, ok := "", false
	if !Disabled() {
		path, ok = entryPath(src, mods != nil)
	}
	if ok {
		if main := load(path, mods); main != nil {
			return main, nil
		}
	}
	main, deps, err := compiler.CompileFile(src, mods)
	if err != nil {
		return nil, err
	}
	if ok {
		store(path, main, deps)
	}
	return main, nil
}

func load(path string, mods *compiler.Modules) *bytecode.InstructionSet {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := bufio.NewReader(f)
	header, err := r.ReadBytes('\n')
	if err != nil {
		return nil
	}
	var deps []compiler.Dependency
	if json.Unmarshal(header, &deps) != nil || !mods.Current(deps) {
		return nil
	}
	main, err := bytecode.DeserializeChunk(r)
	if err != nil {
		return nil
	}
	return main
}

func entryPath(src string, typedModules bool) (string, bool) {
	dir := os.Getenv("LUASCRIPT_CACHE_DIR")
	if dir == "" {
		base, err := os.UserCacheDir()
		if err != nil {
			return "", false
		}
		dir = filepath.Join(base, "luascript", "bytecode")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", false
	}
	h := sha256.New()
	fmt.Fprintf(h, "luascript-bc\x00%t\x00%d\x00%d\x00%s\x00%s\x00",
		typedModules, bytecode.SerialVersion, bytecode.InstructionCount, version.GetVersionString(), buildStamp())
	h.Write([]byte(src))
	return filepath.Join(dir, hex.EncodeToString(h.Sum(nil))+".lscb"), true
}

func store(path string, main *bytecode.InstructionSet, deps []compiler.Dependency) {
	header, err := json.Marshal(deps)
	if err != nil {
		return
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".lscb-*")
	if err != nil {
		return
	}
	tmpName := tmp.Name()
	_, serr := tmp.Write(append(header, '\n'))
	if serr == nil {
		serr = bytecode.SerializeChunk(tmp, main)
	}
	cerr := tmp.Close()
	if serr != nil || cerr != nil {
		os.Remove(tmpName)
		return
	}
	if err := os.Rename(tmpName, path); err != nil {
		os.Remove(tmpName)
	}
}
