package ui

import (
	"math"

	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// zoomLevels are the steps of Ctrl+Plus and Ctrl+Minus, as in web browsers.
var zoomLevels = [...]float32{0.5, 0.67, 0.75, 0.8, 0.9, 1, 1.1, 1.25, 1.5, 1.75, 2}

const zoomDefault = 5 // 100 %

// wheelStep is how much Ctrl+wheel scrolls per zoom step: one notch of a
// mouse wheel on Windows. Touchpads send smaller amounts that add up.
const wheelStep = 100

// zoom scales the content below the title bar: Ctrl+Plus, Ctrl+Minus,
// Ctrl+0 and Ctrl+wheel. The title bar stays as it is, like the window
// frame of other programs.
type zoom struct {
	level int     // 0 = 100 %, negative is smaller
	wheel float32 // Ctrl+wheel distance not used yet
}

func (z *zoom) factor() float32 {
	return zoomLevels[zoomDefault+z.level]
}

// step zooms in (n > 0) or out (n < 0) and stops at the smallest and the
// largest level.
func (z *zoom) step(n int) {
	z.level = min(max(z.level+n, -zoomDefault), len(zoomLevels)-1-zoomDefault)
}

// scrolled adds a Ctrl+wheel distance; up zooms in. It reports whether the
// zoom changed.
func (z *zoom) scrolled(dy float32) bool {
	if math.Signbit(float64(dy)) != math.Signbit(float64(z.wheel)) {
		z.wheel = 0 // the direction changed
	}
	z.wheel += dy
	if z.wheel > -wheelStep && z.wheel < wheelStep {
		return false
	}
	old := z.level
	if z.wheel < 0 {
		z.step(1)
	} else {
		z.step(-1)
	}
	z.wheel = 0
	return z.level != old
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
