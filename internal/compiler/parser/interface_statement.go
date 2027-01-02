package parser

import (
	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/token"
)

const interfaceSyntax = "interface Name { field: Type, method: (self) -> Type }"

func (p *Parser) parseInterfaceStatement() ast.Statement {
	ifaceTok := p.curToken
	p.nextToken()

	if !p.curTokenIs(token.Ident) {
		p.unexpected("interface",
			"expected a name after 'interface'",
			"syntax: "+interfaceSyntax)
		return nil
	}
	name, pos := p.curToken.Literal, ast.PosOf(p.curToken)
	p.nextToken()

	typeParams := p.optionalTypeParams()
	if p.error != nil {
		return nil
	}

	if !p.curTokenIs(token.LBrace) {
		p.unexpected("interface",
			"expected '{' to open the interface body",
			"syntax: "+interfaceSyntax)
		return nil
	}
	target := p.parseTableType()
	if target == nil {
		return nil
	}
	return &ast.TypeAliasStatement{
		BaseNode:    baseAt(ifaceTok),
		Name:        name,
		NamePos:     pos,
		TypeParams:  typeParams,
		Target:      target,
		IsInterface: true,
	}
}
