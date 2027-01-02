package main

import (
	_ "embed"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

// Colors of VS Code's Dark Modern theme and its default terminal palette.
var (
	cBg          = rgb(0x1f1f1f)
	cSide        = rgb(0x181818)
	cBorder      = rgb(0x2b2b2b)
	cField       = rgb(0x222222)
	cFieldBorder = rgb(0x3c3c3c)
	cSelected    = rgb(0x37373d)
	cLineBorder  = rgb(0x2f2f2f)
	cText        = rgb(0xcccccc)
	cBright      = rgb(0xffffff)
	cDim         = rgb(0x9d9d9d)
	cFaint       = rgb(0x868686)
	cGutter      = rgb(0x6e7681)
	cAccent      = rgb(0x0078d4)
	cBadge       = rgb(0x616161)
	cCursor      = rgb(0xaeafad)
	cFileIcon    = rgb(0x519aba)

	cKeyword  = rgb(0xc586c0)
	cStorage  = rgb(0x569cd6)
	cType     = rgb(0x4ec9b0)
	cFunc     = rgb(0xdcdcaa)
	cVar      = rgb(0x9cdcfe)
	cString   = rgb(0xce9178)
	cNumber   = rgb(0xb5cea8)
	cComment  = rgb(0x6a9955)
	cBracket1 = rgb(0xffd700)
	cBracket2 = rgb(0xda70d6)
	cBracket3 = rgb(0x179fff)

	cRed     = rgb(0xf14c4c)
	cOK      = rgb(0x23d18b)
	cYellow  = rgb(0xe5e510)
	cBlue    = rgb(0x3b8eea)
	cMagenta = rgb(0xd670d6)
	cCyan    = rgb(0x29b8db)

	cDotRed   = rgb(0xff5f57)
	cDotAmber = rgb(0xfebc2e)
	cDotGreen = rgb(0x28c840)
)

func rgb(v uint32) color.RGBA {
	return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 0xff}
}

// Span is a run of styled text on one line.
type Span struct {
	Text string
	FG   color.RGBA
	Bold bool
}

// Line is one row of styled text.
type Line []Span

func plain(s string, c color.RGBA) Line { return Line{{Text: s, FG: c}} }

func (l Line) text() string {
	var b strings.Builder
	for _, s := range l {
		b.WriteString(s.Text)
	}
	return b.String()
}

// scale renders at twice the displayed size, so recordings stay sharp on
// high-density screens. Every length is in image pixels.
const (
	scale      = 2
	fontSize   = 15 * scale
	lineHeight = 24 * scale
	baseline   = 7 * scale
)

var (
	//go:embed fonts/IBMPlexMono-Regular.ttf
	plexRegular []byte
	//go:embed fonts/IBMPlexMono-SemiBold.ttf
	plexSemiBold []byte
	//go:embed fonts/IBMPlexSans-Regular.ttf
	sansRegular []byte
	//go:embed fonts/IBMPlexSans-SemiBold.ttf
	sansSemiBold []byte
	//go:embed fonts/codicon.ttf
	codicons []byte
)

type fonts struct {
	regular, bold           font.Face
	ui11, ui11b, ui12, ui13 font.Face
	icon14, icon16, icon24  font.Face
	advance                 int
}

func loadFonts() *fonts {
	reg := face(plexRegular, fontSize)
	adv, _ := reg.GlyphAdvance('M')
	return &fonts{
		regular: reg, bold: face(plexSemiBold, fontSize), advance: adv.Round(),
		ui11: face(sansRegular, 11*scale), ui11b: face(sansSemiBold, 11*scale),
		ui12: face(sansRegular, 12*scale), ui13: face(sansRegular, 13*scale),
		icon14: face(codicons, 14*scale), icon16: face(codicons, 16*scale), icon24: face(codicons, 24*scale),
	}
}

// Editor shows a source file with line numbers and a caret.
type Editor struct {
	File   string
	Lines  []string
	Rows   int
	Row    int // caret position
	Col    int
	Caret  bool
	Marked int // 1-based line drawn with an error underline, 0 for none
}

// Term is a scrolling terminal.
type Term struct {
	Lines []Line
	Rows  int
	Caret bool
}

