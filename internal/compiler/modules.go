package compiler

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
	"github.com/hilthontt/luascript/v3/internal/compiler/typecheck"
)

type Modules struct {
	Search func(name string) string
	Read   func(path string) ([]byte, error)

	files map[string]*moduleFile
}

type Dependency struct {
	Name, Path, Hash string
}

type moduleFile struct {
	src  string
	hash string

	typed bool
	typ   *typecheck.Type
	deps  []Dependency
}

func (m *Modules) require(deps *[]Dependency) func(name string) *typecheck.Type {
	if m == nil {
		return nil
	}
	return func(name string) *typecheck.Type {
		record := func(d Dependency) {
			if !slices.Contains(*deps, d) {
				*deps = append(*deps, d)
			}
		}
		path := m.Search(name)
		f := m.file(path)
		record(Dependency{name, path, f.hash})
		m.check(f)
		for _, d := range f.deps {
			record(d)
		}
		return f.typ
	}
}

func (m *Modules) Types() func(name string) *typecheck.Type {
	return m.require(new([]Dependency))
}

func (m *Modules) file(path string) *moduleFile {
	if f, ok := m.files[path]; ok {
		return f
	}
	f := &moduleFile{typed: true}
	if path != "" {
		read := m.Read
		if read == nil {
			read = os.ReadFile
		}
		if src, err := read(path); err == nil {
			sum := sha256.Sum256(src)
			f = &moduleFile{src: string(src), hash: hex.EncodeToString(sum[:])}
		}
	}
	if m.files == nil {
		m.files = map[string]*moduleFile{}
	}
	m.files[path] = f
	return f
}

func (m *Modules) check(f *moduleFile) {
	if f.typed {
		return
	}
	f.typed = true
	l := lexer.New(f.src)
	program, err := parser.New(l).ParseProgram()
	if err != nil || l.ModeDirective == "nocheck" {
		return
	}
	f.typ = typecheck.Export(program, typecheck.Options{
		Strict:  l.ModeDirective == "strict",
		Require: m.require(&f.deps),
	})
}

func (m *Modules) Current(deps []Dependency) bool {
	for _, d := range deps {
		if m == nil || m.Search(d.Name) != d.Path || m.file(d.Path).hash != d.Hash {
			return false
		}
	}
	return true
}

func SearchPatterns(dir string) string {
	return dir + "/?.lsc;" + dir + "/?.lua;" + dir + "/?/init.lsc;" + dir + "/?/init.lua"
}

func DefaultSearchPath() string {
	path := SearchPatterns(".") + ";" + SearchPatterns("./src") + ";" + SearchPatterns("./lua_modules")
	if lib := os.Getenv("LUASCRIPT_LIB"); lib != "" {
		path += ";" + SearchPatterns(strings.TrimRight(lib, "/\\"))
	}
	return path
}

func SearchPath(name, path, sep, rep string) (found string, tried []string) {
	if sep != "" && rep != "" {
		name = strings.ReplaceAll(name, sep, rep)
	}
	for tmpl := range strings.SplitSeq(path, ";") {
		if tmpl == "" {
			continue
		}
		full := strings.ReplaceAll(tmpl, "?", name)
		if _, err := os.Stat(full); err == nil {
			return full, nil
		}
		tried = append(tried, full)
	}
	return "", tried
}

func FileModules(dir string) *Modules {
	path := DefaultSearchPath()
	if dir != "" {
		path = SearchPatterns(strings.TrimRight(filepath.ToSlash(dir), "/")) + ";" + path
	}
	return &Modules{Search: func(name string) string {
		found, _ := SearchPath(name, path, ".", "/")
		return found
	}}
}
