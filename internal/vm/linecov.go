package vm

import (
	"path/filepath"
	"sort"

	"github.com/hilthontt/luascript/v3/internal/compiler/bytecode"
)

type LineCoverage struct {
	Line  int
	Count uint64
}

type FileCoverage struct {
	Path  string
	Lines []LineCoverage
}

type coverageUnit struct {
	path   string
	protos []*bytecode.InstructionSet
}

type Coverage struct {
	units  []coverageUnit
	counts map[*bytecode.InstructionSet][]uint64
}

func NewCoverage() *Coverage {
	return &Coverage{counts: map[*bytecode.InstructionSet][]uint64{}}
}

func (v *VM) SetCoverage(c *Coverage) { v.coverage = c }

func (c *Coverage) addFile(path string, main *bytecode.InstructionSet) {
	if c == nil {
		return
	}
	unit := coverageUnit{path: ResolvePath(path)}
	var add func(p *bytecode.InstructionSet)
	add = func(p *bytecode.InstructionSet) {
		c.counts[p] = make([]uint64, len(p.Instructions))
		unit.protos = append(unit.protos, p)
		for _, child := range p.Protos {
			add(child)
		}
	}
	add(main)
	c.units = append(c.units, unit)
}

func (c *Coverage) Files() []FileCoverage {
	totals := map[string]map[int]uint64{}
	for _, u := range c.units {
		load := map[int]uint64{}
		for _, p := range u.protos {
			counts := c.counts[p]
			for ip, ins := range p.Instructions {
				if line := ins.SourceLine(); line > 0 && ins.Opcode != bytecode.Leave {
					load[line] = max(load[line], counts[ip])
				}
			}
		}
		if totals[u.path] == nil {
			totals[u.path] = map[int]uint64{}
		}
		for line, n := range load {
			totals[u.path][line] += n
		}
	}

	files := make([]FileCoverage, 0, len(totals))
	for path, lines := range totals {
		f := FileCoverage{Path: path, Lines: make([]LineCoverage, 0, len(lines))}
		for line, n := range lines {
			f.Lines = append(f.Lines, LineCoverage{line, n})
		}
		sort.Slice(f.Lines, func(i, j int) bool { return f.Lines[i].Line < f.Lines[j].Line })
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files
}

func ResolvePath(path string) string {
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real
	}
	return path
}

func (v *VM) execLoopCovered(entryDepth int) {
	var proto *bytecode.InstructionSet
	var counts []uint64
	for len(v.frames) >= entryDepth {
		f := v.frames[len(v.frames)-1]
		if f.Closure.Proto != proto {
			proto = f.Closure.Proto
			counts = v.coverage.counts[proto]
		}
		if f.IP >= len(proto.Instructions) {
			v.unwindFrame(f, nil)
			continue
		}
		if counts != nil {
			counts[f.IP]++
		}
		ins := proto.Instructions[f.IP]
		f.IP++
		v.dispatch(f, ins)
	}
}