func (t *Term) Print(l Line) { t.Lines = append(t.Lines, l) }

// Append adds text to the last line (creating one if needed).
func (t *Term) Append(s Span) {
	if len(t.Lines) == 0 {
		t.Lines = append(t.Lines, Line{})
	}
	t.Lines[len(t.Lines)-1] = append(t.Lines[len(t.Lines)-1], s)
}

func (t *Term) visible() []Line {
	if len(t.Lines) > t.Rows {
		return t.Lines[len(t.Lines)-t.Rows:]
	}
	return t.Lines
}

func (w *Window) drawText(dst *image.RGBA, x, y int, s Span) int {
	face := w.f.regular
	if s.Bold {
		face = w.f.bold
	}
	d := font.Drawer{Dst: dst, Src: image.NewUniform(s.FG), Face: face, Dot: fixed.P(x, y)}
	for _, r := range s.Text {
		if r == '\t' {
			x += 4 * w.f.advance
			continue
		}
		// Block glyphs leave gaps between rows, so draw the ones in the REPL
		// banner as cell-filling rectangles.
		if drawBlock(dst, r, x, y, w.f.advance, s.FG) {
			x += w.f.advance
			continue
		}
		d.Dot = fixed.P(x, y)
		d.DrawString(string(r))
		x += w.f.advance
	}
	return x
}

func drawBlock(dst *image.RGBA, r rune, x, base, adv int, c color.RGBA) bool {
	top := base - lineHeight + baseline
	mid, bottom := top+lineHeight/2, top+lineHeight
	switch r {
	case '█':
		fillRect(dst, image.Rect(x, top, x+adv, bottom), c)
	case '▀':
		fillRect(dst, image.Rect(x, top, x+adv, mid), c)
	case '▄':
		fillRect(dst, image.Rect(x, mid, x+adv, bottom), c)
	default:
		return false
	}
	return true
}

