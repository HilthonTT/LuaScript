package parser

import (
	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser/errors"
	"github.com/hilthontt/luascript/v3/internal/compiler/token"
)

const structSyntax = "struct Name { field: Type, ... }"

func (p *Parser) parseStructStatement() ast.Statement {
	structTok := p.curToken
	p.nextToken()

	if !p.curTokenIs(token.Ident) {
		p.unexpected("struct",
			"expected a name after 'struct'",
			"syntax: "+structSyntax)
		return nil
	}
	stmt := &ast.StructStatement{
		BaseNode: baseAt(structTok),
		Name:     &ast.Identifier{BaseNode: baseAt(p.curToken), Name: p.curToken.Literal},
	}
	if p.structNames == nil {
		p.structNames = make(map[string]bool)
	}
	p.structNames[stmt.Name.Name] = true
	p.nextToken()

	stmt.TypeParams = p.optionalTypeParams()
	if p.error != nil {
		return nil
	}

	if !p.takeOr(token.LBrace, "struct",
		"expected '{' to open the field list",
		"syntax: "+structSyntax) {
		return nil
	}

	seen := map[string]bool{}
	for !p.curTokenIs(token.RBrace) {
		if p.curTokenIs(token.EOF) {
			p.errorAt(structTok, errors.EndOfFileError, "struct",
				"missing '}' to close struct '"+stmt.Name.Name+"'",
				"close the field list with '}'")
			return nil
		}

		if !p.curTokenIs(token.Ident) {
			p.unexpected("struct",
				"expected a field name",
				"each field is `name: Type`, separated by ',' or ';'")
			return nil
		}
		name, pos := p.curToken.Literal, ast.PosOf(p.curToken)
		if seen[name] {
			p.errorAt(p.curToken, errors.SyntaxError, "struct",
				"duplicate field '"+name+"' in struct '"+stmt.Name.Name+"'",
				"each field name must be unique within its struct")
			return nil
		}
		seen[name] = true
		p.nextToken()

		if !p.takeOr(token.Colon, "struct",
			"expected ':' after field name '"+name+"'",
			"struct fields are always typed: `"+name+": number`") {
			return nil
		}

		fieldType := p.parseType()
		if fieldType == nil {
			return nil
		}
		stmt.Fields = append(stmt.Fields, ast.StructField{Name: name, Pos: pos, Type: fieldType})

		if p.curTokenIs(token.Comma) || p.curTokenIs(token.Semicolon) {
			p.nextToken()
		}
	}

	if len(stmt.Fields) == 0 {
		p.errorAt(structTok, errors.SyntaxError, "struct",
			"struct '"+stmt.Name.Name+"' has no fields",
			"add at least one field: `struct "+stmt.Name.Name+" { value: number }`")
		return nil
	}

	p.nextToken()
	return stmt
}
