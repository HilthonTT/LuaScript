package formatter

import (
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
)

type emitter struct {
	trivia []Trivia
	ti     int
}

type Options struct {
	Width  int
	Indent int
}

func (o Options) width() int {
	if o.Width <= 0 {
		return 80
	}
	return o.Width
}

func (o Options) indent() int {
	if o.Indent <= 0 {
		return 2
	}
	return o.Indent
}

func (e *emitter) triviaDoc(t Trivia) Doc {
	switch t.Kind {
	case LineComment:
		return text(normalizeLineComment(t.Text))
	case LongComment:
		return text(strings.ReplaceAll(t.Text, "\r\n", "\n"))
	default:
		return nilDoc()
	}
}

func (e *emitter) block(b *ast.Block, opts Options) Doc {
	content := e.blockContent(b, opts)
	if _, ok := content.(docNil); ok {
		return nilDoc()
	}
	return nest(opts.indent(), concat(hardLine(), content))
}

func (e *emitter) blockContent(b *ast.Block, opts Options) Doc {
	if b == nil {
		return nilDoc()
	}
	var lines []Doc

	// appendTriviaUntil emits what precedes the code on line upto. A comment
	// trailing a statement stays on that statement's line.
	appendTriviaUntil := func(upto int) {
		afterStatement, prevBlank := len(lines) > 0, false
		for ; e.ti < len(e.trivia); e.ti++ {
			t := e.trivia[e.ti]
			if t.Line > upto || t.Line == upto && t.Trailing {
				break
			}
			switch {
			case t.Kind == BlankLine:
				if prevBlank || len(lines) == 0 {
					continue
				}
				lines = append(lines, nilDoc())
			case t.Trailing && afterStatement:
				lines[len(lines)-1] = concat(lines[len(lines)-1], text(" "), e.triviaDoc(t))
			default:
				lines = append(lines, e.triviaDoc(t))
			}
			afterStatement, prevBlank = false, t.Kind == BlankLine
		}
	}

	for i, stmt := range b.Statements {
		appendTriviaUntil(stmt.Line())
		doc := e.statement(stmt, opts)
		if i+1 < len(b.Statements) && statementStartsWithParen(b.Statements[i+1]) {
			doc = concat(doc, text(";"))
		}
		lines = append(lines, doc)
	}
	if b.Return != nil {
		appendTriviaUntil(b.Return.Line())
		lines = append(lines, e.returnStmt(b.Return, opts))
	}
	appendTriviaUntil(b.End)
	for len(lines) > 0 && lines[len(lines)-1] == nilDoc() {
		lines = lines[:len(lines)-1] // no blank line before the closing keyword
	}

	parts := make([]Doc, 0, len(lines)*2)
	for i, ln := range lines {
		if i > 0 {
			parts = append(parts, hardLine())
		}
		parts = append(parts, ln)
	}
	return concat(parts...)
}

func statementStartsWithParen(s ast.Statement) bool {
	switch n := s.(type) {
	case *ast.ExpressionStatement:
		return leadsWithParen(n.Expression)
	case *ast.AssignStatement:
		if len(n.Targets) == 0 {
			return false
		}
		return leadsWithParen(n.Targets[0])
	}
	return false
}

func leadsWithParen(e ast.Expression) bool {
	switch n := e.(type) {
	case *ast.ParenExpression:
		return true
	case *ast.CallExpression:
		return needsPrefixParens(n.Func) || leadsWithParen(n.Func)
	case *ast.MethodCallExpression:
		return needsPrefixParens(n.Object) || leadsWithParen(n.Object)
	case *ast.IndexExpression:
		return needsPrefixParens(n.Object) || leadsWithParen(n.Object)
	case *ast.BinaryExpression:
		return leadsWithParen(n.Left)
	}
	return false
}
