package lsp

import (
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
	"github.com/hilthontt/luascript/v3/internal/compiler/token"
	"github.com/hilthontt/luascript/v3/internal/docs"
)

type openCall struct {
	closer   token.Type
	path     []string
	method   bool
	argument int
}

func (c openCall) name() string {
	last := len(c.path) - 1
	if !c.method || last == 0 {
		return strings.Join(c.path, ".")
	}
	return strings.Join(c.path[:last], ".") + ":" + c.path[last]
}

func callAt(src string) (call openCall, ok bool) {
	var stack []openCall
	var toks []token.Token
	l := lexer.New(src)
	for {
		t := l.NextToken()
		if t.Type == token.EOF || t.Type == token.Illegal {
			break
		}
		prev := token.Token{}
		if len(toks) > 0 {
			prev = toks[len(toks)-1]
		}
		switch t.Type {
		case token.LParen:
			path, method := calleeOf(toks)
			stack = append(stack, openCall{closer: token.RParen, path: path, method: method})
		case token.LBrace:
			stack = append(stack, openCall{closer: token.RBrace})
		case token.LBracket:
			stack = append(stack, openCall{closer: token.RBracket})
		case token.Function, token.Do, token.Try, token.Enum:
			stack = append(stack, openCall{closer: token.End})
		case token.Repeat:
			stack = append(stack, openCall{closer: token.Until})
		case token.If:
			if !startsOperand(prev.Type) {
				stack = append(stack, openCall{closer: token.End})
			}
		case token.RParen, token.RBrace, token.RBracket, token.End, token.Until:
			for i := len(stack) - 1; i >= 0; i-- {
				if stack[i].closer == t.Type {
					stack = stack[:i]
					break
				}
			}
		case token.Catch:
			if n := len(stack); n > 0 && stack[n-1].closer == token.End {
				stack = stack[:n-1]
			}
		case token.Comma:
			if len(stack) > 0 {
				stack[len(stack)-1].argument++
			}
		}
		toks = append(toks, t)
	}
	for i := len(stack) - 1; i >= 0; i-- {
		switch {
		case len(stack[i].path) > 0:
			return stack[i], true
		case stack[i].closer == token.End || stack[i].closer == token.Until:
			return openCall{}, false
		}
	}
	return openCall{}, false
}

func startsOperand(t token.Type) bool {
	switch t {
	case token.LParen, token.Comma, token.Assign, token.LBrace, token.LBracket, token.Return,
		token.And, token.Or, token.Not, token.Concat, token.Plus, token.Minus, token.Asterisk, token.Slash:
		return true
	}
	return false
}

func calleeOf(toks []token.Token) (path []string, method bool) {
	i := len(toks) - 1
	for ; i >= 0; i -= 2 {
		name := toks[i].Literal
		if name == "" || !isIdentByte(name[0]) || isDigit(name[0]) || toks[i].Type == token.String {
			return nil, false
		}
		if toks[i].Type != token.Ident && (i == 0 || toks[i-1].Type != token.Dot && toks[i-1].Type != token.Colon) {
			return nil, false
		}
		path = append([]string{name}, path...)
		if i == 0 || toks[i-1].Type != token.Dot && toks[i-1].Type != token.Colon && toks[i-1].Type != token.QuestionDot {
			break
		}
		if len(path) == 1 {
			method = toks[i-1].Type == token.Colon
		}
	}
	if i < 0 || i > 0 && toks[i-1].Type == token.Function {
		return nil, false
	}
	return path, method
}

func (s *server) signatureHelp(p *params) any {
	d := s.doc(p)
	if d == nil {
		return nil
	}
	offset := d.offset(p.Position)
	call, ok := callAt(d.text[:offset])
	if !ok {
		return nil
	}
	sig, ok := s.signatureOf(d.index(), call, offset)
	if !ok {
		return nil
	}
	active := call.argument
	if n := len(sig.Parameters); n > 0 && active >= n && sig.variadic {
		active = n - 1
	}
	return signatureHelp{[]signatureInformation{sig}, 0, active}
}

