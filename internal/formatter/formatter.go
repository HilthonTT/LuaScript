package formatter

import (
	"math"

	"github.com/hilthontt/luascript/v3/internal/compiler/lexer"
	"github.com/hilthontt/luascript/v3/internal/compiler/parser"
)

// Format parses src and prints it in the canonical style. It returns an error
// when src does not parse.
func Format(src string, opts Options) (string, error) {
	prog, perr := parser.New(lexer.New(src)).ParseProgram()
	if perr != nil {
		return "", perr
	}
	e := &emitter{trivia: scanTrivia(src)}
	prog.Block.End = math.MaxInt // every remaining comment belongs to the chunk
	doc := concat(e.blockContent(prog.Block, opts), hardLine())
	return renderDoc(doc, opts.width()), nil
}
