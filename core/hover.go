package core

import (
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
	"github.com/rivo/uniseg"

	"github.com/mm1995tk/shijimi-editor/core/msg"
	"github.com/mm1995tk/shijimi-editor/core/screen"
)

// Hover popup colors; set by applyTheme.

// hoverLines converts hover markdown into wrapped lines at most w cells wide.
func hoverLines(text string, w int) []hoverLine { return wrapHover(parseHover(text), w) }

// wrapHover wraps each logical line to w cells. A rule is left as it is: it is
// drawn at the popup width.
func wrapHover(lines []hoverLine, w int) []hoverLine {
	w = max(w, 1)
	var out []hoverLine
	for _, l := range lines {
		if l.rule {
			out = append(out, l)
			continue
		}
		out = append(out, wrapCells([][]HoverCell{l.cells}, w, l.code)...)
	}
	return out
}

// wrapCells wraps each logical line to w cells. A code line is cut at the
// width. A text line breaks where the Unicode line breaking rules (UAX #14)
// allow: at a space between words, and between the characters of Japanese
// text, but not before 。 or a small kana. Breaking at the last space only
// would leave most of a Japanese line empty when it holds one space.
func wrapCells(lines [][]HoverCell, w int, code bool) []hoverLine {
	var out []hoverLine
	for _, cs := range lines {
		var rows [][]HoverCell
		if code {
			rows = cutCells(cs, w)
		} else {
			rows = breakCells(cs, w)
		}
		for _, r := range rows {
			out = append(out, hoverLine{cells: r, code: code})
		}
	}
	if len(lines) == 0 {
		out = append(out, hoverLine{code: code})
	}
	return out
}

func cellWidth(c HoverCell) int { return ansi.StringWidth(string(c.R)) }

// cutCells cuts cs into rows of at most w cells, wherever the width runs out.
func cutCells(cs []HoverCell, w int) [][]HoverCell {
	var out [][]HoverCell
	for {
		width, cut := 0, len(cs)
		for i, c := range cs {
			cw := cellWidth(c)
			if width+cw > w {
				cut = i
				break
			}
			width += cw
		}
		if cut == len(cs) {
			return append(out, cs)
		}
		if cut == 0 { // first rune wider than w: still make progress
			cut = 1
		}
		out = append(out, cs[:cut])
		cs = cs[cut:]
	}
}

func cellsWidth(cs []HoverCell) int {
	w := 0
	for _, c := range cs {
		w += cellWidth(c)
	}
	return w
}

// lineSegments splits cs at the line break opportunities of UAX #14. Each
// segment is [start, end) in cells and ends with the spaces that follow it.
func lineSegments(cs []HoverCell) [][2]int {
	rs := make([]rune, len(cs))
	for i, c := range cs {
		rs[i] = c.R
	}
	rest, state := string(rs), -1
	var segs [][2]int
	for at := 0; rest != ""; {
		var seg string
		seg, rest, _, state = uniseg.FirstLineSegmentInString(rest, state)
		n := utf8.RuneCountInString(seg)
		segs = append(segs, [2]int{at, at + n})
		at += n
	}
	return segs
}

// breakCells fills rows of at most w cells with the segments of lineSegments.
// Spaces at the end of a row are dropped. A segment wider than w (a long word
// or URL) is cut at the width.
func breakCells(cs []HoverCell, w int) [][]HoverCell {
	trimEnd := func(a, b int) int {
		for b > a && cs[b-1].R == ' ' {
			b--
		}
		return b
	}
	var out [][]HoverCell
	start, end, width := 0, 0, 0 // the row being filled is cs[start:end]
	for _, sg := range lineSegments(cs) {
		body := trimEnd(sg[0], sg[1])
		bw := cellsWidth(cs[sg[0]:body])
		if end > start && width+bw > w {
			out = append(out, cs[start:trimEnd(start, end)])
			start, width = sg[0], 0
		}
		if end == start && bw > w { // a segment wider than the row
			rows := cutCells(cs[sg[0]:body], w)
			out = append(out, rows[:len(rows)-1]...)
			last := rows[len(rows)-1]
			start, width = body-len(last), cellsWidth(last)
		} else {
			width += bw
		}
		// the spaces after the segment count only if more follows on the row
		width += cellsWidth(cs[body:sg[1]])
		end = sg[1]
	}
	return append(out, cs[start:trimEnd(start, end)])
}

// HoverCopyLabel is the click target drawn on the top border's right end.
func HoverCopyLabel() msg.Msg { return msg.T("hover.copybtn") }

// HoverHint is the hint under the hover popup.
func HoverHint() msg.Msg         { return msg.T("hover.hint") }
func hoverHintCopyOnly() msg.Msg { return msg.T("hover.hintcopy") }

// CopyHit reports whether the cell (col, row), relative to the box's top-left
// corner, is on the [Copy] button.
func (v HoverView) CopyHit(col, row, labelW int) bool {
	iw := v.Width + 2
	n := labelW
	if row != 0 || n+2 > iw {
		return false
	}
	start := iw - n // box column of the label's first cell (column 0 is the corner)
	return col >= start && col < start+n
}

