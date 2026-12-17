package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
)

// Key caps: an old keyboard key seen from above (3dot0-UI-PLAN.md section 2).
// A slightly yellowed face, around it four sloped sides in flat colors
// (light from the top left), a dark outline and a small drop shadow.
var (
	capSideTop    = rgb(0xF6F1DF)
	capSideLeft   = rgb(0xD8CFB2)
	capSideRight  = rgb(0xACA287)
	capSideBottom = rgb(0x847B63)
	capFaceTop    = rgb(0xFFFDF6)
	capFaceBottom = rgb(0xEBE3C9)
	capFaceTopDn  = rgb(0xF1EBD6)
	capFaceBotDn  = rgb(0xE2DAC0)
	capOutline    = rgb(0x15130E)
	capLabel      = rgb(0x2A2618)
)

// capSize holds the measurements of one key cap size, in dp.
type capSize struct {
	top, side, bottom, bottomDown unit.Dp // widths of the sloped sides
	outerRadius, faceRadius       unit.Dp
	faceHeight, faceMinWidth      unit.Dp
	padding                       unit.Dp // left and right of the label
	text                          unit.Sp
	isoWidth, isoHeight           unit.Dp // size of the ISO Enter cap
}

var (
	capNormal = capSize{
		top: 2, side: 4, bottom: 6, bottomDown: 2,
		outerRadius: 5, faceRadius: 3,
		faceHeight: 16, faceMinWidth: 14, padding: 4,
		text:     11,
		isoWidth: 34, isoHeight: 29,
	}
	capSmall = capSize{
		top: 1, side: 3, bottom: 4, bottomDown: 2,
		outerRadius: 4, faceRadius: 2,
		faceHeight: 12, faceMinWidth: 10, padding: 2,
		text:     9,
		isoWidth: 22, isoHeight: 19,
	}
)

// height is the layout height of a cap. It is the same when the cap is
// held down, so nothing around it moves.
func (cs capSize) height() unit.Dp {
	return cs.top + cs.faceHeight + cs.bottom
}

// drawKeycap draws a cap labeled name (e.g. "A", "Alt", "Esc", "↑").
func drawKeycap(gtx layout.Context, sh *text.Shaper, cs capSize, name string, down bool) layout.Dimensions {
	// Measure the label first: the face grows with it.
	lgtx := gtx
	lgtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	ldims := label(lgtx, sh, textStyle{Size: cs.text, Weight: font.Bold, Color: capLabel}, name)
	labelCall := m.Stop()

	px := func(v unit.Dp) float32 { return gtx.Metric.PxPerDp * float32(v) }
	t, s, r := px(cs.top), px(cs.side), px(cs.faceRadius)
	b := px(cs.bottom)
	faceH := px(cs.faceHeight)
	faceW := max(px(cs.faceMinWidth), float32(ldims.Size.X)+2*px(cs.padding))
	W := float32(math.Round(float64(faceW + 2*s)))
	Hfull := float32(gtx.Dp(cs.height()))
	size := image.Pt(int(W), int(Hfull))

	var y float32
	if down {
		y = b - px(cs.bottomDown) // the cap sinks
		b = px(cs.bottomDown)
	}
	H := t + faceH + b
	defer op.Offset(image.Pt(0, int(math.Round(float64(y))))).Push(gtx.Ops).Pop()

	outerR := px(cs.outerRadius)
	if !down {
		drawCapShadow(gtx, W, H, outerR)
	}
	// Outline: 1 px around the cap.
	o := max(px(1), 1)
	fillRRect(gtx, capOutline, fRect(-o, -o, W+o, H+o), outerR+o)

	// The sides, clipped to the cap's rounded outline.
	outer := clip.UniformRRect(image.Rect(0, 0, int(W), int(math.Round(float64(H)))), int(outerR)).Push(gtx.Ops)
	paint.FillShape(gtx.Ops, capSideLeft, clip.Rect(image.Rect(0, 0, int(W/2), int(H)+1)).Op())
	paint.FillShape(gtx.Ops, capSideRight, clip.Rect(image.Rect(int(W/2), 0, int(W), int(H)+1)).Op())
	// Top and bottom sides as trapezoids. Their slanted edges run from the
	// outer corners to the centers of the face's rounded corners, so the
	// corner edges stay visible; anti-aliasing softens them a little.
	fillPolygon(gtx, capSideTop, f32.Pt(0, 0), f32.Pt(W, 0), f32.Pt(W-s-r, t+r), f32.Pt(s+r, t+r))
	fillPolygon(gtx, capSideBottom, f32.Pt(0, H), f32.Pt(W, H), f32.Pt(W-s-r, H-b-r), f32.Pt(s+r, H-b-r))
	outer.Pop()

	// The face, with a soft gradient from the top left.
	face := fRect(s, t, W-s, t+faceH)
	top, bottom := capFaceTop, capFaceBottom
	if down {
		top, bottom = capFaceTopDn, capFaceBotDn
	}
	fillRRectGradient(gtx, face, r, top, bottom, 165)

	// The label, centered on the face.
	lx := face.Min.X + (face.Dx()-float32(ldims.Size.X))/2
	ly := face.Min.Y + (face.Dy()-float32(ldims.Size.Y))/2
	lo := op.Offset(image.Pt(int(math.Round(float64(lx))), int(math.Round(float64(ly))))).Push(gtx.Ops)
	labelCall.Add(gtx.Ops)
	lo.Pop()

	return layout.Dimensions{Size: size}
}

