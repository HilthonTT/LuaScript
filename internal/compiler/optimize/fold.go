package optimize

import (
	"cmp"

	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/numeric"
)

type num struct {
	i       int64
	f       float64
	isFloat bool
}

func (n num) float() float64 {
	if n.isFloat {
		return n.f
	}
	return float64(n.i)
}

func asNum(e ast.Expression) (num, bool) {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return num{i: n.Value}, true
	case *ast.FloatLiteral:
		return num{f: n.Value, isFloat: true}, true
	}
	return num{}, false
}

func tryFoldBinary(be *ast.BinaryExpression) ast.Expression {
	switch be.Op {
	case "and", "or":
		return foldLogical(be)

	case "..":
		l, lok := be.Left.(*ast.StringLiteral)
		r, rok := be.Right.(*ast.StringLiteral)
		if lok && rok {
			return mkString(be.BaseNode, l.Value+r.Value)
		}
		return nil

	case "==", "~=":
		if !isLiteral(be.Left) || !isLiteral(be.Right) {
			return nil
		}
		eq, ok := literalsEqual(be.Left, be.Right)
		if !ok {
			return nil
		}
		return mkBool(be.BaseNode, eq == (be.Op == "=="))

	case "<", ">", "<=", ">=":
		return foldCompare(be)
	}

	l, lok := asNum(be.Left)
	r, rok := asNum(be.Right)
	if !lok || !rok {
		return nil
	}
	isFloat := l.isFloat || r.isFloat
	switch be.Op {
	case "+", "-", "*":
	case "&", "|", "~", "<<", ">>":
		if isFloat {
			return nil
		}
	case "/", "^":
		isFloat = true
	case "//", "%":
		if !isFloat && r.i == 0 {
			return nil // raises at run time
		}
	default:
		return nil
	}
	if isFloat {
		return mkFloat(be.BaseNode, numeric.Float(l.float(), r.float(), be.Op))
	}
	return mkInt(be.BaseNode, numeric.Int(l.i, r.i, be.Op))
}

func foldCompare(be *ast.BinaryExpression) ast.Expression {
	if l, ok := be.Left.(*ast.StringLiteral); ok {
		if r, ok := be.Right.(*ast.StringLiteral); ok {
			return mkBool(be.BaseNode, numeric.Ordered(be.Op, cmp.Compare(l.Value, r.Value)))
		}
		return nil
	}
	l, lok := asNum(be.Left)
	r, rok := asNum(be.Right)
	if !lok || !rok || l.isFloat != r.isFloat {
		return nil
	}
	if !l.isFloat {
		return mkBool(be.BaseNode, numeric.Ordered(be.Op, cmp.Compare(l.i, r.i)))
	}
	ordered := l.f == l.f && r.f == r.f // NaN compares false with everything
	return mkBool(be.BaseNode, ordered && numeric.Ordered(be.Op, cmp.Compare(l.f, r.f)))
}

func tryFoldUnary(ue *ast.UnaryExpression) ast.Expression {
	switch ue.Op {
	case "-":
		switch n := ue.Operand.(type) {
		case *ast.IntegerLiteral:
			return mkInt(ue.BaseNode, -n.Value)
		case *ast.FloatLiteral:
			return mkFloat(ue.BaseNode, -n.Value)
		}
	case "not":
		if isLiteral(ue.Operand) {
			return mkBool(ue.BaseNode, !isTruthy(ue.Operand))
		}
	case "~":
		if n, ok := ue.Operand.(*ast.IntegerLiteral); ok {
			return mkInt(ue.BaseNode, ^n.Value)
		}
	case "#":
		if s, ok := ue.Operand.(*ast.StringLiteral); ok {
			return mkInt(ue.BaseNode, int64(len(s.Value)))
		}
	}
	return nil
}

func foldLogical(be *ast.BinaryExpression) ast.Expression {
	if !isLiteral(be.Left) {
		return nil
	}
	leftTruthy := isTruthy(be.Left)
	if be.Op == "and" {
		if leftTruthy {
			return clampToSingle(be.BaseNode, be.Right)
		}
		return be.Left
	}
	if leftTruthy {
		return be.Left
	}
	return clampToSingle(be.BaseNode, be.Right)
}

func clampToSingle(b ast.BaseNode, e ast.Expression) ast.Expression {
	switch e.(type) {
	case *ast.CallExpression, *ast.MethodCallExpression, *ast.VarargExpression:
		return &ast.ParenExpression{BaseNode: b, Inner: e}
	}
	return e
}

func foldIfExpr(n *ast.IfExpression) ast.Expression {
	kept := n.Clauses[:0]
	for _, cl := range n.Clauses {
		cl.Condition = foldExpr(cl.Condition)
		cl.Value = foldExpr(cl.Value)
		if isLiteral(cl.Condition) {
			if isTruthy(cl.Condition) {
				n.Clauses = kept
				n.Else = cl.Value
				if len(n.Clauses) == 0 {
					return clampToSingle(n.BaseNode, n.Else)
				}
				return n
			}
			continue
		}
		kept = append(kept, cl)
	}
	n.Clauses = kept
	n.Else = foldExpr(n.Else)
	if len(n.Clauses) == 0 {
		return clampToSingle(n.BaseNode, n.Else)
	}
	return n
}

func literalsEqual(l, r ast.Expression) (eq bool, ok bool) {
	switch lv := l.(type) {
	case *ast.NilLiteral:
		_, isNil := r.(*ast.NilLiteral)
		return isNil, true
	case *ast.BooleanLiteral:
		if rv, isBool := r.(*ast.BooleanLiteral); isBool {
			return lv.Value == rv.Value, true
		}
		return false, true
	case *ast.StringLiteral:
		if rv, isStr := r.(*ast.StringLiteral); isStr {
			return lv.Value == rv.Value, true
		}
		return false, true
	case *ast.IntegerLiteral:
		switch rv := r.(type) {
		case *ast.IntegerLiteral:
			return lv.Value == rv.Value, true
		case *ast.FloatLiteral:
			return false, false
		default:
			return false, true
		}
	case *ast.FloatLiteral:
		switch rv := r.(type) {
		case *ast.FloatLiteral:
			return lv.Value == rv.Value, true
		case *ast.IntegerLiteral:
			return false, false
		default:
			return false, true
		}
	}
	return false, false
}

func mkInt(b ast.BaseNode, v int64) *ast.IntegerLiteral {
	return &ast.IntegerLiteral{BaseNode: b, Value: v}
}

func mkFloat(b ast.BaseNode, v float64) *ast.FloatLiteral {
	return &ast.FloatLiteral{BaseNode: b, Value: v}
}

func mkBool(b ast.BaseNode, v bool) *ast.BooleanLiteral {
	return &ast.BooleanLiteral{BaseNode: b, Value: v}
}

func mkString(b ast.BaseNode, v string) *ast.StringLiteral {
	return &ast.StringLiteral{BaseNode: b, Value: v}
}
