package ui

import (
	"image"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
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

// scroller shows content that can be taller than the window: the mouse
// wheel scrolls it, and reveal brings a part of it into view, e.g. the
// section that just got the keyboard focus.
type scroller struct {
	off    int
	scroll gesture.Scroll
	want   [2]int // content range to bring into view
	reveal bool
}

// show asks to bring the content range [y0, y1) into view.
func (s *scroller) show(y0, y1 int) {
	s.want, s.reveal = [2]int{y0, y1}, true
}

// layout draws the content. It gets at least the full height, so it can
// place things at the bottom, and no limit on its height.
func (s *scroller) layout(gtx layout.Context, w layout.Widget) layout.Dimensions {
	view := gtx.Constraints.Max
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: view, Max: image.Pt(view.X, 1<<24)}
	m := op.Record(gtx.Ops)
	dims := w(cgtx)
	call := m.Stop()

	maxOff := max(dims.Size.Y-view.Y, 0)
	s.off += s.scroll.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Vertical,
		pointer.ScrollRange{}, pointer.ScrollRange{Min: -s.off, Max: maxOff - s.off})
	if s.reveal {
		s.reveal = false
		if s.want[1]-s.off > view.Y {
			s.off = s.want[1] - view.Y
		}
		if s.want[0] < s.off {
			s.off = s.want[0]
		}
	}
	s.off = min(max(s.off, 0), maxOff)

	defer clip.Rect{Max: view}.Push(gtx.Ops).Pop()
	s.scroll.Add(gtx.Ops)
	off := op.Offset(image.Pt(0, -s.off)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: view}
}

// section is a part of a screen. tags are its elements that take the
// keyboard focus: when one of them gets it, the screen scrolls the section
// into view.
type section struct {
	w    layout.Widget
	tags []event.Tag
	gap  unit.Dp // space above it; 0 means the screen's gap
}

// stackSections lays out secs top to bottom with cgtx, starting at (x, y)
// px, and returns the y below the last one. last remembers the focused
// element, so a section is only scrolled into view when the focus moves.
func stackSections(gtx, cgtx layout.Context, s *scroller, last *event.Tag, x, y int, gap unit.Dp, secs []section) int {
	for i, sec := range secs {
		if i > 0 {
			g := sec.gap
			if g == 0 {
				g = gap
			}
			y += gtx.Dp(g)
		}
		m := op.Record(gtx.Ops)
		d := sec.w(cgtx)
		call := m.Stop()
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		for _, t := range sec.tags {
			if gtx.Focused(t) && t != *last {
				*last = t
				s.show(y, y+d.Size.Y)
			}
		}
		y += d.Size.Y
	}
	return y
}
