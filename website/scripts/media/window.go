package main

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// The window is laid out like VS Code with its Dark Modern theme.
const (
	windowW     = 1000 * scale
	titleH      = 38 * scale
	activityW   = 48 * scale
	sidebarW    = 152 * scale
	tabH        = 36 * scale
	crumbsH     = 26 * scale
	editorPad   = 8 * scale
	panelHeadH  = 38 * scale
	panelPad    = 10 * scale
	statusH     = 24 * scale
	minimapW    = 66 * scale
	panelIndent = 20 * scale
	radius      = 11 * scale
)

const (
	iconFiles    = '\ueaf0'
	iconSearch   = '\uea6d'
	iconGit      = '\uea68'
	iconDebug    = '\ueb91'
	iconExt      = '\ueae6'
	iconAccount  = '\ueb99'
	iconGear     = '\ueb51'
	iconRight    = '\ueab6'
	iconDown     = '\ueab4'
	iconUp       = '\ueab7'
	iconTerminal = '\uea85'
	iconAdd      = '\uea60'
	iconSplit    = '\ueb56'
	iconTrash    = '\uea81'
	iconClose    = '\uea76'
	iconError    = '\uea87'
	iconWarning  = '\uea6c'
	iconBell     = '\ueaa2'
	iconBranch   = '\uec6f'
	iconSidebar  = '\uebf3'
	iconPanel    = '\uebf2'
	iconMore     = '\uea7c'
	iconBack     = '\uea9b'
	iconForward  = '\uea9c'
	iconDirty    = '\uea71'
)

type Window struct {
	W, H  int
	Shell string // name of the terminal tab
	f     *fonts

	Editor *Editor
	Term   *Term
}

func editorWindow(f *fonts, file string, editorRows, termRows int) *Window {
	h := titleH + tabH + crumbsH + 2*editorPad + editorRows*lineHeight + panelHeadH + termRows*lineHeight + panelPad + statusH
	return &Window{W: windowW, H: h, Shell: "bash", f: f,
		Editor: &Editor{File: file, Rows: editorRows}, Term: &Term{Rows: termRows}}
}

func termWindow(f *fonts, shell string, rows int) *Window {
	h := titleH + panelHeadH + rows*lineHeight + panelPad + statusH
	return &Window{W: windowW, H: h, Shell: shell, f: f, Term: &Term{Rows: rows}}
}

func (w *Window) errors() int {
	if w.Editor != nil && w.Editor.Marked > 0 {
		return 1
	}
	return 0
}

func (w *Window) Render() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w.W, w.H))
	fillRect(img, img.Bounds(), cSide)
	w.titleBar(img)
	w.activityBar(img)
	w.statusBar(img)

	left, top := activityW, titleH
	if w.Editor != nil {
		w.explorer(img)
		left += sidebarW
		top = w.editor(img, left)
	}
	w.panel(img, left, top)

	fillRect(img, image.Rect(0, titleH-scale, w.W, titleH), cBorder)
	fillRect(img, image.Rect(activityW-scale, titleH, activityW, w.H-statusH), cBorder)
	fillRect(img, image.Rect(0, w.H-statusH, w.W, w.H-statusH+scale), cBorder)
	roundCorners(img)
	return img
}

func (w *Window) titleBar(img *image.RGBA) {
	mid := titleH / 2
	for i, c := range []color.RGBA{cDotRed, cDotAmber, cDotGreen} {
		fillCircle(img, (20+i*20)*scale, mid, 6*scale, c)
	}
	const boxW, boxH = 380 * scale, 24 * scale
	x := (w.W - boxW) / 2
	w.icon(img, w.f.icon16, x-44*scale, mid, iconBack, cDim)
	w.icon(img, w.f.icon16, x-20*scale, mid, iconForward, cFaint)
	outlined(img, image.Rect(x, mid-boxH/2, x+boxW, mid+boxH/2), cField, cFieldBorder)
	label := "demo"
	lw := textWidth(w.f.ui12, label)
	w.icon(img, w.f.icon14, (w.W-lw)/2-10*scale, mid, iconSearch, cDim)
	w.ui(img, w.f.ui12, (w.W-lw)/2+4*scale, mid, label, cDim)
	w.icon(img, w.f.icon16, w.W-50*scale, mid, iconSidebar, cText)
	w.icon(img, w.f.icon16, w.W-24*scale, mid, iconPanel, cText)
}

