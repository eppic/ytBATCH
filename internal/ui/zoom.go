package ui

import (
	"fmt"
	"image"
	"math"
	"time"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
)

// Colors of the box that shows the zoom level.
var (
	colZoomBox    = rgb(0x1C1C1C)
	colZoomBorder = rgb(0x3A3A3A)
)

// zoomLevels are the steps of Ctrl+Plus and Ctrl+Minus, as in web browsers.
var zoomLevels = [...]float32{0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}

const zoomDefault = 5 // 100 %

// zoomShow is how long the box with the zoom level shows after a change;
// it fades out over the last zoomFade of it.
const (
	zoomShow = 2 * time.Second
	zoomFade = 250 * time.Millisecond
)

// zoom scales the content below the title bar: Ctrl+Plus, Ctrl+Minus and
// Ctrl+0. The title bar stays as it is, like the window frame of other
// programs. After each zoom key a small box at the bottom right shows the
// level.
type zoom struct {
	level   int       // 0 = 100 %, negative is smaller
	shownAt time.Time // the last zoom key; zero = never
}

func (z *zoom) factor() float32 {
	return zoomLevels[zoomDefault+z.level]
}

// step zooms in (n > 0) or out (n < 0) and stops at the smallest and the
// largest level.
func (z *zoom) step(n int) {
	z.level = min(max(z.level+n, -zoomDefault), len(zoomLevels)-1-zoomDefault)
}

// update handles the zoom keys. Ctrl+Plus is also Ctrl+= on US layouts
// (Windows reports the key as "+" anyway) and the keypad keys.
func (z *zoom) update(gtx layout.Context) {
	for {
		e, ok := gtx.Event(
			key.Filter{Name: "+", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "=", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "-", Required: key.ModShortcut, Optional: key.ModShift},
			key.Filter{Name: "0", Required: key.ModShortcut},
		)
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		switch ke.Name {
		case "+", "=":
			z.step(1)
		case "-":
			z.step(-1)
		case "0":
			z.level = 0
		}
		// Also at the smallest or largest level: the box says where it is.
		z.shownAt = gtx.Now
		gtx.Execute(op.InvalidateCmd{})
	}
}

// apply scales gtx for the zoomed content.
func (z *zoom) apply(gtx layout.Context) layout.Context {
	f := z.factor()
	gtx.Metric = unit.Metric{PxPerDp: gtx.Metric.PxPerDp * f, PxPerSp: gtx.Metric.PxPerSp * f}
	return gtx
}

// zoomSlack is part of the minimum height that does not zoom: small zoom
// levels need a little more than their share, because sizes round to
// whole pixels.
const zoomSlack unit.Dp = 10

// minSize is the smallest window that shows all of Home without
// scrolling, at the current zoom. On Windows it never gets larger than the
// screen (see platform_windows.go); then Home scrolls.
func (z *zoom) minSize() (w, h unit.Dp) {
	f := float64(z.factor())
	content := minWinHeight - titleBarHeight - zoomSlack
	return unit.Dp(math.Ceil(float64(minWinWidth) * f)),
		titleBarHeight + unit.Dp(math.Ceil(float64(content)*f)) + zoomSlack
}

// boxAlpha is the opacity of the box: 1 after a zoom key, fading to 0
// (hidden) at the end.
func (z *zoom) boxAlpha(now time.Time) float32 {
	if z.shownAt.IsZero() {
		return 0
	}
	age := now.Sub(z.shownAt)
	switch fade := zoomShow - zoomFade; {
	case age >= zoomShow:
		return 0
	case age >= fade:
		return 1 - float32(age-fade)/float32(zoomFade)
	}
	return 1
}

// layoutBox draws the box with the zoom level at the bottom right of gtx's
// area, for a moment after a zoom key. It does not zoom itself.
func (z *zoom) layoutBox(gtx layout.Context, sh *text.Shaper) {
	alpha := z.boxAlpha(gtx.Now)
	if alpha == 0 {
		return
	}
	if fade := z.shownAt.Add(zoomShow - zoomFade); gtx.Now.Before(fade) {
		gtx.Execute(op.InvalidateCmd{At: fade})
	} else {
		gtx.Execute(op.InvalidateCmd{})
	}
	defer paint.PushOpacity(gtx.Ops, alpha).Pop()

	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: gtx.Constraints.Max}
	m := op.Record(gtx.Ops)
	cd := layout.Flex{Alignment: layout.Baseline}.Layout(cgtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, sh, textStyle{Size: 12, Color: colMuted}, "Zoom")
		}),
		layout.Rigid(layout.Spacer{Width: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, sh, textStyle{Size: 13, Weight: font.SemiBold, Color: colHeading},
				fmt.Sprintf("%d%%", int(math.Round(float64(z.factor())*100))))
		}),
	)
	content := m.Stop()

	padX, padY, margin := gtx.Dp(14), gtx.Dp(8), gtx.Dp(16)
	size := image.Pt(cd.Size.X+2*padX, cd.Size.Y+2*padY)
	pos := gtx.Constraints.Max.Sub(size).Sub(image.Pt(margin, margin))
	defer op.Offset(pos).Push(gtx.Ops).Pop()
	r := gtx.Dp(6)
	paint.FillShape(gtx.Ops, colZoomBorder, clip.UniformRRect(image.Rectangle{Max: size}, r).Op(gtx.Ops))
	in := gtx.Dp(1)
	paint.FillShape(gtx.Ops, colZoomBox, clip.UniformRRect(image.Rect(in, in, size.X-in, size.Y-in), r-in).Op(gtx.Ops))
	off := op.Offset(image.Pt(padX, padY)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	off.Pop()
}