func (s *server) signatureOf(x *index, call openCall, offset int) (signatureInformation, bool) {
	sym := x.visible(call.path[0], offset)
	module := call.path[0]
	known := sym != nil && (sym.def != nil || sym.same != nil || sym.scope == scopeLocal)
	if known {
		module = sym.module
		y := x
		for _, name := range call.path[1:] {
			var owner *symbol
			if y, owner = s.contents(y, sym, 0); owner == nil {
				sym = nil
				break
			}
			if sym = owner.members[name]; sym == nil {
				break
			}
		}
		if _, t := s.target(y, sym, 0); t != nil && t.fn != nil {
			return functionSignature(call.name(), t, call.method), true
		}
	}
	var entry *docs.Entry
	switch {
	case len(call.path) == 1 && !known:
		if _, e, ok := docs.LookupMember("_G", call.path[0]); ok {
			entry = e
		}
	case len(call.path) == 2 && module != "" && !call.method:
		if _, e, ok := docs.LookupMember(module, call.path[1]); ok {
			entry = e
		}
	}
	if entry == nil || entry.Kind != docs.EntryFunction {
		return signatureInformation{}, false
	}
	return documentedSignature(entry)
}

func functionSignature(name string, s *symbol, asMethod bool) signatureInformation {
	var params []string
	if s.method {
		params = append(params, "self")
	}
	for _, p := range s.fn.Params {
		text := p.Name.Name
		if p.Type != nil {
			text += ": " + p.Type.String()
		}
		if p.Default != nil {
			text += " = " + p.Default.String()
		}
		params = append(params, text)
	}
	if s.fn.IsVararg {
		text := "..."
		if s.fn.VarargType != nil {
			text += ": " + s.fn.VarargType.String()
		}
		params = append(params, text)
	}
	if asMethod && len(params) > 0 && !strings.HasPrefix(params[0], "...") {
		params = params[1:]
	}
	result := ""
	if n := len(s.fn.ReturnTypes); n > 0 {
		result = ": " + joinTypes(s.fn.ReturnTypes)
	}
	sig := signatureInformation{Parameters: []parameterInformation{}, variadic: s.fn.IsVararg}
	label := name + "("
	for i, p := range params {
		if i > 0 {
			label += ", "
		}
		start := utf16Len(label)
		label += p
		sig.Parameters = append(sig.Parameters, parameterInformation{[2]int{start, utf16Len(label)}})
	}
	sig.Label = label + ")" + result
	return sig
}

func joinTypes(types []ast.TypeNode) string {
	parts := make([]string, len(types))
	for i, t := range types {
		parts[i] = t.String()
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return "(" + strings.Join(parts, ", ") + ")"
}

func documentedSignature(e *docs.Entry) (signatureInformation, bool) {
	open := strings.IndexByte(e.Signature, '(')
	if open < 0 {
		return signatureInformation{}, false
	}
	sig := signatureInformation{Label: e.Signature, Documentation: markdown(e.Summary), Parameters: []parameterInformation{}}
	depth, start := 0, open+1
	end := func(at int) {
		text := e.Signature[start:at]
		name := strings.Trim(text, " []")
		if name == "" {
			return
		}
		from := start + strings.Index(text, name)
		sig.variadic = strings.Contains(name, "...")
		base := utf16Len(e.Signature[:from])
		sig.Parameters = append(sig.Parameters, parameterInformation{[2]int{base, base + utf16Len(name)}})
	}
	for i := open + 1; i < len(e.Signature); i++ {
		switch c := e.Signature[i]; {
		case c == '(' || c == '{':
			depth++
		case c == ')' && depth == 0:
			end(i)
			return sig, true
		case c == ')' || c == '}':
			depth--
		case c == ',' && depth == 0:
			end(i)
			start = i + 1
		}
	}
	return signatureInformation{}, false
}