// HoverView is a laid-out hover popup.
type HoverView struct {
	lines  []hoverLine
	Width  int // content width
	Height int // visible rows
}

// MaxScroll is the largest valid scroll offset.
func (v HoverView) MaxScroll() int { return max(0, len(v.lines)-v.Height) }

// NewHoverView lays text out inside a box of at most boxW x boxH cells
// (borders and padding included).
func NewHoverView(text string, boxW, boxH int) HoverView {
	cw := max(boxW-4, 1)
	lines := hoverLines(text, cw)
	w := 0
	for _, l := range lines {
		w = max(w, cellsWidth(l.cells))
	}
	return HoverView{lines: lines, Width: max(w, 1), Height: max(boxH-2, 1)}
}

// Overlay is the popup as a screen.Overlay: the rows in view when scrolled by
// scroll (the rest stays in core), with View telling where they are among all
// of them. The caller says which pane it hangs on and from where.
func (v HoverView) Overlay(scroll int) screen.Overlay {
	scroll = Clamp(scroll, 0, v.MaxScroll())
	end := min(scroll+v.Height, len(v.lines))
	ov := screen.Overlay{
		Kind:      screen.OverlayHover,
		View:      &screen.Viewport{Top: scroll, Rows: v.Height, Cols: v.Width, Total: len(v.lines)},
		Hint:      hoverHintCopyOnly(),
		CopyLabel: HoverCopyLabel(),
	}
	if v.MaxScroll() > 0 {
		ov.Hint = HoverHint()
	}
	for i, l := range v.lines[scroll:end] {
		sl := screen.Line{No: scroll + i, Rule: l.rule}
		if l.code {
			sl.Band = screen.StyleHoverCodeBg
		}
		for j := 0; j < len(l.cells); {
			k := j
			for k < len(l.cells) && l.cells[k].St == l.cells[j].St {
				k++
			}
			runes := make([]rune, 0, k-j)
			for _, c := range l.cells[j:k] {
				runes = append(runes, c.R)
			}
			sl.Spans = append(sl.Spans, screen.Span{Text: string(runes), Style: l.cells[j].St})
			j = k
		}
		ov.Lines = append(ov.Lines, sl)
	}
	return ov
}

// HoverPt is a cell of the text in a hover popup: Row counts the laid-out
// lines from the first one (not from the top of the view, so a scroll does
// not move it), Col the cells from the left of the text.
type HoverPt struct{ Row, Col int }

func (p HoverPt) less(q HoverPt) bool {
	return p.Row < q.Row || (p.Row == q.Row && p.Col < q.Col)
}

// PointAt is the cell of the text under the box cell (col, row), counted from
// the box's top-left corner, when the view is scrolled by scroll. A point on
// the border, the padding or past the text is brought to the nearest cell of
// the text in view, so a drag past the edge of the box stops at the edge.
func (v HoverView) PointAt(col, row, scroll int) HoverPt {
	scroll = Clamp(scroll, 0, v.MaxScroll())
	r := Clamp(row-1, 0, v.Height-1)
	return HoverPt{Row: min(scroll+r, max(len(v.lines)-1, 0)), Col: Clamp(col-2, 0, v.Width-1)}
}

// SelCols is the columns [s0, s1) of line row that the selection from a to b
// (either order) covers; s0 == s1 when it covers none of it.
func (v HoverView) SelCols(row int, a, b HoverPt) (s0, s1 int) {
	if b.less(a) {
		a, b = b, a
	}
	if row < a.Row || row > b.Row {
		return 0, 0
	}
	s0, s1 = 0, v.Width
	if row == a.Row {
		s0 = a.Col
	}
	if row == b.Row {
		s1 = b.Col + 1
	}
	return s0, s1
}

// SelText is the text the selection from a to b (either order) covers, one
// line of the popup per line; a rule gives an empty line.
func (v HoverView) SelText(a, b HoverPt) string {
	if b.less(a) {
		a, b = b, a
	}
	var out []string
	for row := a.Row; row <= b.Row && row < len(v.lines); row++ {
		l := v.lines[row]
		if l.rule {
			out = append(out, "")
			continue
		}
		s0, s1 := v.SelCols(row, a, b)
		var sb []rune
		for i, in := range SelectedCells(l.cells, s0, s1) {
			if in {
				sb = append(sb, l.cells[i].R)
			}
		}
		out = append(out, string(sb))
	}
	return strings.Join(out, "\n")
}

// SelectedCells says for each cell of a line whether the columns [s0, s1)
// cover it. A character of width 0 (a combining mark) goes with the character
// before it. The drawing and the copy both use this, so they agree.
func SelectedCells(cs []HoverCell, s0, s1 int) []bool {
	out := make([]bool, len(cs))
	x := 0
	prev := false
	for i, c := range cs {
		w := ansi.StringWidth(string(c.R))
		if w == 0 {
			out[i] = prev
			continue
		}
		prev = x+w > s0 && x < s1
		out[i] = prev
		x += w
	}
	return out
}
