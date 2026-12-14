package ui

import (
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// Small line icons from the design, drawn as strokes. Each is given in its
// SVG viewBox units and scaled to the requested size in dp.

// icon is a function that adds an icon's lines to a path; pt converts
// viewBox units to pixels.
type icon func(p *clip.Path, pt func(x, y float32) f32.Point)

// drawIcon strokes ic, defined in a viewBox of vb×vb units, at size×size dp.
// width is the line width in viewBox units.
func drawIcon(gtx layout.Context, ic icon, vb float32, size unit.Dp, width float32, c color.NRGBA) layout.Dimensions {
	px := gtx.Dp(size)
	scale := float32(px) / vb
	pt := func(x, y float32) f32.Point { return f32.Pt(x*scale, y*scale) }
	var p clip.Path
	p.Begin(gtx.Ops)
	ic(&p, pt)
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: width * scale}.Op())
	return layout.Dimensions{Size: image.Pt(px, px)}
}

// iconCheck is the check mark of the paste notice (viewBox 12).
func iconCheck(p *clip.Path, pt func(x, y float32) f32.Point) {
	p.MoveTo(pt(1.5, 6.5))
	p.LineTo(pt(4.5, 9.5))
	p.LineTo(pt(10.5, 2.5))
}

// iconCross is the × of the clear button (viewBox 12).
func iconCross(p *clip.Path, pt func(x, y float32) f32.Point) {
	p.MoveTo(pt(1, 1))
	p.LineTo(pt(11, 11))
	p.MoveTo(pt(11, 1))
	p.LineTo(pt(1, 11))
}

// iconClipboard is the clipboard of the Paste button (viewBox 16).
func iconClipboard(p *clip.Path, pt func(x, y float32) f32.Point) {
	// Board: rect x=3 y=3 w=10 h=12 rx=1.5.
	const x0, y0, x1, y1, r = 3, 3, 13, 15, 1.5
	p.MoveTo(pt(x0+r, y0))
	p.LineTo(pt(x1-r, y0))
	p.QuadTo(pt(x1, y0), pt(x1, y0+r))
	p.LineTo(pt(x1, y1-r))
	p.QuadTo(pt(x1, y1), pt(x1-r, y1))
	p.LineTo(pt(x0+r, y1))
	p.QuadTo(pt(x0, y1), pt(x0, y1-r))
	p.LineTo(pt(x0, y0+r))
	p.QuadTo(pt(x0, y0), pt(x0+r, y0))
	p.Close()
	// Clip on top and two lines of text.
	p.MoveTo(pt(6, 3))
	p.LineTo(pt(6, 2))
	p.LineTo(pt(10, 2))
	p.LineTo(pt(10, 3))
	p.MoveTo(pt(6, 7))
	p.LineTo(pt(10, 7))
	p.MoveTo(pt(6, 10))
	p.LineTo(pt(10, 10))
}
