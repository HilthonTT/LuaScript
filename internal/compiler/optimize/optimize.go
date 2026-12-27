package optimize

import "github.com/hilthontt/luascript/v3/internal/compiler/ast"

// Fold replaces constant expressions in prog by their values.
func Fold(prog *ast.Program) {
	if prog != nil && prog.Block != nil {
		foldStmt(prog.Block)
	}
}

func foldStmt(s ast.Statement) { ast.Children(s, foldInPlace, foldStmt) }

func foldInPlace(e *ast.Expression) { *e = foldExpr(*e) }

func foldExpr(e ast.Expression) ast.Expression {
	if n, ok := e.(*ast.IfExpression); ok {
		return foldIfExpr(n) // folds only the clauses it keeps
	}
	ast.Children(e, foldInPlace, foldStmt)

	var folded ast.Expression
	switch n := e.(type) {
	case *ast.BinaryExpression:
		folded = tryFoldBinary(n)
	case *ast.UnaryExpression:
		folded = tryFoldUnary(n)
	case *ast.ParenExpression:
		if isLiteral(n.Inner) {
			folded = n.Inner
		}
	}
	if folded != nil {
		return folded
	}
	return e
}

func isLiteral(e ast.Expression) bool {
	switch e.(type) {
	case *ast.NilLiteral, *ast.BooleanLiteral, *ast.IntegerLiteral,
		*ast.FloatLiteral, *ast.StringLiteral:
		return true
	}
	return false
}

func isTruthy(e ast.Expression) bool {
	switch n := e.(type) {
	case *ast.NilLiteral:
		return false
	case *ast.BooleanLiteral:
		return n.Value
	}
	return true
}
