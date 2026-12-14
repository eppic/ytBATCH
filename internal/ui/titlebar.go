package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
)

// titleBar is the window's own title bar: the screen name on the left
// (empty on Home), a drag area and the window buttons on the right.
type titleBar struct {
	minimize, maximize, close widget.Clickable
}

type winButton int

const (
	buttonMinimize winButton = iota
	buttonMaximize
	buttonRestore
	buttonClose
)

func (t *titleBar) layout(gtx layout.Context, sh *text.Shaper, name string, maximized bool, perform func(system.Action)) layout.Dimensions {
	if t.minimize.Clicked(gtx) {
		perform(system.ActionMinimize)
	}
	if t.maximize.Clicked(gtx) {
		if maximized {
			perform(system.ActionUnmaximize)
		} else {
			perform(system.ActionMaximize)
		}
	}
	if t.close.Clicked(gtx) {
		perform(system.ActionClose)
	}

	h := gtx.Dp(titleBarHeight)
	bw := gtx.Dp(winButtonWidth)
	w := gtx.Constraints.Max.X
	dragW := max(w-3*bw, 0)

	// The drag area moves the window. Windows also snaps it and maximizes
	// it on double-click, because the area counts as the caption.
	area := clip.Rect{Max: image.Pt(dragW, h)}.Push(gtx.Ops)
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
	area.Pop()

	if name != "" {
		pad := gtx.Dp(14)
		lgtx := gtx
		lgtx.Constraints = layout.Constraints{Max: image.Pt(max(dragW-pad, 0), h)}
		m := op.Record(gtx.Ops)
		dims := label(lgtx, sh, textStyle{Size: 12, Color: colMuted}, name)
		call := m.Stop()
		off := op.Offset(image.Pt(pad, (h-dims.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
	}

	maxKind := buttonMaximize
	if maximized {
		maxKind = buttonRestore
	}
	buttons := []struct {
		click *widget.Clickable
		kind  winButton
	}{
		{&t.minimize, buttonMinimize},
		{&t.maximize, maxKind},
		{&t.close, buttonClose},
	}
	for i, b := range buttons {
		off := op.Offset(image.Pt(dragW+i*bw, 0)).Push(gtx.Ops)
		bgtx := gtx
		bgtx.Constraints = layout.Exact(image.Pt(bw, h))
		b.click.Layout(bgtx, func(gtx layout.Context) layout.Dimensions {
			return drawWinButton(gtx, b.kind, b.click.Hovered())
		})
		off.Pop()
	}
	return layout.Dimensions{Size: image.Pt(w, h)}
}

func drawWinButton(gtx layout.Context, kind winButton, hovered bool) layout.Dimensions {
	size := gtx.Constraints.Min
	icon := colWinIcon
	if hovered {
		bg := colWinButtonHover
		if kind == buttonClose {
			bg = colCloseHover
		}
		paint.FillShape(gtx.Ops, bg, clip.Rect{Max: size}.Op())
		icon = colWinIconHover
	}

	s := gtx.Dp(winIconSize)
	th := max(gtx.Dp(1), 1)
	o := image.Pt((size.X-s)/2, (size.Y-s)/2)
	defer op.Offset(o).Push(gtx.Ops).Pop()

	switch kind {
	case buttonMinimize:
		fillRect(gtx, icon, image.Rect(0, s/2, s, s/2+th))
	case buttonMaximize:
		strokeBox(gtx, icon, image.Rect(0, 0, s, s), th)
	case buttonRestore:
		// Two overlapping windows: the front one bottom left, the back one
		// top right, of which only the visible edges are drawn.
		d := s / 5
		strokeBox(gtx, icon, image.Rect(0, d, s-d, s), th)
		fillRect(gtx, icon, image.Rect(d, 0, s, th))
		fillRect(gtx, icon, image.Rect(s-th, 0, s, s-d))
		fillRect(gtx, icon, image.Rect(d, 0, d+th, d))
		fillRect(gtx, icon, image.Rect(s-d, s-d-th, s, s-d))
	case buttonClose:
		var p clip.Path
		p.Begin(gtx.Ops)
		p.MoveTo(f32.Pt(0, 0))
		p.LineTo(f32.Pt(float32(s), float32(s)))
		p.MoveTo(f32.Pt(float32(s), 0))
		p.LineTo(f32.Pt(0, float32(s)))
		paint.FillShape(gtx.Ops, icon, clip.Stroke{Path: p.End(), Width: float32(th)}.Op())
	}
	return layout.Dimensions{Size: size}
}

func fillRect(gtx layout.Context, c color.NRGBA, r image.Rectangle) {
	paint.FillShape(gtx.Ops, c, clip.Rect(r).Op())
}

// strokeBox draws the outline of r, th pixels wide, inside r. Drawn as four
// rectangles so the lines stay sharp.
func strokeBox(gtx layout.Context, c color.NRGBA, r image.Rectangle, th int) {
	fillRect(gtx, c, image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+th))
	fillRect(gtx, c, image.Rect(r.Min.X, r.Max.Y-th, r.Max.X, r.Max.Y))
	fillRect(gtx, c, image.Rect(r.Min.X, r.Min.Y, r.Min.X+th, r.Max.Y))
	fillRect(gtx, c, image.Rect(r.Max.X-th, r.Min.Y, r.Max.X, r.Max.Y))
}
