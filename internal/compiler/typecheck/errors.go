package typecheck

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hilthontt/luascript/v3/internal/compiler/diag"
)

type TypeError struct {
	Line    int
	Code    string
	Message string
	Got     *Type
	Want    *Type

	// Field is the path inside a table literal where a contextual check
	// failed ("age", "address.city", "[2]"); empty elsewhere.
	Field string
}

func (e *TypeError) Format() string {
	return fmt.Sprintf("%s at line %d", e.Text(), e.Line)
}

func (e *TypeError) Text() string {
	if e.Got == nil || e.Want == nil {
		return e.Message
	}
	text := fmt.Sprintf("Type %s could not be converted into %s", quoteType(e.Got), quoteType(e.Want))
	if e.Field != "" {
		text += fmt.Sprintf(" in field %q", e.Field)
	}
	return text
}

func quoteType(t *Type) string {
	s := t.String()
	if strings.Contains(s, "\"") {
		return "'" + s + "'"
	}
	return strconv.Quote(s)
}

type TypeErrors struct {
	Errors []TypeError
}

func (te *TypeErrors) Issues() []diag.Issue {
	issues := make([]diag.Issue, len(te.Errors))
	for i, e := range te.Errors {
		issues[i] = diag.Issue{Line: e.Line, Message: e.Text()}
	}
	return issues
}

func (te *TypeErrors) Error() string {
	if te == nil || len(te.Errors) == 0 {
		return "no type errors"
	}
	parts := make([]string, len(te.Errors))
	for i, e := range te.Errors {
		parts[i] = e.Format()
	}
	return strings.Join(parts, "\n")
}

func sortByLine(errs []TypeError) {
	sort.SliceStable(errs, func(i, j int) bool {
		return errs[i].Line < errs[j].Line
	})
}

func (c *checker) errf(line int, code, format string, args ...any) {
	if c.silent {
		return
	}
	c.errors = append(c.errors, TypeError{
		Line:    line,
		Code:    code,
		Message: fmt.Sprintf(format, args...),
	})
}

func (c *checker) errAssign(line int, got, want *Type) {
	if c.silent {
		return
	}
	c.errors = append(c.errors, TypeError{
		Line: line,
		Code: "incompat-assign",
		Got:  reportedGot(got, want),
		Want: want,
	})
}

func reportedGot(got, want *Type) *Type {
	if mentionsLiteral(want) {
		return got
	}
	return widen(got)
}

func mentionsLiteral(t *Type) bool {
	if t == nil {
		return false
	}
	if t.Kind == KindLiteral {
		return true
	}
	if t.Kind == KindUnion {
		for _, m := range t.Union {
			if m.Kind == KindLiteral {
				return true
			}
		}
	}
	return false
}
