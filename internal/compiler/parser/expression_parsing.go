package parser

import (
	"fmt"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser/errors"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser/precedence"
	"github.com/hilthontt/luascript/v3/internal/compiler/token"
)

func (p *Parser) parseExpression() ast.Expression {
	return p.parseExpressionPrec(precedence.Lowest)
}

func (p *Parser) parseExpressionPrec(minPrec int) ast.Expression {
	if p.enterDepth("expression") {
		return nil
	}
	defer p.leaveDepth()
	outerHeight := p.exprHeight
	p.exprHeight = 0
	left := p.parsePrefix()
	if left == nil {
		return nil
	}
	height := p.exprHeight + 1
	// grow folds the height of the operand just parsed into the chain; each
	// loop iteration wraps left in one more node.
	grow := func() bool {
		height = max(height, p.exprHeight) + 1
		p.exprHeight = 0
		return p.growHeight(height)
	}
	defer func() { p.exprHeight = max(outerHeight, height) }()
	p.exprHeight = 0
	for {
		if precedence.Call > minPrec && p.curTokenIs(token.Question) &&
			(p.peekTokenIs(token.LBracket) || p.peekTokenIs(token.Colon)) {
			left = p.parseOptionalSuffix(left)
			if left == nil || grow() {
				return nil
			}
			continue
		}
		if precedence.Call > minPrec && (p.curTokenIs(token.LBrace) || p.curTokenIs(token.String) || p.curTokenIs(token.InterpString)) {
			left = p.parseCallWithSingleArg(left)
			if left == nil || grow() {
				return nil
			}
			continue
		}
		if p.curTokenIs(token.Label) && p.peekTokenIs(token.Ident) && p.peek2Token().Type == token.Label {
			break
		}
		curPrec, ok := precedence.LookupTable[p.curToken.Type]
		if !ok || curPrec <= minPrec {
			break
		}
		left = p.parseInfix(left, curPrec)
		if left == nil || grow() {
			return nil
		}
	}
	return left
}

func (p *Parser) parsePrefix() ast.Expression {
	switch p.curToken.Type {
	case token.Nil:
		exp := &ast.NilLiteral{BaseNode: baseAt(p.curToken)}
		p.nextToken()
		return exp
	case token.True:
		return p.parseTrueLiteral()
	case token.False:
		return p.parseFalseLiteral()
	case token.Int:
		return p.parseIntegerLiteral()
	case token.Float:
		return p.parseFloatLiteral()
	case token.String, token.InterpString:
		return p.parseStringLiteral()
	case token.Vararg:
		return p.parseVarArg()
	case token.Ident:
		return p.parseIdent()
	case token.LParen:
		return p.parseParenExpression()
	case token.LBrace:
		return p.parseTableConstructor()
	case token.Function:
		return p.parseFunctionExpression()
	case token.If:
		return p.parseIfExpression()
	case token.Minus, token.Not, token.Hash, token.Tilde:
		return p.parseUnaryExpression()
	}

	hint := ""
	switch p.curToken.Type {
	case token.End, token.Then, token.Else, token.ElseIf, token.Until, token.Do:
		hint = "this keyword closes a block — an expression appears to be missing before it"
	case token.RParen, token.RBracket, token.RBrace:
		hint = "stray closing " + describeToken(p.curToken) + " — check earlier delimiters for a missing opener"
	case token.Comma:
		hint = "stray ',' — did you finish writing the previous expression?"
	case token.Assign:
		hint = "'=' is assignment, not equality; use '==' for comparison"
	case token.EOF:
		hint = "the source ends here while an expression was expected"
	}
	p.errorAt(p.curToken, errors.SyntaxError, "",
		"unexpected "+describeToken(p.curToken)+" at start of expression",
		hint)
	return nil
}

func (p *Parser) parseInfix(left ast.Expression, opPrec int) ast.Expression {
	switch p.curToken.Type {
	case token.LParen:
		return p.parseCall(left)
	case token.LBracket:
		return p.parseIndexBracket(left)
	case token.Dot:
		return p.parseIndexDot(left, false)
	case token.QuestionDot:
		return p.parseIndexDot(left, true)
	case token.Colon:
		return p.parseMethodCall(left, false)
	case token.Label:
		return p.parseTypeAssertion(left)
	case token.PipeArrow:
		return p.parsePipeline(left)
	}
	return p.parseBinaryExpression(left, opPrec)
}

