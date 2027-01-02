package lsp

import (
	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/analyze"
	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
	"github.com/hilthontt/luascript/v3/internal/compiler/typecheck"
)

// diagnose reports the syntax errors of the document or, if it parses, its type
// errors and analyzer findings.
func (d *document) diagnose(mods *compiler.Modules, report func(diagnostic)) {
	l := lexer.New(d.text)
	program, errs := parser.New(l).ParseRecovering()
	for _, e := range errs {
		report(diagnostic{d.span(e.Issue.Line, e.Issue.Column), severityError, "syntax", "luascript", e.Error()})
	}
	if len(errs) > 0 {
		return
	}
	if l.ModeDirective != "nocheck" {
		for _, e := range typecheck.Check(program, typecheck.Options{Strict: l.ModeDirective == "strict", Require: mods.Types()}) {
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
