package bytecode

import (
	"fmt"
	"strings"
)

const (
	Program     = "ProgramStart"
	FunctionDef = "Function"
)

const (
	LoadNil uint8 = iota
	LoadTrue
	LoadFalse
	LoadInt
	LoadFloat
	LoadString
	LoadVararg
	Closure

	GetLocal
	SetLocal
	GetUpvalue
	SetUpvalue
	GetGlobal
	SetGlobal

	NewTable
	GetTable
	SetTable
	GetField
	SetField
	Self
	SetList

	Add
	Sub
	Mul
	Div
	FloorDiv
	Mod
	Pow
	Neg

	BitAnd
	BitOr
	BitXor
	Shl
	Shr
	BitNot

	Concat
	Len

	Eq
	NotEq
	Lt
	Le
	Gt
	Ge

	Not

	Jump
	JumpIfFalse
	JumpIfTrue
	JumpIfFalseKeep
	JumpIfTrueKeep

	Call
	Return

	ForPrep
	ForLoop

	TForCall
	TForLoop

	Pop
	Dup

	Leave

	MarkArgs

	Defer

	CloseUpvalues

	Try

	EndTry

	Throw

	MarkTBC

	CloseTBC

	JumpIfNil

	InstructionCount
)

var InstructionNameTable = []string{
	LoadNil:         "loadnil",
	LoadTrue:        "loadtrue",
	LoadFalse:       "loadfalse",
	LoadInt:         "loadint",
	LoadFloat:       "loadfloat",
	LoadString:      "loadstring",
	LoadVararg:      "loadvararg",
	Closure:         "closure",
	GetLocal:        "getlocal",
	SetLocal:        "setlocal",
	GetUpvalue:      "getupvalue",
	SetUpvalue:      "setupvalue",
	GetGlobal:       "getglobal",
	SetGlobal:       "setglobal",
	NewTable:        "newtable",
	GetTable:        "gettable",
	SetTable:        "settable",
	GetField:        "getfield",
	SetField:        "setfield",
	Self:            "self",
	SetList:         "setlist",
	Add:             "add",
	Sub:             "sub",
	Mul:             "mul",
	Div:             "div",
	FloorDiv:        "floordiv",
	Mod:             "mod",
	Pow:             "pow",
	Neg:             "neg",
	BitAnd:          "band",
	BitOr:           "bor",
	BitXor:          "bxor",
	Shl:             "shl",
	Shr:             "shr",
	BitNot:          "bnot",
	Concat:          "concat",
	Len:             "len",
	Eq:              "eq",
	NotEq:           "neq",
	Lt:              "lt",
	Le:              "le",
	Gt:              "gt",
	Ge:              "ge",
	Not:             "not",
	Jump:            "jump",
	JumpIfFalse:     "jumpiffalse",
	JumpIfTrue:      "jumpiftrue",
	JumpIfFalseKeep: "jumpiffalsekeep",
	JumpIfTrueKeep:  "jumpiftruekeep",
	Call:            "call",
	Return:          "return",
	ForPrep:         "forprep",
	ForLoop:         "forloop",
	TForCall:        "tforcall",
	TForLoop:        "tforloop",
	Pop:             "pop",
	Dup:             "dup",
	Leave:           "leave",
	MarkArgs:        "markargs",
	CloseUpvalues:   "closeupvalues",
	Defer:           "defer",
	Try:             "try",
	EndTry:          "endtry",
	Throw:           "throw",
	MarkTBC:         "marktbc",
	CloseTBC:        "closetbc",
	JumpIfNil:       "jumpifnil",
}

type Instruction struct {
	Opcode   uint8
	A        int32
	B        int32
	BoxedAny any
	StrA     string

	cacheGen uint32
	cacheVal Value

	Params     []any
	line       int
	anchor     *anchor
	sourceLine int
}

type Value = any

func (i *Instruction) Inspect() string {
	parts := make([]string, 0, len(i.Params))
	for _, p := range i.Params {
		parts = append(parts, fmt.Sprint(p))
	}
	return fmt.Sprintf("%s: %s. source line: %d", i.ActionName(), strings.Join(parts, ", "), i.sourceLine)
}

func (i *Instruction) ActionName() string {
	return InstructionNameTable[i.Opcode]
}

func (i *Instruction) CacheGen() uint32 { return i.cacheGen }

func (i *Instruction) CacheVal() Value { return i.cacheVal }

func (i *Instruction) SetCache(gen uint32, val Value) {
	i.cacheGen = gen
	i.cacheVal = val
}

func (i *Instruction) AnchorLine() int {
	if i.anchor == nil {
		panic("AnchorLine called on instruction without an anchor")
	}
	return i.anchor.line
}

func (i *Instruction) Line() int {
	return i.line
}