func (p *Parser) parseOptionalSuffix(left ast.Expression) ast.Expression {
	p.nextToken()
	if p.curTokenIs(token.LBracket) {
		idx := p.parseIndexBracket(left)
		if idx == nil {
			return nil
		}
		idx.(*ast.IndexExpression).Optional = true
		return idx
	}
	return p.parseMethodCall(left, true)
}

func (p *Parser) parsePipeline(left ast.Expression) ast.Expression {
	tok := p.curToken
	p.nextToken()
	right := p.parseExpressionPrec(precedence.Pow)
	if right == nil {
		return nil
	}
	switch r := right.(type) {
	case *ast.CallExpression:
		r.Args = append([]ast.Expression{left}, r.Args...)
		return r
	case *ast.MethodCallExpression:
		r.Args = append([]ast.Expression{left}, r.Args...)
		return r
	case *ast.Identifier, *ast.IndexExpression, *ast.ParenExpression:
		return &ast.CallExpression{BaseNode: baseAt(tok), Func: right, Args: []ast.Expression{left}}
	}
	p.errorAt(tok, errors.SyntaxError, "pipeline",
		"the right side of '|>' must be a function or a call, got "+right.String(),
		"write `value |> f`, `value |> f(extra)`, or `value |> obj:method(extra)`")
	return nil
}

func (p *Parser) parseTypeAssertion(left ast.Expression) ast.Expression {
	tok := p.curToken
	p.nextToken()
	t := p.parseType()
	if t == nil {
		return nil
	}
	return &ast.TypeAssertionExpression{
		BaseNode: baseAt(tok),
		Expr:     left,
		Type:     t,
	}
}

func (p *Parser) parseIfExpression() ast.Expression {
	tok := p.curToken
	p.nextToken()

	expr := &ast.IfExpression{BaseNode: baseAt(tok)}
	for {
		cond := p.parseExpression()
		if cond == nil {
			return nil
		}
		if !p.takeOr(token.Then, "if expression",
			"expected 'then' after the condition",
			"syntax: `if <cond> then <value> else <value>` (no `end`)") {
			return nil
		}
		val := p.parseExpression()
		if val == nil {
			return nil
		}
		expr.Clauses = append(expr.Clauses, ast.IfExprClause{Condition: cond, Value: val})

		if p.curTokenIs(token.ElseIf) {
			p.nextToken()
			continue
		}
		break
	}
	if !p.takeOr(token.Else, "if expression",
		"expected 'else' to complete the if expression",
		"an if expression must always produce a value, so the `else` arm is mandatory") {
		return nil
	}
	expr.Else = p.parseExpression()
	if expr.Else == nil {
		return nil
	}
	return expr
}

func (p *Parser) parseParenExpression() ast.Expression {
	openTok := p.curToken
	p.nextToken()
	inner := p.parseExpression()
	if !p.take(token.RParen) {
		return nil
	}
	return &ast.ParenExpression{BaseNode: baseAt(openTok), Inner: inner}
}

func (p *Parser) parseUnaryExpression() ast.Expression {
	tok := p.curToken
	op := strings.ToLower(string(tok.Type))
	p.nextToken()
	operand := p.parseExpressionPrec(precedence.Unary)
	if operand == nil {
		return nil
	}
	return &ast.UnaryExpression{BaseNode: baseAt(tok), Op: op, Operand: operand}
}

func (p *Parser) parseBinaryExpression(left ast.Expression, opPrec int) ast.Expression {
	tok := p.curToken
	p.nextToken()
	rhsPrec := opPrec
	if precedence.IsRightAssoc(tok.Type) {
		rhsPrec = opPrec - 1
	}
	right := p.parseExpressionPrec(rhsPrec)
	if right == nil {
		return nil
	}
	return &ast.BinaryExpression{
		BaseNode: baseAt(tok),
		Op:       strings.ToLower(string(tok.Type)),
		Left:     left,
		Right:    right,
	}
}

