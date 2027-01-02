package parser

import (
	"fmt"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser/errors"
	"github.com/hilthontt/luascript/v3/internal/compiler/token"
)

func (p *Parser) parseIfStatement() ast.Statement {
	tok := p.curToken
	p.nextToken()

	stmt := &ast.IfStatement{BaseNode: baseAt(tok)}

	cond := p.parseExpression()
	if !p.takeOr(token.Then, "if",
		"expected 'then' after the condition",
		"syntax: `if <cond> then <body> [elseif ...] [else ...] end`") {
		return nil
	}
	body := p.parseBlock()
	stmt.Clauses = append(stmt.Clauses, ast.IfClause{Condition: cond, Body: body})

	for p.curTokenIs(token.ElseIf) {
		elseifTok := p.curToken
		p.nextToken()
		c := p.parseExpression()
		if !p.takeOr(token.Then, "if",
			"expected 'then' after 'elseif' condition",
			fmt.Sprintf("the 'elseif' on line %d needs a 'then' before its body", elseifTok.Line)) {
			return nil
		}
		b := p.parseBlock()
		stmt.Clauses = append(stmt.Clauses, ast.IfClause{Condition: c, Body: b})
	}

	if p.curTokenIs(token.Else) {
		p.nextToken()
		stmt.Else = p.parseBlock()
	}

	if !p.curTokenIs(token.End) {
		p.errorAt(tok, errors.UnexpectedTokenError, "if",
			fmt.Sprintf("missing 'end' to close 'if' started on line %d", tok.Line),
			"")
		return nil
	}
	p.nextToken()
	return stmt
}

func (p *Parser) parseWhileStatement() ast.Statement {
	tok := p.curToken
	p.nextToken()

	cond := p.parseExpression()
	if !p.takeOr(token.Do, "while",
		"expected 'do' after the condition",
		"syntax: `while <cond> do <body> end`") {
		return nil
	}
	p.loopDepth++
	body := p.parseBlock()
	p.loopDepth--
	if !p.curTokenIs(token.End) {
		p.errorAt(tok, errors.UnexpectedTokenError, "while",
			fmt.Sprintf("missing 'end' to close 'while' started on line %d", tok.Line),
			"")
		return nil
	}
	p.nextToken()
	return &ast.WhileStatement{BaseNode: baseAt(tok), Condition: cond, Body: body}
}

func (p *Parser) parseRepeatStatement() ast.Statement {
	tok := p.curToken
	p.nextToken()

	p.loopDepth++
	body := p.parseBlock()
	p.loopDepth--
	if !p.curTokenIs(token.Until) {
		p.errorAt(tok, errors.UnexpectedTokenError, "repeat",
			fmt.Sprintf("missing 'until' to close 'repeat' started on line %d, got %s",
				tok.Line, describeToken(p.curToken)),
			"syntax: `repeat <body> until <cond>` — the loop condition is checked AFTER the body")
		return nil
	}
	p.nextToken()
	cond := p.parseExpression()
	return &ast.RepeatStatement{BaseNode: baseAt(tok), Body: body, Condition: cond}
}

func (p *Parser) parseDoStatement() ast.Statement {
	tok := p.curToken
	p.nextToken()
	body := p.parseBlock()
	if !p.curTokenIs(token.End) {
		p.errorAt(tok, errors.UnexpectedTokenError, "do",
			fmt.Sprintf("missing 'end' to close 'do' block started on line %d", tok.Line),
			"")
		return nil
	}
	p.nextToken()
	return &ast.DoStatement{BaseNode: baseAt(tok), Body: body}
}

func (p *Parser) parseForStatement() ast.Statement {
	tok := p.curToken
	p.nextToken()

	if !p.curTokenIs(token.Ident) {
		p.unexpected("for",
			"expected loop-variable name after 'for'",
			"syntax: `for i = 1, 10 do ... end` (numeric) or `for k, v in pairs(t) do ... end` (generic)")
		return nil
	}
	first := p.curToken
	firstName := first.Literal
	p.nextToken()

	switch p.curToken.Type {
	case token.Assign:
		return p.parseNumericFor(tok, first)
	case token.Comma, token.In:
		return p.parseGenericFor(tok, first)
	}
	p.errorAt(p.curToken, errors.SyntaxError, "for",
		fmt.Sprintf("expected '=', ',', or 'in' after `for %s`, got %s",
			firstName, describeToken(p.curToken)),
		"use `for "+firstName+" = start, stop[, step]` for a numeric loop, or `for "+firstName+", ... in expr` for a generic one")
	return nil
}

func (p *Parser) parseNumericFor(tok, nameTok token.Token) ast.Statement {
	name := nameTok.Literal
	p.nextToken()
	start := p.parseExpression()
	if !p.takeOr(token.Comma, "for",
		"expected ',' after the start expression in numeric 'for'",
		"syntax: `for "+name+" = <start>, <stop>[, <step>] do ... end`") {
		return nil
	}
	limit := p.parseExpression()
	var step ast.Expression
	if p.curTokenIs(token.Comma) {
		p.nextToken()
		step = p.parseExpression()
	}
	if !p.takeOr(token.Do, "for",
		"expected 'do' after the numeric 'for' header",
		"syntax: `for "+name+" = <start>, <stop>[, <step>] do ... end`") {
		return nil
	}
	p.loopDepth++
	body := p.parseBlock()
	p.loopDepth--
	if !p.curTokenIs(token.End) {
		p.errorAt(tok, errors.UnexpectedTokenError, "for",
			fmt.Sprintf("missing 'end' to close numeric 'for' started on line %d", tok.Line),
			"")
		return nil
	}
	p.nextToken()
	return &ast.NumericForStatement{
		BaseNode: baseAt(tok),
		Name:     name,
		NamePos:  ast.PosOf(nameTok),
		Start:    start,
		Limit:    limit,
		Step:     step,
		Body:     body,
	}
}

func (p *Parser) parseGenericFor(tok, first token.Token) ast.Statement {
	names := []string{first.Literal}
	namePos := []ast.Pos{ast.PosOf(first)}
	for p.curTokenIs(token.Comma) {
		p.nextToken()
		if !p.curTokenIs(token.Ident) {
			p.unexpected("for",
				"expected another loop-variable name after ','",
				"in a generic-for, all names go before `in`: `for k, v in pairs(t) do ... end`")
			return nil
		}
		names = append(names, p.curToken.Literal)
		namePos = append(namePos, ast.PosOf(p.curToken))
		p.nextToken()
	}
	if !p.takeOr(token.In, "for",
		"expected 'in' after generic-for variables",
		"syntax: `for k, v in pairs(t) do ... end`") {
		return nil
	}
	exprs := p.parseExpressionList()
	if !p.takeOr(token.Do, "for",
		"expected 'do' after the generic-for expression",
		"syntax: `for k, v in pairs(t) do ... end`") {
		return nil
	}
	p.loopDepth++
	body := p.parseBlock()
	p.loopDepth--
	if !p.curTokenIs(token.End) {
		p.errorAt(tok, errors.UnexpectedTokenError, "for",
			fmt.Sprintf("missing 'end' to close generic 'for' started on line %d", tok.Line),
			"")
		return nil
	}
	p.nextToken()
	return &ast.GenericForStatement{
		BaseNode: baseAt(tok),
		Names:    names,
		NamePos:  namePos,
		Exprs:    exprs,
		Body:     body,
	}
}