func (i *Instruction) SourceLine() int {
	return i.sourceLine
}

type anchor struct {
	line int
}

type InstructionSet struct {
	name         string
	isType       string
	Instructions []*Instruction
	count        int
	jumps        []*Instruction // to unresolved anchors

	NumParams int
	IsVararg  bool
	NumLocals int
	Upvalues  []UpvalueDesc
	Constants []any
	Protos    []*InstructionSet

	localsResolved bool

	hasTry bool

	source string
}

func (is *InstructionSet) LocalsResolved() bool { return is.localsResolved }

func (is *InstructionSet) MarkLocalsResolved() { is.localsResolved = true }

func (is *InstructionSet) HasTry() bool { return is.hasTry }

func (is *InstructionSet) SetHasTry(b bool) { is.hasTry = b }

type UpvalueDesc struct {
	Name    string
	InStack bool
	Index   int
}

func (is *InstructionSet) Name() string { return is.name }

const DefaultChunkName = "script"

func (is *InstructionSet) Source() string {
	return SourceName(is.source)
}

func SourceName(chunkName string) string {
	if chunkName == "" {
		return DefaultChunkName
	}
	if c := chunkName[0]; c == '=' || c == '@' {
		return chunkName[1:]
	}
	return chunkName
}

func (is *InstructionSet) SetSource(name string) {
	if is == nil || is.source == name {
		return
	}
	is.source = name
	for _, p := range is.Protos {
		p.SetSource(name)
	}
}

func (is *InstructionSet) Type() string { return is.isType }

func (is *InstructionSet) define(action uint8, sourceLine int, params ...any) *Instruction {
	i := &Instruction{Opcode: action, Params: params, line: is.count, sourceLine: sourceLine}
	for _, p := range params {
		if a, ok := p.(*anchor); ok {
			i.anchor = a
			is.jumps = append(is.jumps, i)
			break
		}
	}
	i.encodeParams()
	is.Instructions = append(is.Instructions, i)
	is.count++
	return i
}

// operands says which fields of an Instruction an opcode uses, in the order of
// its parameters.
type operands uint8

const (
	noOperands operands = iota
	constant            // BoxedAny
	name                // StrA
	intA                // A
	intAName            // A, StrA
	intAB               // A, B
)

var operandsOf = [InstructionCount]operands{
	LoadInt: constant, LoadFloat: constant, LoadString: constant,

	GetGlobal: name, SetGlobal: name, GetField: name, SetField: name, Self: name,

	LoadNil: intA, LoadVararg: intA, Pop: intA, Concat: intA, Return: intA, Closure: intA,
	GetLocal: intA, SetLocal: intA, GetUpvalue: intA, SetUpvalue: intA, CloseUpvalues: intA,
	EndTry: intA, CloseTBC: intA, Try: intA, Jump: intA, JumpIfNil: intA,
	JumpIfFalse: intA, JumpIfTrue: intA, JumpIfFalseKeep: intA, JumpIfTrueKeep: intA,

	MarkTBC: intAName,

	NewTable: intAB, SetList: intAB, Call: intAB, TForCall: intAB,
	ForPrep: intAB, ForLoop: intAB, TForLoop: intAB,
}

// encodeParams copies Params into the fields the VM reads. A jump target is
// filled in by resolveJumps.
func (i *Instruction) encodeParams() {
	kind := operandsOf[i.Opcode]
	for n, p := range i.Params {
		switch {
		case kind == constant:
			i.BoxedAny = p
		case kind == name, kind == intAName && n == 1:
			i.StrA, _ = p.(string)
		case n == 0:
			i.A = asInt32(p)
		default:
			i.B = asInt32(p)
		}
	}
}

// decodeParams is the inverse of encodeParams, for deserialized instructions.
func (i *Instruction) decodeParams() {
	switch operandsOf[i.Opcode] {
	case constant:
		i.Params = []any{i.BoxedAny}
	case name:
		i.Params = []any{i.StrA}
	case intA:
		i.Params = []any{int(i.A)}
	case intAName:
		i.Params = []any{int(i.A), i.StrA}
	case intAB:
		i.Params = []any{int(i.A), int(i.B)}
	}
}

func (i *Instruction) setA(n int) {
	i.Params[0] = n
	i.encodeParams()
}

// resolveJumps fills in the targets of the jumps defined since the last call.
func (is *InstructionSet) resolveJumps() {
	for _, i := range is.jumps {
		for n, p := range i.Params {
			if a, ok := p.(*anchor); ok {
				i.Params[n] = a.line
			}
		}
		i.encodeParams()
	}
	is.jumps = nil
}

func asInt32(v any) int32 {
	switch n := v.(type) {
	case int:
		return int32(n)
	case int32:
		return n
	case int64:
		return int32(n)
	}
	return 0
}