func (w *Window) activityBar(img *image.RGBA) {
	mid := activityW / 2
	for i, r := range []rune{iconFiles, iconSearch, iconGit, iconDebug, iconExt} {
		y := titleH + (24+i*48)*scale
		if y+24*scale > w.H-statusH-96*scale {
			break
		}
		c := cFaint
		if i == 0 && w.Editor != nil {
			c = cBright
			fillRect(img, image.Rect(0, y-24*scale, 2*scale, y+24*scale), cAccent)
		}
		w.icon(img, w.f.icon24, mid, y, r, c)
	}
	w.icon(img, w.f.icon24, mid, w.H-statusH-72*scale, iconAccount, cFaint)
	w.icon(img, w.f.icon24, mid, w.H-statusH-24*scale, iconGear, cFaint)
}

func (w *Window) explorer(img *image.RGBA) {
	x, y := activityW, titleH
	right := x + sidebarW
	w.ui(img, w.f.ui11, x+20*scale, y+18*scale, "EXPLORER", cText)
	w.icon(img, w.f.icon16, right-18*scale, y+18*scale, iconMore, cText)

	y += 36 * scale
	w.icon(img, w.f.icon16, x+12*scale, y+11*scale, iconDown, cText)
	w.ui(img, w.f.ui11b, x+22*scale, y+11*scale, "DEMO", cText)

	y += 22 * scale
	fillRect(img, image.Rect(x, y, right-scale, y+22*scale), cSelected)
	c := cBright
	if n := w.errors(); n > 0 {
		c = cRed
		w.ui(img, w.f.ui12, right-20*scale, y+11*scale, strconv.Itoa(n), c)
	}
	fileIcon(img, x+31*scale, y+11*scale, cSelected)
	w.ui(img, w.f.ui13, x+42*scale, y+11*scale, w.Editor.File, c)

	y = w.H - statusH - 48*scale
	for i, name := range []string{"OUTLINE", "TIMELINE"} {
		row := y + i*24*scale
		fillRect(img, image.Rect(x, row, right, row+scale), cBorder)
		w.icon(img, w.f.icon16, x+12*scale, row+12*scale, iconRight, cText)
		w.ui(img, w.f.ui11b, x+22*scale, row+12*scale, name, cText)
	}
	fillRect(img, image.Rect(right-scale, titleH, right, w.H-statusH), cBorder)
}

// fileIcon is a moon on a blue disc, as in the LuaScript logo.
func fileIcon(img *image.RGBA, cx, cy int, bg color.RGBA) {
	fillCircle(img, cx, cy, 6*scale, cFileIcon)
	fillCircle(img, cx+2*scale, cy-2*scale, 2*scale, bg)
}

