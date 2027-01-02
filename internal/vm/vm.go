package vm

import (
	"github.com/hilthontt/luascript/v3/internal/compiler"
	"github.com/hilthontt/luascript/v3/internal/compiler/bytecode"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
)

type VM struct {
	Stack   []Value
	Globals *Table

	stringMeta *Table

	mainThread *Thread
	currentCo  *Coroutine
	mainCo     *Coroutine
	// coDepth counts coroutine resumes currently nested inside one another.
	coDepth int

	frames   []*CallFrame
	openUpvs []*Upvalue

	callMarks []int

	framePool []*CallFrame

	retScratch []Value

	mode parser.Mode

	coverage *Coverage

	abandoned *abandonedCoroutines

	interrupt interruption

	modules *compiler.Modules
}

func New() *VM {
	v := &VM{
		Stack:      make([]Value, 0, 2048),
		Globals:    NewTable(0, 32),
		mainThread: &Thread{},
		mode:       parser.NormalMode,
		abandoned:  &abandonedCoroutines{},
	}
	v.interrupt.reset()
	registerStdlib(v)
	registerCoroutineLibrary(v)
	registerLibraryModules(v)
	registerLoader(v)
	return v
}

func (v *VM) Run(main *bytecode.InstructionSet) (err error) {
	defer v.recoverToError(v.mark(), &err)

	cl := &Closure{Proto: main}
	v.callClosure(cl, nil, 0)
	return nil
}

func (v *VM) RunMainChunkWithResults(main *bytecode.InstructionSet) (results []Value, err error) {
	defer v.recoverToError(v.mark(), &err)

	base := len(v.Stack)
	cl := &Closure{Proto: main}
	v.callClosure(cl, nil, -1)
	results = append([]Value(nil), v.Stack[base:]...)
	v.Stack = v.Stack[:base]
	return results, nil
}

// recoverToError turns an uncaught error into a RuntimeError and unwinds back
// to m, so the VM stays usable (the REPL runs every chunk on the same one).
func (v *VM) recoverToError(m vmMark, err *error) {
	if r := recover(); r != nil {
		if isCloseSignal(r) {
			panic(r)
		}
		rt := &RuntimeError{Value: v.errorValue(r), Stack: v.Traceback(0)}
		rt.Value = v.unwindTo(m, rt.Value)
		rt.Msg = v.errorMessage(rt.Value)
		*err = rt
	}
}

func (v *VM) SetGlobal(name string, val Value) {
	v.Globals.Set(name, val)
}

func (v *VM) CallFrames() []*CallFrame {
	return v.frames
}

func (v *VM) CallValue(fn Value, args []Value, nresults int) []Value {
	switch g := fn.(type) {
	case *Closure:
		base := len(v.Stack)
		v.callClosure(g, args, nresults)
		out := append([]Value(nil), v.Stack[base:]...)
		v.Stack = v.Stack[:base]
		return out
	case *GoFunc:
		raw := g.Fn(v, args)
		if nresults < 0 {
			return raw
		}
		out := make([]Value, nresults)
		for i := range nresults {
			if i < len(raw) {
				out[i] = raw[i]
			}
		}
		return out
	}
	// Callable tables/userdata: honour __call so pcall, xpcall, table.sort
	// comparators, coroutine bodies and every other host-side call site
	// treat them exactly like the CALL opcode does.
	if results, ok := v.callMMIfNotFunction(fn, args, nresults); ok {
		return results
	}
	panic(Errorf("attempt to call a %s value", TypeName(fn)))
}
