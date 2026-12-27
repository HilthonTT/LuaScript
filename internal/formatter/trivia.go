package formatter

import "strings"

type TriviaKind int

const (
	LineComment TriviaKind = iota
	LongComment
	BlankLine
)

type Trivia struct {
	Line int
	Col  int
	Kind TriviaKind
	Text string
	// Trailing marks a comment that follows code on its line.
	Trailing bool
}

// scanTrivia collects the comments and blank lines of src, in source order.
// String contents are skipped, so "--" inside one is not a comment.
func scanTrivia(src string) []Trivia {
	var out []Trivia
	line, lineStart := 1, 0
	lastBlank := 0

	// skipTo moves past src[i:end], keeping the line count.
	skipTo := func(i, end int) int {
		if n := strings.Count(src[i:end], "\n"); n > 0 {
			line += n
			lineStart = i + strings.LastIndexByte(src[i:end], '\n') + 1
		}
		return end
	}

	for i := 0; i < len(src); {
		if i == lineStart {
			end := lineEnd(src, i)
			if end < len(src) && strings.TrimSpace(src[i:end]) == "" {
				if lastBlank != line-1 {
					out = append(out, Trivia{Line: line, Col: 1, Kind: BlankLine})
				}
				lastBlank = line
				i = skipTo(i, end+1)
				continue
			}
		}

		switch c := src[i]; {
		case c == '"' || c == '\'' || c == '`':
			i = skipTo(i, stringEnd(src, i))
		case c == '[' && longBracketEnd(src, i) > 0:
			i = skipTo(i, longBracketEnd(src, i))
		case strings.HasPrefix(src[i:], "--"):
			t := Trivia{Line: line, Col: i - lineStart + 1, Kind: LongComment}
			t.Trailing = strings.TrimSpace(src[lineStart:i]) != ""
			end := longBracketEnd(src, i+2)
			if end < 0 {
				t.Kind = LineComment
				end = lineEnd(src, i)
			}
			t.Text = src[i:end]
			i = skipTo(i, end)
			out = append(out, t)
		default:
			i = skipTo(i, i+1)
		}
	}
	return out
}

func lineEnd(src string, i int) int {
	if n := strings.IndexByte(src[i:], '\n'); n >= 0 {
		return i + n
	}
	return len(src)
}

// stringEnd returns the index after the quoted string that starts at src[i].
func stringEnd(src string, i int) int {
	quote := src[i]
	for i++; i < len(src); i++ {
		switch src[i] {
		case '\\':
			i++
		case quote:
			return i + 1
		}
	}
	return len(src)
}

// longBracketEnd returns the index after the long bracket ([[...]], [=[...]=])
// that starts at src[i], or -1 when none does.
func longBracketEnd(src string, i int) int {
	if i >= len(src) || src[i] != '[' {
		return -1
	}
	level := 0
	for i+1+level < len(src) && src[i+1+level] == '=' {
		level++
	}
	if i+1+level >= len(src) || src[i+1+level] != '[' {
		return -1
	}
	body := i + level + 2
	closing := "]" + strings.Repeat("=", level) + "]"
	if n := strings.Index(src[body:], closing); n >= 0 {
		return body + n + len(closing)
	}
	return len(src)
}

func normalizeLineComment(text string) string {
	t := strings.TrimRight(text, " \t\r")
	if strings.HasPrefix(t, "--!") {
		return t
	}
	body := strings.TrimPrefix(t, "--")
	if body == "" || strings.TrimLeft(body, "-") == "" {
		return t
	}
	if strings.HasPrefix(body, " ") {
		return t
	}
	return "-- " + body
}