// drawCapShadow imitates the design's shadow (0 3px 2px 1px, 70 % black)
// with two soft layers, since Gio has no blur.
func drawCapShadow(gtx layout.Context, w, h, r float32) {
	px := gtx.Metric.PxPerDp
	for i, a := range []uint8{0x60, 0x50} {
		g := float32(i+1) * px
		fillRRect(gtx, color.NRGBA{A: a}, fRect(-g, 3*px-g+px, w+g, h+3*px+g-px), r+g)
	}
}

// drawEnterCap draws the Enter key: the tall ISO shape (upside-down L with
// ↵) on ISO keyboards, a wide flat "Enter" cap on ANSI keyboards.
func drawEnterCap(gtx layout.Context, sh *text.Shaper, cs capSize, iso, down bool) layout.Dimensions {
	if !iso {
		return drawKeycap(gtx, sh, cs, "Enter", down)
	}
	w, h := gtx.Metric.PxPerDp*float32(cs.isoWidth), gtx.Metric.PxPerDp*float32(cs.isoHeight)
	size := image.Pt(int(math.Round(float64(w))), int(math.Round(float64(h))))
	var dy int
	if down {
		dy = gtx.Dp(2)
	}
	defer op.Offset(image.Pt(0, dy)).Push(gtx.Ops).Pop()
	// The drawing uses the design's 44×38 coordinates.
	sc := w / 44
	defer op.Affine(f32.AffineId().Scale(f32.Pt(0, 0), f32.Pt(sc, h/38))).Push(gtx.Ops).Pop()

	outline := isoOutline(gtx.Ops)
	cl := clip.Outline{Path: outline}.Op().Push(gtx.Ops)
	for _, side := range []struct {
		c   color.NRGBA
		pts []f32.Point
	}{
		{capSideTop, []f32.Point{{X: 0, Y: 0}, {X: 44, Y: 0}, {X: 37, Y: 5}, {X: 7, Y: 5}}},
		{capSideRight, []f32.Point{{X: 44, Y: 0}, {X: 44, Y: 38}, {X: 37, Y: 29}, {X: 37, Y: 5}}},
		{capSideBottom, []f32.Point{{X: 44, Y: 38}, {X: 10, Y: 38}, {X: 16, Y: 29}, {X: 37, Y: 29}}},
		{capSideLeft, []f32.Point{{X: 10, Y: 38}, {X: 10, Y: 19}, {X: 14, Y: 13}, {X: 16, Y: 29}}},
		{capSideBottom, []f32.Point{{X: 10, Y: 19}, {X: 0, Y: 19}, {X: 7, Y: 11}, {X: 14, Y: 13}}},
		{capSideLeft, []f32.Point{{X: 0, Y: 19}, {X: 0, Y: 0}, {X: 7, Y: 5}, {X: 7, Y: 11}}},
	} {
		fillPolygon(gtx, side.c, side.pts...)
	}
	cl.Pop()

	// Face (upside-down L) with the gradient.
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(f32.Pt(7, 3))
	p.LineTo(f32.Pt(37, 3))
	p.QuadTo(f32.Pt(39, 3), f32.Pt(39, 5))
	p.LineTo(f32.Pt(39, 29))
	p.QuadTo(f32.Pt(39, 31), f32.Pt(37, 31))
	p.LineTo(f32.Pt(16, 31))
	p.QuadTo(f32.Pt(14, 31), f32.Pt(14, 29))
	p.LineTo(f32.Pt(14, 15))
	p.QuadTo(f32.Pt(14, 13), f32.Pt(12, 13))
	p.LineTo(f32.Pt(7, 13))
	p.QuadTo(f32.Pt(5, 13), f32.Pt(5, 11))
	p.LineTo(f32.Pt(5, 5))
	p.QuadTo(f32.Pt(5, 3), f32.Pt(7, 3))
	p.Close()
	top, bottom := capFaceTop, capFaceBottom
	if down {
		top, bottom = capFaceTopDn, capFaceBotDn
	}
	fc := clip.Outline{Path: p.End()}.Op().Push(gtx.Ops)
	paint.LinearGradientOp{Stop1: f32.Pt(5, 3), Color1: top, Stop2: f32.Pt(19, 31), Color2: bottom}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	fc.Pop()

	paint.FillShape(gtx.Ops, capOutline, clip.Stroke{Path: isoOutline(gtx.Ops), Width: 1.2}.Op())

	// The ↵ arrow.
	var a clip.Path
	a.Begin(gtx.Ops)
	a.MoveTo(f32.Pt(33, 8))
	a.LineTo(f32.Pt(33, 21))
	a.LineTo(f32.Pt(21, 21))
	a.MoveTo(f32.Pt(24, 18))
	a.LineTo(f32.Pt(21, 21))
	a.LineTo(f32.Pt(24, 24))
	paint.FillShape(gtx.Ops, capLabel, clip.Stroke{Path: a.End(), Width: 1.8}.Op())

	return layout.Dimensions{Size: size}
}

