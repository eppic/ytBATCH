package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// flow lays out items side by side and wraps them onto the next line when
// the width runs out, like CSS flex-wrap. Items on a line are centered
// vertically.
func flow(gtx layout.Context, hgap, vgap unit.Dp, items ...layout.Widget) layout.Dimensions {
	type placed struct {
		call op.CallOp
		size image.Point
	}
	maxW := gtx.Constraints.Max.X
	hg, vg := gtx.Dp(hgap), gtx.Dp(vgap)
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}

	var line []placed
	lineW, lineH, y, width := 0, 0, 0, 0
	flush := func() {
		x := 0
		for _, p := range line {
			off := op.Offset(image.Pt(x, y+(lineH-p.size.Y)/2)).Push(gtx.Ops)
			p.call.Add(gtx.Ops)
			off.Pop()
			x += p.size.X + hg
		}
		width = max(width, lineW)
		y += lineH
		line, lineW, lineH = line[:0], 0, 0
	}
	for _, w := range items {
		m := op.Record(gtx.Ops)
		d := w(cgtx)
		call := m.Stop()
		if len(line) > 0 && lineW+hg+d.Size.X > maxW {
			flush()
			y += vg
		}
		if len(line) > 0 {
			lineW += hg
		}
		line = append(line, placed{call, d.Size})
		lineW += d.Size.X
		lineH = max(lineH, d.Size.Y)
	}
	if len(line) > 0 {
		flush()
	}
	return layout.Dimensions{Size: gtx.Constraints.Constrain(image.Pt(width, y))}
}

// section is a part of a screen. tags are its elements that take the
// keyboard focus: when one of them gets it, the screen scrolls the section
// into view.
type section struct {
	w    layout.Widget
	tags []event.Tag
	gap  unit.Dp // space above it; 0 means the screen's gap

	// reveal brings the section's focused row (see focusRow), or the whole
	// section, into view now, e.g. for a row picked without the focus.
	reveal bool
}

// stackSections lays out secs top to bottom with cgtx, starting at (x, y)
// px, and returns the y below the last one. last remembers the focused
// element, so the screen only scrolls when the focus moves: to the focused
// row if the section reports where it is (see focusRow), otherwise to the
// whole section.
func (u *UI) stackSections(gtx, cgtx layout.Context, s *scroller, last *event.Tag, x, y int, gap unit.Dp, secs []section) int {
	for i, sec := range secs {
		if i > 0 {
			g := sec.gap
			if g == 0 {
				g = gap
			}
			y += gtx.Dp(g)
		}
		u.focusRow.set = false
		m := op.Record(gtx.Ops)
		d := sec.w(cgtx)
		call := m.Stop()
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		if sec.reveal {
			if r := u.focusRow; r.set {
				s.show(y+r.y0, y+r.y1)
			} else {
				s.show(y, y+d.Size.Y)
			}
		}
		for _, t := range sec.tags {
			if gtx.Focused(t) && t != *last {
				*last = t
				if r := u.focusRow; r.set {
					s.show(y+r.y0, y+r.y1)
				} else {
					s.show(y, y+d.Size.Y)
				}
			}
		}
		y += d.Size.Y
	}
	return y
}

// rowSpan is where the focused row of a section is, from its top.
type rowSpan struct {
	y0, y1 int
	set    bool
}

// moved is the span dy further down.
func (r rowSpan) moved(dy int) rowSpan {
	r.y0 += dy
	r.y1 += dy
	return r
}
