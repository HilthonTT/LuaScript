package ast

// Children calls expr with a pointer to every expression directly inside n, and
// stmt with every statement directly inside it, in source order. A nested block
// counts as one statement; a function's parameter defaults and body are the
// children of its FunctionExpression. Missing children are skipped, and either
// callback may be nil. Passes that treat most nodes alike recurse through it.
func Children(n Node, expr func(*Expression), stmt func(Statement)) {
	one := func(e *Expression) {
		if expr != nil && *e != nil {
			expr(e)
		}
	}
	list := func(es []Expression) {
		for i := range es {
			one(&es[i])
		}
	}
	function := func(f *FunctionExpression) {
		if f != nil {
			var e Expression = f
			one(&e)
		}
	}
	block := func(b *Block) {
		if stmt != nil && b != nil {
			stmt(b)
		}
	}

	switch n := n.(type) {
	case *Block:
		if stmt == nil {
			return
		}
		for _, s := range n.Statements {
			stmt(s)
		}
		if n.Return != nil {
			stmt(n.Return)
		}
	case *AssignStatement:
		list(n.Targets)
		list(n.Values)
	case *LocalStatement:
		list(n.Values)
	case *LocalDestructureStatement:
		one(&n.Value)
		for i := range n.Binds {
			one(&n.Binds[i].Default)
		}
	case *LocalFunctionStatement:
		function(n.Func)
	case *FunctionDeclaration:
		function(n.Func)
	case *ImplStatement:
		for _, m := range n.Members {
			function(m.Func)
		}
	case *IfStatement:
		for i := range n.Clauses {
			one(&n.Clauses[i].Condition)
			block(n.Clauses[i].Body)
		}
		block(n.Else)
	case *WhileStatement:
		one(&n.Condition)
		block(n.Body)
	case *RepeatStatement:
		block(n.Body)
		one(&n.Condition)
	case *NumericForStatement:
		one(&n.Start)
		one(&n.Limit)
		one(&n.Step)
		block(n.Body)
	case *GenericForStatement:
		list(n.Exprs)
		block(n.Body)
	case *DoStatement:
		block(n.Body)
	case *ReturnStatement:
		list(n.Values)
	case *ExpressionStatement:
		one(&n.Expression)
	case *DeferStatement:
		one(&n.Call)
	case *ThrowStatement:
		one(&n.Value)
	case *TryCatchStatement:
		block(n.Try)
		block(n.Catch)
	case *MatchStatement:
		one(&n.Subject)
		for i := range n.Arms {
			arm := &n.Arms[i]
			list(arm.Pattern.Values)
			one(&arm.Guard)
			if stmt != nil && arm.Body != nil {
				stmt(arm.Body)
			}
		}

	case *BinaryExpression:
		one(&n.Left)
		one(&n.Right)
	case *UnaryExpression:
		one(&n.Operand)
	case *ParenExpression:
		one(&n.Inner)
	case *TypeAssertionExpression:
		one(&n.Expr)
	case *IndexExpression:
		one(&n.Object)
		one(&n.Index)
	case *CallExpression:
		one(&n.Func)
		list(n.Args)
	case *MethodCallExpression:
		one(&n.Object)
		list(n.Args)
	case *TableConstructor:
		for i := range n.Fields {
			one(&n.Fields[i].Key)
			one(&n.Fields[i].Value)
		}
	case *IfExpression:
		for i := range n.Clauses {
			one(&n.Clauses[i].Condition)
			one(&n.Clauses[i].Value)
		}
		one(&n.Else)
	case *FunctionExpression:
		for i := range n.Params {
			one(&n.Params[i].Default)
		}
		block(n.Body)
	}
}