// isoOutline is the outer edge of the ISO Enter cap in 44×38 coordinates.
func isoOutline(ops *op.Ops) clip.PathSpec {
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(4, 1))
	p.LineTo(f32.Pt(40, 1))
	p.QuadTo(f32.Pt(43, 1), f32.Pt(43, 4))
	p.LineTo(f32.Pt(43, 34))
	p.QuadTo(f32.Pt(43, 37), f32.Pt(40, 37))
	p.LineTo(f32.Pt(13, 37))
	p.QuadTo(f32.Pt(10, 37), f32.Pt(10, 34))
	p.LineTo(f32.Pt(10, 19))
	p.LineTo(f32.Pt(4, 19))
	p.QuadTo(f32.Pt(1, 19), f32.Pt(1, 16))
	p.LineTo(f32.Pt(1, 4))
	p.QuadTo(f32.Pt(1, 1), f32.Pt(4, 1))
	p.Close()
	return p.End()
}

// fillPolygon fills the polygon through pts.
func fillPolygon(gtx layout.Context, c color.NRGBA, pts ...f32.Point) {
	var p clip.Path
	p.Begin(gtx.Ops)
	p.MoveTo(pts[0])
	for _, q := range pts[1:] {
		p.LineTo(q)
	}
	p.Close()
	paint.FillShape(gtx.Ops, c, clip.Outline{Path: p.End()}.Op())
}

// fillRRect fills a rounded rectangle with fractional coordinates.
func fillRRect(gtx layout.Context, c color.NRGBA, r frect, radius float32) {
	paint.FillShape(gtx.Ops, c, rrectOp(gtx.Ops, r, radius))
}

// fillRRectGradient fills a rounded rectangle with a linear gradient. angle
// is in CSS degrees (180 = top to bottom).
func fillRRectGradient(gtx layout.Context, r frect, radius float32, from, to color.NRGBA, angle float64) {
	st := rrectOp(gtx.Ops, r, radius).Push(gtx.Ops)
	defer st.Pop()
	// CSS gradient line: through the center, long enough that the corners
	// get exactly the end colors.
	a := angle * math.Pi / 180
	dx, dy := float32(math.Sin(a)), float32(-math.Cos(a))
	half := (float32(math.Abs(float64(r.Dx())*math.Sin(a))) + float32(math.Abs(float64(r.Dy())*math.Cos(a)))) / 2
	c := r.Min.Add(r.Max).Mul(0.5)
	paint.LinearGradientOp{
		Stop1: c.Sub(f32.Pt(dx*half, dy*half)), Color1: from,
		Stop2: c.Add(f32.Pt(dx*half, dy*half)), Color2: to,
	}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
}

func rrectOp(ops *op.Ops, r frect, radius float32) clip.Op {
	return clip.Outline{Path: rrectPath(ops, r, radius)}.Op()
}

// rrectPath is a rounded rectangle with fractional coordinates.
func rrectPath(ops *op.Ops, r frect, rad float32) clip.PathSpec {
	rad = min(rad, r.Dx()/2, r.Dy()/2)
	var p clip.Path
	p.Begin(ops)
	p.MoveTo(f32.Pt(r.Min.X+rad, r.Min.Y))
	p.LineTo(f32.Pt(r.Max.X-rad, r.Min.Y))
	p.QuadTo(f32.Pt(r.Max.X, r.Min.Y), f32.Pt(r.Max.X, r.Min.Y+rad))
	p.LineTo(f32.Pt(r.Max.X, r.Max.Y-rad))
	p.QuadTo(f32.Pt(r.Max.X, r.Max.Y), f32.Pt(r.Max.X-rad, r.Max.Y))
	p.LineTo(f32.Pt(r.Min.X+rad, r.Max.Y))
	p.QuadTo(f32.Pt(r.Min.X, r.Max.Y), f32.Pt(r.Min.X, r.Max.Y-rad))
	p.LineTo(f32.Pt(r.Min.X, r.Min.Y+rad))
	p.QuadTo(f32.Pt(r.Min.X, r.Min.Y), f32.Pt(r.Min.X+rad, r.Min.Y))
	p.Close()
	return p.End()
}

// frect is a rectangle with fractional coordinates.
type frect struct{ Min, Max f32.Point }

func fRect(x0, y0, x1, y1 float32) frect {
	return frect{Min: f32.Pt(x0, y0), Max: f32.Pt(x1, y1)}
}

func (r frect) Dx() float32 { return r.Max.X - r.Min.X }
func (r frect) Dy() float32 { return r.Max.Y - r.Min.Y }