func (p *Parser) parseCall(callee ast.Expression) ast.Expression {
	openTok := p.curToken
	p.nextToken()
	args := []ast.Expression{}
	if !p.curTokenIs(token.RParen) {
		args = p.parseExpressionList()
	}
	if !p.take(token.RParen) {
		return nil
	}
	return &ast.CallExpression{BaseNode: baseAt(openTok), Func: callee, Args: args}
}

func (p *Parser) parseCallWithSingleArg(callee ast.Expression) ast.Expression {
	tok := p.curToken
	var arg ast.Expression
	switch p.curToken.Type {
	case token.String, token.InterpString:
		arg = p.parseStringLiteral()
	case token.LBrace:
		arg = p.parseTableConstructor()
	}
	if arg == nil {
		return nil
	}
	return &ast.CallExpression{BaseNode: baseAt(tok), Func: callee, Args: []ast.Expression{arg}}
}

func (p *Parser) parseIndexBracket(obj ast.Expression) ast.Expression {
	tok := p.curToken
	p.nextToken()
	idx := p.parseExpression()
	if !p.take(token.RBracket) {
		return nil
	}
	return &ast.IndexExpression{
		BaseNode: baseAt(tok),
		Object:   obj,
		Index:    idx,
		IsDot:    false,
	}
}

func (p *Parser) parseIndexDot(obj ast.Expression, optional bool) ast.Expression {
	tok := p.curToken
	p.nextToken()
	if !p.curTokenIsFieldName() {
		p.unexpected("",
			"expected field name after '.'",
			"")
		return nil
	}
	name := p.curToken.Literal
	nameTok := p.curToken
	p.nextToken()
	return &ast.IndexExpression{
		BaseNode: baseAt(tok),
		Object:   obj,
		Index:    &ast.StringLiteral{BaseNode: baseAt(nameTok), Value: name},
		IsDot:    true,
		Optional: optional,
	}
}

func (p *Parser) curTokenIsFieldName() bool {
	return p.curTokenIs(token.Ident) || p.curTokenIs(token.Match)
}

func (p *Parser) parseMethodCall(obj ast.Expression, optional bool) ast.Expression {
	tok := p.curToken
	p.nextToken()
	if !p.curTokenIsFieldName() {
		p.unexpected("",
			"expected method name after ':'",
			"")
		return nil
	}
	method, methodPos := p.curToken.Literal, ast.PosOf(p.curToken)
	p.nextToken()

	args := []ast.Expression{}
	switch p.curToken.Type {
	case token.LParen:
		p.nextToken()
		if !p.curTokenIs(token.RParen) {
			args = p.parseExpressionList()
		}
		if !p.take(token.RParen) {
			return nil
		}
	case token.String, token.InterpString:
		args = []ast.Expression{p.parseStringLiteral()}
	case token.LBrace:
		tbl := p.parseTableConstructor()
		if tbl == nil {
			return nil
		}
		args = []ast.Expression{tbl}
	default:
		p.errorAt(p.curToken, errors.SyntaxError, "",
			fmt.Sprintf("expected call arguments after `:%s`, got %s", method, describeToken(p.curToken)),
			"a method call needs arguments: `obj:"+method+"(...)`, `obj:"+method+"\"str\"`, or `obj:"+method+"{tbl}`")
		return nil
	}

	return &ast.MethodCallExpression{
		BaseNode:  baseAt(tok),
		Object:    obj,
		Method:    method,
		MethodPos: methodPos,
		Args:      args,
		Optional:  optional,
	}
}

func (p *Parser) parseExpressionList() []ast.Expression {
	exprs := []ast.Expression{p.parseExpression()}
	for p.curTokenIs(token.Comma) {
		p.nextToken()
		exprs = append(exprs, p.parseExpression())
	}
	return exprs
}

func (p *Parser) parseFunctionExpression() ast.Expression {
	tok := p.curToken
	p.nextToken()
	return p.parseFunctionBody(tok)
}

