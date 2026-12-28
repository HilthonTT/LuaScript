package testrunner

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/pkgmanager"
	"github.com/hilthontt/luascript/v3/internal/vm"
)

type FileCoverage struct {
	Path    string
	Covered int
	Lines   []vm.LineCoverage
}

func collectCoverage(cov *vm.Coverage) []FileCoverage {
	wd := vm.ResolvePath(".")
	var out []FileCoverage
	for _, f := range cov.Files() {
		path := displayPath(wd, f.Path)
		if len(f.Lines) == 0 || slices.Contains(strings.Split(filepath.ToSlash(path), "/"), pkgmanager.ModulesDir) {
			continue
		}
		fc := FileCoverage{Path: path, Lines: f.Lines}
		for _, l := range f.Lines {
			if l.Count > 0 {
				fc.Covered++
			}
		}
		out = append(out, fc)
	}
	return out
}

func displayPath(wd, path string) string {
	rel, err := filepath.Rel(wd, path)
	if err != nil || !filepath.IsLocal(rel) {
		return path
	}
	return rel
}

func missedLines(lines []vm.LineCoverage) string {
	var ranges []string
	for i := 0; i < len(lines); i++ {
		if lines[i].Count > 0 {
			continue
		}
		first := lines[i].Line
		for i+1 < len(lines) && lines[i+1].Count == 0 {
			i++
		}
		if last := lines[i].Line; last != first {
			ranges = append(ranges, fmt.Sprintf("%d-%d", first, last))
		} else {
			ranges = append(ranges, fmt.Sprint(first))
		}
	}
	return strings.Join(ranges, ", ")
}

func percent(covered, total int) string {
	tenths := covered * 1000 / total
	return fmt.Sprintf("%d.%d%%", tenths/10, tenths%10)
}

func (r *reporter) coverage(files []FileCoverage) {
	r.printf("\n%s\n", r.c.wrap(r.c.bold, "coverage"))
	if len(files) == 0 {
		r.printf("  no modules were loaded by the tests\n")
		return
	}
	width := len("total")
	for _, f := range files {
		width = min(max(width, len(f.Path)), nameColumn)
	}
	var covered, total int
	for _, f := range files {
		covered += f.Covered
		total += len(f.Lines)
		color, missed := r.c.green, ""
		if f.Covered < len(f.Lines) {
			color = r.c.yellow
			missed = "  " + r.c.wrap(r.c.dim, "missed "+missedLines(f.Lines))
		}
		r.printf("  %-*s  %s  %d/%d lines%s\n", width, f.Path,
			r.c.wrap(color, fmt.Sprintf("%6s", percent(f.Covered, len(f.Lines)))), f.Covered, len(f.Lines), missed)
	}
	r.printf("  %-*s  %6s  %d/%d lines\n", width, "total", percent(covered, total), covered, total)
}

func writeLCOV(w io.Writer, files []FileCoverage) error {
	b := bufio.NewWriter(w)
	for _, f := range files {
		fmt.Fprintf(b, "TN:\nSF:%s\n", filepath.ToSlash(f.Path))
		for _, l := range f.Lines {
			fmt.Fprintf(b, "DA:%d,%d\n", l.Line, l.Count)
		}
		fmt.Fprintf(b, "LF:%d\nLH:%d\nend_of_record\n", len(f.Lines), f.Covered)
	}
	return b.Flush()
}

func writeCoverProfile(path string, files []FileCoverage) error {
	out, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := writeLCOV(out, files); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
