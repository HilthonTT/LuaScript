package diag

import (
	"fmt"
	"strings"
)

type Issue struct {
	Line, Column int
	Message      string
}

type Source interface {
	error
	Issues() []Issue
}

type FileError struct {
	File string
	Err  error
}

func InFile(err error, file string) error {
	if err == nil {
		return nil
	}
	return &FileError{File: file, Err: err}
}

func (e *FileError) Unwrap() error { return e.Err }

func (e *FileError) Error() string {
	src, ok := e.Err.(Source)
	if !ok {
		return e.File + ": " + e.Err.Error()
	}
	issues := src.Issues()
	lines := make([]string, len(issues))
	for i, is := range issues {
		pos := e.File
		if is.Line > 0 {
			pos += fmt.Sprintf(":%d", is.Line)
			if is.Column > 0 {
				pos += fmt.Sprintf(":%d", is.Column)
			}
		}
		lines[i] = pos + ": " + is.Message
	}
	return strings.Join(lines, "\n")
}