func (p *Parser) parseFunctionBody(headerTok token.Token) *ast.FunctionExpression {
	p.openFunctions++
	typeParams := p.optionalTypeParams()
	if p.error != nil {
		return nil
	}

	if !p.take(token.LParen) {
		return nil
	}

	params, isVararg, varargType := p.parseParamList()
	if p.error != nil {
		return nil
	}

	if !p.take(token.RParen) {
		return nil
	}

	var returnTypes []ast.TypeNode
	if p.curTokenIs(token.Colon) {
		p.nextToken()
		returnTypes = p.parseReturnTypeList()
		if p.error != nil {
			return nil
		}
	}

	savedLoopDepth := p.loopDepth
	p.loopDepth = 0
	body := p.parseBlock()
	p.loopDepth = savedLoopDepth
	if p.error != nil {
		return nil
	}
	if !p.take(token.End) {
		return nil
	}
	p.openFunctions--

	return &ast.FunctionExpression{
		BaseNode:    baseAt(headerTok),
		TypeParams:  typeParams,
		Params:      params,
		IsVararg:    isVararg,
		VarargType:  varargType,
		ReturnTypes: returnTypes,
		Body:        body,
	}
}

func (p *Parser) parseParamList() ([]ast.TypedParam, bool, ast.TypeNode) {
	if p.curTokenIs(token.RParen) {
		return nil, false, nil
	}
	if p.curTokenIs(token.Vararg) {
		p.nextToken()
		return nil, true, p.maybeParseColonType()
	}
	params := []ast.TypedParam{}
	for {
		if !p.curTokenIs(token.Ident) {
			p.errorAt(p.curToken, errors.SyntaxError, "function",
				"expected parameter name, got "+describeToken(p.curToken),
				"function parameters are bare names: `function f(a, b: number, ...) ... end`")
			return nil, false, nil
		}
		ident := &ast.Identifier{
			BaseNode: baseAt(p.curToken),
			Name:     p.curToken.Literal,
		}
		p.nextToken()
		typ := p.maybeParseColonType()
		if p.error != nil {
			return nil, false, nil
		}
		var def ast.Expression
		if p.curTokenIs(token.Assign) {
			p.nextToken()
			def = p.parseExpression()
			if def == nil {
				return nil, false, nil
			}
		}
		params = append(params, ast.TypedParam{Name: ident, Type: typ, Default: def})
		if !p.curTokenIs(token.Comma) {
			break
		}
		p.nextToken()
		if p.curTokenIs(token.Vararg) {
			p.nextToken()
			return params, true, p.maybeParseColonType()
		}
	}
	return params, false, nil
}

func (p *Parser) maybeParseColonType() ast.TypeNode {
	if !p.curTokenIs(token.Colon) {
		return nil
	}
	p.nextToken()
	return p.parseType()
}

func (p *Parser) parseTableConstructor() ast.Expression {
	tok := p.curToken
	p.nextToken()

	tc := &ast.TableConstructor{BaseNode: baseAt(tok)}
	if p.curTokenIs(token.RBrace) {
		p.nextToken()
		return tc
	}

	for {
		field, ok := p.parseTableField()
		if !ok {
			return nil
		}
		tc.Fields = append(tc.Fields, field)

		if p.curTokenIs(token.Comma) || p.curTokenIs(token.Semicolon) {
			p.nextToken()
			if p.curTokenIs(token.RBrace) {
				break
			}
			continue
		}
		break
	}
	if !p.take(token.RBrace) {
		return nil
	}
	return tc
}

func (p *Parser) parseTableField() (ast.TableField, bool) {
	if p.curTokenIs(token.Vararg) && p.peekStartsExpression() {
		p.nextToken()
		val := p.parseExpression()
		if val == nil {
			return ast.TableField{}, false
		}
		return ast.TableField{Value: val, IsSpread: true}, true
	}
	if p.curTokenIs(token.LBracket) {
		p.nextToken()
		key := p.parseExpression()
		if !p.take(token.RBracket) {
			return ast.TableField{}, false
		}
		if !p.take(token.Assign) {
			return ast.TableField{}, false
		}
		val := p.parseExpression()
		return ast.TableField{Key: key, Value: val, IsBracketed: true}, true
	}
	if p.curTokenIsFieldName() && p.peekTokenIs(token.Assign) {
		nameTok := p.curToken
		key := &ast.Identifier{BaseNode: baseAt(nameTok), Name: nameTok.Literal}
		p.nextToken()
		p.nextToken()
		val := p.parseExpression()
		return ast.TableField{Key: key, Value: val}, true
	}
	val := p.parseExpression()
	if val == nil {
		return ast.TableField{}, false
	}
	return ast.TableField{Value: val}, true
}