func fillRect(dst *image.RGBA, r image.Rectangle, c color.RGBA) {
	draw.Draw(dst, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func fillCircle(dst *image.RGBA, cx, cy, rad int, c color.RGBA) {
	// Supersampled so the traffic lights are not jagged.
	for y := cy - rad - 1; y <= cy+rad+1; y++ {
		for x := cx - rad - 1; x <= cx+rad+1; x++ {
			hits := 0
			for sy := 0; sy < 4; sy++ {
				for sx := 0; sx < 4; sx++ {
					dx := float64(x) + (float64(sx)+0.5)/4 - float64(cx) - 0.5
					dy := float64(y) + (float64(sy)+0.5)/4 - float64(cy) - 0.5
					if dx*dx+dy*dy <= float64(rad*rad) {
						hits++
					}
				}
			}
			if hits > 0 {
				bg := dst.RGBAAt(x, y)
				dst.SetRGBA(x, y, blend(bg, c, float64(hits)/16))
			}
		}
	}
}

func blend(a, b color.RGBA, t float64) color.RGBA {
	m := func(x, y uint8) uint8 { return uint8(float64(x)*(1-t) + float64(y)*t + 0.5) }
	return color.RGBA{m(a.R, b.R), m(a.G, b.G), m(a.B, b.B), 0xff}
}

// Recorder turns a sequence of window states into an animated GIF. Only the
// changed pixels of each frame are stored, so typing costs a few bytes.
type Recorder struct {
	win    *Window
	pal    color.Palette
	cache  map[color.RGBA]uint8
	frames []*image.Paletted
	delays []int
	prev   *image.Paletted
}

func NewRecorder(w *Window) *Recorder {
	return &Recorder{win: w, pal: buildPalette(), cache: map[color.RGBA]uint8{}}
}

// buildPalette spans the theme colors blended onto the backgrounds they are
// drawn on, so antialiased edges quantize cleanly without dithering. Entry 0 is
// the transparent color outside the rounded corners.
func buildPalette() color.Palette {
	pal := color.Palette{color.RGBA{}}
	seen := map[color.RGBA]bool{}
	add := func(bg color.RGBA, steps int, fgs ...color.RGBA) {
		for _, fg := range fgs {
			for i := range steps + 1 {
				c := blend(bg, fg, float64(i)/float64(steps))
				if !seen[c] {
					seen[c] = true
					pal = append(pal, c)
				}
			}
		}
	}
	add(cBg, 6, cText, cGutter, cKeyword, cStorage, cType, cFunc, cVar, cString, cNumber, cComment, cBracket1, cBracket2, cBracket3, cRed)
	add(cBg, 1, cCursor, cBorder, cLineBorder)
	add(cBg, 4, cDim, cBright, cFileIcon)
	add(cSide, 6, cText, cDim, cBright, cRed)
	add(cSide, 5, cOK, cYellow, cBlue, cMagenta, cCyan, cFaint)
	add(cSide, 4, cDotRed, cDotAmber, cDotGreen)
	add(cSide, 1, cAccent, cFieldBorder)
	add(cField, 4, cDim)
	add(cSelected, 4, cBright, cRed, cFileIcon)
	add(cBadge, 3, cBright)
	if len(pal) > 256 {
		panic("media: the palette has more than 256 colors")
	}
	return pal
}

func (r *Recorder) quantize(img *image.RGBA) *image.Paletted {
	p := image.NewPaletted(img.Bounds(), r.pal)
	for i := 0; i < len(img.Pix); i += 4 {
		c := color.RGBA{img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]}
		if c.A == 0 {
			continue
		}
		idx, ok := r.cache[c]
		if !ok {
			idx = uint8(r.pal.Index(c))
			r.cache[c] = idx
		}
		p.Pix[i/4] = idx
	}
	return p
}

// Snap records the current window state, shown for ms milliseconds.
func (r *Recorder) Snap(ms int) {
	cur := r.quantize(r.win.Render())
	delay := (ms + 5) / 10
	if r.prev == nil {
		r.frames = append(r.frames, cur)
		r.delays = append(r.delays, delay)
		r.prev = cur
		return
	}
	prev := r.prev
	box, changed := diffBox(prev, cur)
	r.prev = cur
	if !changed {
		r.delays[len(r.delays)-1] += delay
		return
	}
	r.frames = append(r.frames, changes(prev, cur, box))
	r.delays = append(r.delays, delay)
}

// changes is the part of cur inside box, transparent where prev already shows
// the same pixel, which compresses far better than repeating it.
func changes(prev, cur *image.Paletted, box image.Rectangle) *image.Paletted {
	out := image.NewPaletted(box, cur.Palette)
	for y := box.Min.Y; y < box.Max.Y; y++ {
		for x := box.Min.X; x < box.Max.X; x++ {
			if i := cur.ColorIndexAt(x, y); i != prev.ColorIndexAt(x, y) {
				out.SetColorIndex(x, y, i)
			}
		}
	}
	return out
}

func diffBox(a, b *image.Paletted) (image.Rectangle, bool) {
	w, h := a.Rect.Dx(), a.Rect.Dy()
	minX, minY, maxX, maxY := w, h, -1, -1
	for y := 0; y < h; y++ {
		row := y * a.Stride
		for x := 0; x < w; x++ {
			if a.Pix[row+x] != b.Pix[row+x] {
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				maxY = y
			}
		}
	}
	if maxX < 0 {
		return image.Rectangle{}, false
	}
	return image.Rect(minX, minY, maxX+1, maxY+1), true
}

// Save writes the GIF. It opens on the finished screen, so a still preview or a
// viewer that does not animate shows the result instead of an empty window.
func (r *Recorder) Save(path string) {
	r.frames = append([]*image.Paletted{r.prev}, r.frames...)
	r.delays = append([]int{200}, r.delays...)
	disposal := make([]byte, len(r.frames))
	for i := range disposal {
		disposal[i] = gif.DisposalNone
	}
	f, err := os.Create(path)
	check(err)
	defer f.Close()
	check(gif.EncodeAll(f, &gif.GIF{
		Image:     r.frames,
		Delay:     r.delays,
		Disposal:  disposal,
		LoopCount: 0,
		Config:    image.Config{ColorModel: r.pal, Width: r.win.W, Height: r.win.H},
	}))
}
