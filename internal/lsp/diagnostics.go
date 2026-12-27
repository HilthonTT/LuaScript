package lsp

import (
	"regexp"
	"strconv"

	"github.com/hilthontt/luascript/v3/internal/compiler/analyze"
	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
	"github.com/hilthontt/luascript/v3/internal/compiler/typecheck"
)

// diagnose reports the syntax error of the document or, if it parses, its type
// errors and analyzer findings.
func (d *document) diagnose(report func(diagnostic)) {
	l := lexer.New(d.text)
	program, perr := parser.New(l).ParseProgram()
	if perr != nil {
		report(diagnostic{d.span(errorPosition(perr.Error())), severityError, "syntax", "luascript", perr.Error()})
		return
	}
	if l.ModeDirective != "nocheck" {
		for _, e := range typecheck.Check(program, typecheck.Options{Strict: l.ModeDirective == "strict"}) {
			report(diagnostic{d.span(e.Line, 0), severityError, e.Code, "luascript-types", e.Format()})
		}
	}
	if rep, err := analyze.Analyze(d.text, analyze.Options{}); err == nil {
		for _, f := range rep.Findings {
			report(diagnostic{d.span(f.Line, 0), severityOf(f.Severity), f.Rule, "luascript-" + f.Pass, f.Message})
		}
	}
}

func severityOf(s analyze.Severity) int {
	switch s {
	case analyze.SeverityError:
		return severityError
	case analyze.SeverityWarning:
		return severityWarning
	}
	return severityInformation
}

var errorPositionRe = regexp.MustCompile(`at line (\d+)(?:, column (\d+))?`)

// errorPosition reads the position out of a syntax error. The parser puts it
// after any source text that it quotes, so the last match is the real one.
func errorPosition(msg string) (line, col int) {
	all := errorPositionRe.FindAllStringSubmatch(msg, -1)
	if all == nil {
		return 1, 0
	}
	m := all[len(all)-1]
	line, _ = strconv.Atoi(m[1])
	col, _ = strconv.Atoi(m[2])
	return max(line, 1), col
}