// editor draws the tabs, the breadcrumbs and the code right of left, and
// returns where the panel below them starts.
func (w *Window) editor(img *image.RGBA, left int) int {
	e := w.Editor
	y := titleH
	fillRect(img, image.Rect(left, y+tabH-scale, w.W, y+tabH), cBorder)

	nameColor := cBright
	if w.errors() > 0 {
		nameColor = cRed
	}
	mid := y + tabH/2
	nameEnd := left + 32*scale + textWidth(w.f.ui13, e.File)
	tabEnd := nameEnd + 36*scale
	fillRect(img, image.Rect(left, y, tabEnd, y+tabH), cBg)
	fillRect(img, image.Rect(left, y, tabEnd, y+scale), cAccent)
	fillRect(img, image.Rect(tabEnd, y, tabEnd+scale, y+tabH), cBorder)
	fileIcon(img, left+19*scale, mid, cBg)
	w.ui(img, w.f.ui13, left+32*scale, mid, e.File, nameColor)
	mark := iconClose
	if e.Caret {
		mark = iconDirty
	}
	w.icon(img, w.f.icon16, nameEnd+18*scale, mid, mark, cText)
	w.icon(img, w.f.icon16, w.W-46*scale, mid, iconSplit, cText)
	w.icon(img, w.f.icon16, w.W-20*scale, mid, iconMore, cText)

	y += tabH
	bottom := y + crumbsH + 2*editorPad + e.Rows*lineHeight
	fillRect(img, image.Rect(left, y, w.W, bottom), cBg)
	x := w.ui(img, w.f.ui12, left+19*scale, y+crumbsH/2, "demo", cDim)
	w.icon(img, w.f.icon14, x+9*scale, y+crumbsH/2, iconRight, cDim)
	w.ui(img, w.f.ui12, x+18*scale, y+crumbsH/2, e.File, cDim)
	y += crumbsH + editorPad

	gutter := left + 14*scale
	code := gutter + 5*w.f.advance
	right := w.W - minimapW
	depth := 0
	for n, src := range e.Lines {
		if n >= e.Rows {
			break
		}
		row := y + n*lineHeight
		base := row + lineHeight - baseline
		active := e.Caret && n == e.Row
		numColor := cGutter
		if active {
			fillRect(img, image.Rect(code-scale, row, right, row+scale), cLineBorder)
			fillRect(img, image.Rect(code-scale, row+lineHeight-scale, right, row+lineHeight), cLineBorder)
			numColor = cText
		}
		num := strconv.Itoa(n + 1)
		w.drawText(img, gutter+(3-len(num))*w.f.advance, base, Span{Text: num, FG: numColor})

		x := code
		mini := right + 6*scale
		for _, s := range colorBrackets(highlight(src), &depth) {
			if s.Text != "" && strings.TrimSpace(s.Text) != "" {
				lead := len(s.Text) - len(strings.TrimLeft(s.Text, " "))
				fillRect(img, image.Rect(mini+lead*scale, y+n*3*scale, mini+utf8.RuneCountInString(s.Text)*scale, y+n*3*scale+2*scale), blend(cBg, s.FG, 0.5))
			}
			mini += utf8.RuneCountInString(s.Text) * scale
			x = w.drawText(img, x, base, s)
		}
		if e.Marked == n+1 {
			line := strings.TrimLeft(src, " ")
			w.squiggle(img, code+(len(src)-len(line))*w.f.advance, base+4*scale, utf8.RuneCountInString(line))
			fillRect(img, image.Rect(w.W-5*scale, row+8*scale, w.W, row+12*scale), cRed)
		}
		if active {
			cx := code + e.Col*w.f.advance
			fillRect(img, image.Rect(cx, row+3*scale, cx+2*scale, row+lineHeight-3*scale), cCursor)
		}
	}
	return bottom
}

// colorBrackets gives nested brackets the alternating colors VS Code uses.
func colorBrackets(l []Span, depth *int) []Span {
	colors := []color.RGBA{cBracket1, cBracket2, cBracket3}
	for i, s := range l {
		if s.FG != cText || len(s.Text) != 1 {
			continue
		}
		switch s.Text {
		case "(", "[", "{":
			l[i].FG = colors[*depth%3]
			*depth++
		case ")", "]", "}":
			*depth = max(*depth-1, 0)
			l[i].FG = colors[*depth%3]
		}
	}
	return l
}

func (w *Window) panel(img *image.RGBA, left, top int) {
	fillRect(img, image.Rect(left, top, w.W, w.H-statusH), cSide)
	fillRect(img, image.Rect(left, top, w.W, top+scale), cBorder)
	mid := top + panelHeadH/2
	x := left + panelIndent
	for _, name := range []string{"PROBLEMS", "OUTPUT", "DEBUG CONSOLE", "TERMINAL"} {
		c := cDim
		if name == "TERMINAL" {
			c = cBright
		}
		end := w.ui(img, w.f.ui11, x, mid, name, c)
		if name == "TERMINAL" {
			fillRect(img, image.Rect(x, mid+11*scale, end, mid+12*scale), cAccent)
		}
		if n := w.errors(); n > 0 && name == "PROBLEMS" {
			cx := end + 13*scale
			fillCircle(img, cx, mid, 8*scale, cBadge)
			label := strconv.Itoa(n)
			w.ui(img, w.f.ui11, cx-textWidth(w.f.ui11, label)/2, mid, label, cBright)
			end = cx + 8*scale
		}
		x = end + 22*scale
	}
	right := w.W - 20*scale
	for i, r := range []rune{iconClose, iconUp, iconMore, iconTrash, iconSplit, iconAdd} {
		w.icon(img, w.f.icon16, right-i*25*scale, mid, r, cText)
	}
	x = right - 6*25*scale - textWidth(w.f.ui12, w.Shell)
	w.ui(img, w.f.ui12, x, mid, w.Shell, cText)
	w.icon(img, w.f.icon16, x-13*scale, mid, iconTerminal, cText)

	vis := w.Term.visible()
	for i, l := range vis {
		base := top + panelHeadH + (i+1)*lineHeight - baseline
		x := left + panelIndent
		for _, s := range l {
			x = w.drawText(img, x, base, s)
		}
		if w.Term.Caret && i == len(vis)-1 {
			fillRect(img, image.Rect(x, base-14*scale, x+w.f.advance, base+4*scale), cText)
		}
	}
}

