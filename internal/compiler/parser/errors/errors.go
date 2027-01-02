package errors

import (
	"fmt"

	"github.com/hilthontt/luascript/v3/internal/compiler/diag"
)

const (
	_ = iota

	EndOfFileError
	UnexpectedTokenError
	UnexpectedEndError
	InvalidAssignmentError
	SyntaxError
)

type Error struct {
	Message string
	ErrType int
	Issue   diag.Issue
}

func (e *Error) Issues() []diag.Issue { return []diag.Issue{e.Issue} }

func (e *Error) Error() string {
	return e.Message
}

func (e *Error) IsEOF() bool {
	return e.ErrType == EndOfFileError
}

func (e *Error) IsUnexpectedEnd() bool {
	return e.ErrType == UnexpectedEndError
}

func (e *Error) IsUnexpectedToken() bool {
	return e.ErrType == UnexpectedTokenError
}

func (e *Error) IsUnexpectedEmptyLine(stmtCount int) bool {
	return e.IsUnexpectedEnd() && stmtCount == 0
}

func InitError(msg string, errType int) *Error {
	return &Error{Message: msg, ErrType: errType, Issue: diag.Issue{Message: msg}}
}

func NewTypeParsingError(tokenLiteral, targetType string, line int) *Error {
	what := fmt.Sprintf("could not parse %q as %s", tokenLiteral, targetType)
	err := InitError(fmt.Sprintf("%s. Line: %d", what, line), SyntaxError)
	err.Issue = diag.Issue{Line: line, Message: what}
	return err
}
