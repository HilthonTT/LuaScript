package lsp

import (
	"net/url"
	"sort"
	"strings"
	"unicode/utf8"
)

// document is an open file. The compiler reports 1-based lines and rune
// columns, the client 0-based lines and UTF-16 columns; both convert to byte
// offsets into text.
type document struct {
	uri     string // as the client spelled it when opening
	version int32
	text    string // lines end in \n or \r\n
	lines   []int  // offset at which each line starts
}

// documentKey maps the spellings of a URI that name the same file to one key:
// clients differ in what they percent-encode and in the case of a drive
// letter (file:///c%3A/x and file:///C:/x).
func documentKey(uri string) string {
	key, err := url.PathUnescape(uri)
	if err != nil {
		return uri
	}
	if path, ok := strings.CutPrefix(key, "file:///"); ok && len(path) > 1 && path[1] == ':' {
		return "file:///" + strings.ToLower(path[:1]) + path[1:]
	}
	return key
}

// A lone \r ends a line in LSP but not in the compiler. Replacing it keeps the
// two line counts equal and all offsets unchanged.
var loneCR = strings.NewReplacer("\r\n", "\r\n", "\r", "\n")

func (d *document) setText(text string) {
	d.text = loneCR.Replace(text)
	d.lines = []int{0}
	for i := range len(d.text) {
		if d.text[i] == '\n' {
			d.lines = append(d.lines, i+1)
		}
	}
}

func (d *document) apply(c contentChange) {
	if c.Range == nil {
		d.setText(c.Text)
		return
	}
	start := d.offset(c.Range.Start)
	end := max(start, d.offset(c.Range.End))
	d.setText(d.text[:start] + c.Text + d.text[end:])
}

// line returns 0-based line n without its line ending.
func (d *document) line(n int) string {
	end := len(d.text)
	if n+1 < len(d.lines) {
		end = d.lines[n+1]
	}
	return strings.TrimRight(d.text[d.lines[n]:end], "\r\n")
}

func utf16Len(s string) (n int) {
	for _, r := range s {
		n += utf16Width(r)
	}
	return n
}

func utf16Width(r rune) int {
	if r > 0xFFFF {
		return 2
	}
	return 1
}

func (d *document) position(offset int) position {
	line := sort.SearchInts(d.lines, offset+1) - 1
	return position{uint32(line), uint32(utf16Len(d.text[d.lines[line]:offset]))}
}

// offset converts a position. A column past the end of its line means the end
// of the line, and a line past the end of the document means its end.
func (d *document) offset(p position) int {
	if uint64(p.Line) >= uint64(len(d.lines)) {
		return len(d.text)
	}
	line, units := d.line(int(p.Line)), uint64(0)
	for i, r := range line {
		units += uint64(utf16Width(r))
		if units > uint64(p.Character) {
			return d.lines[p.Line] + i
		}
	}
	return d.lines[p.Line] + len(line)
}

// span is the range from a compiler position to the end of its line. Column 0
// stands for the whole line.
func (d *document) span(line, col int) textRange {
	n := min(max(line, 1), len(d.lines)) - 1
	text := d.line(n)
	start, end := 0, utf16Len(text)
	if col > 0 {
		skip := 0
		for ; col > 1 && skip < len(text); col-- {
			_, size := utf8.DecodeRuneInString(text[skip:])
			skip += size
		}
		start = utf16Len(text[:skip])
		end = max(end, start+1) // never empty, so that it stays visible
	}
	return textRange{position{uint32(n), uint32(start)}, position{uint32(n), uint32(end)}}
}

func isIdentByte(b byte) bool {
	return b == '_' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || isDigit(b)
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

func identStart(src string, end int) int {
	for end > 0 && isIdentByte(src[end-1]) {
		end--
	}
	return end
}

// wordAt returns the bounds of the identifier around offset; they are equal if
// there is none.
func wordAt(src string, offset int) (start, end int) {
	start, end = identStart(src, offset), offset
	for end < len(src) && isIdentByte(src[end]) {
		end++
	}
	if start < end && isDigit(src[start]) {
		return start, start
	}
	return start, end
}

// namespaceBefore returns the name before the `.` or `:` that ends at offset
// at, or "" if that is not a plain name.
func namespaceBefore(src string, at int) string {
	if at <= 0 || src[at-1] != '.' && src[at-1] != ':' {
		return ""
	}
	end := at - 1
	begin := identStart(src, end)
	if begin == end || isDigit(src[begin]) || begin > 0 && (src[begin-1] == '.' || src[begin-1] == ':') {
		return ""
	}
	return src[begin:end]
}
