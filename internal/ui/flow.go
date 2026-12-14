package ui

import (
	"image"
	"math"

	"gioui.org/io/event"
	"gioui.org/io/key"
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
// section that just got the keyboard focus. Ctrl+wheel zooms instead.
type scroller struct {
	off    int
	rest   float32 // wheel distance of less than a pixel
	want   [2]int  // content range to bring into view
	reveal bool
}

// show asks to bring the content range [y0, y1) into view.
func (s *scroller) show(y0, y1 int) {
	s.want, s.reveal = [2]int{y0, y1}, true
}

// layout draws the content. It gets at least the full height, so it can
// place things at the bottom, and no limit on its height.
func (s *scroller) layout(gtx layout.Context, z *zoom, w layout.Widget) layout.Dimensions {
	view := gtx.Constraints.Max
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Min: view, Max: image.Pt(view.X, 1<<24)}
	m := op.Record(gtx.Ops)
	dims := w(cgtx)
	call := m.Stop()

	// The filter takes any distance, so Ctrl+wheel also arrives when there
	// is nothing to scroll.
	for {
		e, ok := gtx.Event(pointer.Filter{Target: s, Kinds: pointer.Scroll,
			ScrollY: pointer.ScrollRange{Min: math.MinInt32, Max: math.MaxInt32}})
		if !ok {
			break
		}
		pe, ok := e.(pointer.Event)
		if !ok || pe.Kind != pointer.Scroll {
			continue
		}
		if pe.Modifiers.Contain(key.ModShortcut) {
			if z.scrolled(pe.Scroll.Y) {
				gtx.Execute(op.InvalidateCmd{})
			}
			continue
		}
		s.rest += pe.Scroll.Y
		n := int(s.rest)
		s.rest -= float32(n)
		s.off += n
	}
	maxOff := max(dims.Size.Y-view.Y, 0)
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
	event.Op(gtx.Ops, s)
	off := op.Offset(image.Pt(0, -s.off)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: view}
}
