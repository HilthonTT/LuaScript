package parser

import (
	"fmt"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser/errors"
	"github.com/hilthontt/luascript/v3/internal/compiler/token"
)

const maxRecoveredErrors = 20

func (p *Parser) ParseRecovering() (program *ast.Program, errs []*errors.Error) {
	p.recovering = true
	program = &ast.Program{Block: &ast.Block{}}
	defer func() {
		if r := recover(); r != nil {
			if p.error == nil {
				p.errorAt(p.curToken, errors.SyntaxError, "", fmt.Sprintf("unexpected input (%v)", r), "")
			}
			errs = append(p.errors, p.error)
		}
	}()
	p.nextToken()
	p.nextToken()
	program.Block = p.parseBlock()
	for p.error == nil && !p.curTokenIs(token.EOF) {
		p.errorAt(p.curToken, errors.UnexpectedTokenError, "",
			"unexpected "+describeToken(p.curToken)+" after end of chunk",
			"if this is meant to be a statement, check the previous block — an `end`, `then`, or `do` may be missing")
		p.resync(p.curToken, p.consumed, false)
		rest := p.parseBlock()
		program.Block.Statements = append(program.Block.Statements, rest.Statements...)
		program.Block.Return, program.Block.End = rest.Return, rest.End
	}
	if p.error != nil {
		p.errors = append(p.errors, p.error)
	}
	return program, p.errors
}

func (p *Parser) resync(first token.Token, mark int, block bool) {
	p.errors = append(p.errors, p.error)
	p.error = nil
	if len(p.errors) >= maxRecoveredErrors {
		for !p.curTokenIs(token.EOF) {
			p.nextToken()
		}
		return
	}
	line := p.curToken.Line
	if p.consumed == mark {
		p.nextToken()
	} else if p.curToken.Line != first.Line && p.curToken.Column <= first.Column {
		line = 0
	}
	for !p.curTokenIs(token.EOF) {
		if p.curToken.Line != line && p.curToken.Column <= first.Column {
			if p.curToken.Column < first.Column || !block {
				return
			}
			switch p.curToken.Type {
			case token.End:
				p.nextToken()
				return
			case token.Else, token.ElseIf, token.Catch, token.Until:
			default:
				return
			}
		}
		line = p.curToken.Line
		p.nextToken()
	}
}

func opensBlock(t token.Token) bool {
	switch t.Type {
	case token.Function, token.If, token.While, token.For, token.Do, token.Repeat,
		token.Match, token.Enum, token.Try:
		return true
	}
	return false
}
