package bytecode

import "github.com/hilthontt/luascript/v3/internal/compiler/ast"

func (g *Generator) compileEnumStatement(is *InstructionSet, s *ast.EnumStatement) {
	if s.Name == nil || len(s.Variants) == 0 {
		return
	}

	if s.IsTagged() {
		g.compileTaggedEnumStatement(is, s)
		return
	}

	line := s.Line()
	is.define(GetGlobal, line, "__enum_freeze")
	is.define(NewTable, line, 0, len(s.Variants))
	for i, v := range s.Variants {
		is.define(Dup, line)
		is.define(LoadInt, line, int64(i+1))
		is.define(SetField, line, v.Name)
	}
	is.define(LoadString, line, s.Name.Name)
	is.define(Call, line, 2, 1)
	g.bindName(is, line, s.Name.Name)
}

func (g *Generator) compileTaggedEnumStatement(is *InstructionSet, s *ast.EnumStatement) {
	line := s.Line()
	is.define(GetGlobal, line, "__enum_adt")
	is.define(LoadString, line, s.Name.Name)
	is.define(NewTable, line, 0, len(s.Variants))
	for _, v := range s.Variants {
		is.define(Dup, line)
		is.define(LoadInt, line, int64(len(v.Payload)))
		is.define(SetField, line, v.Name)
	}
	is.define(Call, line, 2, 1)
	g.bindName(is, line, s.Name.Name)
}

func (g *Generator) compileStructStatement(is *InstructionSet, s *ast.StructStatement) {
	if s.Name == nil || len(s.Fields) == 0 {
		return
	}

	line := s.Line()
	is.define(GetGlobal, line, "__struct_define")
	is.define(LoadString, line, s.Name.Name)
	is.define(NewTable, line, len(s.Fields), 0)
	for i, f := range s.Fields {
		is.define(Dup, line)
		is.define(LoadInt, line, int64(i+1))
		is.define(LoadString, line, f.Name)
		is.define(SetTable, line)
	}
	is.define(Call, line, 2, 1)
	g.bindName(is, line, s.Name.Name)
}

// bindName stores the value on top of the stack in a new local. At the top
// level of the REPL that is a global, so that later chunks see it.
func (g *Generator) bindName(is *InstructionSet, line int, name string) {
	if g.isReplTopLevel() {
		is.define(SetGlobal, line, name)
		return
	}
	is.define(SetLocal, line, g.current.locals.define(name))
}
