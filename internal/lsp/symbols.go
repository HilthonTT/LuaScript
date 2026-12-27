package lsp

import (
	"github.com/hilthontt/luascript/v3/internal/compiler/ast"
	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
)

// symbols lists the top-level declarations, or nil if the document does not
// parse.
func (d *document) symbols() []symbolInformation {
	program, err := parser.New(lexer.New(d.text)).ParseProgram()
	if err != nil || program == nil || program.Block == nil {
		return nil
	}

	var out []symbolInformation
	for _, stmt := range program.Block.Statements {
		emit := func(name string, kind int) {
			if name != "" {
				out = append(out, symbolInformation{name, kind, location{d.uri, d.span(stmt.Line(), 0)}})
			}
		}
		switch s := stmt.(type) {
		case *ast.LocalFunctionStatement:
			emit(s.Name, symbolFunction)
		case *ast.FunctionDeclaration:
			emit(functionName(s), symbolFunction)
		case *ast.LocalStatement:
			for _, n := range s.Names {
				emit(n.Name, symbolVariable)
			}
		case *ast.LocalDestructureStatement:
			for _, b := range s.Binds {
				emit(b.Bind, symbolVariable)
			}
		case *ast.StructStatement:
			if s.Name != nil {
				emit(s.Name.Name, symbolStruct)
			}
		case *ast.ImplStatement:
			if s.Target != nil {
				for _, m := range s.Members {
					emit(s.Target.Name+"."+m.Name, symbolMethod)
				}
			}
		case *ast.TypeAliasStatement:
			if s.IsInterface {
				emit(s.Name, symbolInterface)
			} else {
				emit(s.Name, symbolClass)
			}
		}
	}
	return out
}

func functionName(fd *ast.FunctionDeclaration) string {
	if fd.Name == nil {
		return ""
	}
	name := fd.Name.Name
	for _, f := range fd.DottedFields {
		name += "." + f
	}
	if fd.MethodName != "" {
		name += ":" + fd.MethodName
	}
	return name
}