func (w *Window) statusBar(img *image.RGBA) {
	mid := w.H - statusH/2
	w.icon(img, w.f.icon14, 20*scale, mid, iconBranch, cText)
	x := w.ui(img, w.f.ui12, 30*scale, mid, "main", cText) + 20*scale
	w.icon(img, w.f.icon14, x, mid, iconError, cText)
	x = w.ui(img, w.f.ui12, x+10*scale, mid, strconv.Itoa(w.errors()), cText) + 14*scale
	w.icon(img, w.f.icon14, x, mid, iconWarning, cText)
	w.ui(img, w.f.ui12, x+10*scale, mid, "0", cText)

	x = w.W - 24*scale
	w.icon(img, w.f.icon14, x, mid, iconBell, cText)
	if w.Editor == nil {
		return
	}
	pos := "Ln " + strconv.Itoa(w.Editor.Row+1) + ", Col " + strconv.Itoa(w.Editor.Col+1)
	x -= 14 * scale
	for _, s := range []string{"LuaScript", "LF", "UTF-8", "Spaces: 4", pos} {
		x -= textWidth(w.f.ui12, s)
		w.ui(img, w.f.ui12, x, mid, s, cText)
		x -= 18 * scale
	}
}

func textWidth(f font.Face, s string) int { return font.MeasureString(f, s).Ceil() }

// ui draws interface text centered on y and returns where it ends.
func (w *Window) ui(img *image.RGBA, f font.Face, x, y int, s string, c color.RGBA) int {
	d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y+f.Metrics().CapHeight.Round()/2)}
	d.DrawString(s)
	return d.Dot.X.Ceil()
}

func (w *Window) icon(img *image.RGBA, f font.Face, cx, cy int, r rune, c color.RGBA) {
	b, _, ok := f.GlyphBounds(r)
	if !ok {
		panic("media: the icon font has no glyph " + strconv.QuoteRuneToASCII(r))
	}
	x := cx - (b.Min.X+b.Max.X).Round()/2
	y := cy - (b.Min.Y+b.Max.Y).Round()/2
	(&font.Drawer{Dst: img, Src: image.NewUniform(c), Face: f, Dot: fixed.P(x, y)}).DrawString(string(r))
}

func outlined(img *image.RGBA, r image.Rectangle, fill, border color.RGBA) {
	fillRect(img, image.Rect(r.Min.X+2*scale, r.Min.Y, r.Max.X-2*scale, r.Max.Y), border)
	fillRect(img, image.Rect(r.Min.X, r.Min.Y+2*scale, r.Max.X, r.Max.Y-2*scale), border)
	fillRect(img, image.Rect(r.Min.X+scale, r.Min.Y+scale, r.Max.X-scale, r.Max.Y-scale), border)
	fillRect(img, image.Rect(r.Min.X+2*scale, r.Min.Y+scale, r.Max.X-2*scale, r.Max.Y-scale), fill)
	fillRect(img, image.Rect(r.Min.X+scale, r.Min.Y+2*scale, r.Max.X-scale, r.Max.Y-2*scale), fill)
}

func roundCorners(img *image.RGBA) {
	w, h := img.Rect.Dx(), img.Rect.Dy()
	for y := range radius {
		for x := range radius {
			dx, dy := radius-x, radius-y
			if (2*dx-1)*(2*dx-1)+(2*dy-1)*(2*dy-1) <= 4*radius*radius {
				continue
			}
			for _, p := range []image.Point{{X: x, Y: y}, {X: w - 1 - x, Y: y}, {X: x, Y: h - 1 - y}, {X: w - 1 - x, Y: h - 1 - y}} {
				img.SetRGBA(p.X, p.Y, color.RGBA{})
			}
		}
	}
}

func (w *Window) squiggle(img *image.RGBA, x, y, cols int) {
	const amplitude, period = 1.25 * scale, 6.0 * scale
	for i := 0; i < cols*w.f.advance; i++ {
		mid := float64(y) + amplitude*math.Sin(2*math.Pi*float64(i)/period)
		for py := y - 3*scale; py <= y+3*scale; py++ {
			cover := min(1, 0.6*scale+0.5-math.Abs(float64(py)-mid))
			if cover > 0 {
				img.SetRGBA(x+i, py, blend(img.RGBAAt(x+i, py), cRed, cover))
			}
		}
	}
}
