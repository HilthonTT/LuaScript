package ast

import (
	"bytes"

	"github.com/hilthontt/luascript/v3/internal/compiler/token"
)

type BaseNode struct {
	Token token.Token
}

type Pos struct{ Line, Column int }

func PosOf(tok token.Token) Pos { return Pos{tok.Line, tok.Column} }

func (b *BaseNode) Line() int {
	return b.Token.Line
}

// Node is any statement, expression or type.
type Node interface {
	TokenLiteral() string
	String() string
	Line() int
}

type Statement interface {
	Node
	statementNode()
}

type Expression interface {
	Node
	expressionNode()
}

type Program struct {
	Block *Block
}

func (p *Program) TokenLiteral() string {
	if p.Block == nil {
		return ""
	}
	return p.Block.TokenLiteral()
}

func (p *Program) String() string {
	var out bytes.Buffer
	if p.Block != nil {
		out.WriteString(p.Block.String())
	}
	return out.String()
}

func (p *Program) Line() int {
	if p.Block == nil {
		return 0
	}
	return p.Block.Line()
}
