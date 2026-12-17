package ui

import (
	"image"
	"image/color"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

var colRowHot = rgb(0x141414)

// dimOpacity is how unavailable options are drawn, e.g. while the link
// field is empty.
const dimOpacity = 0.35

// valueWidest is the widest common value; values take at least its width.
const valueWidest = "FALSE"

// keyEnter is the key name that draws the Enter cap in the keyboard
// layout's shape.
const keyEnter = "⏎"

// rowStyle describes a menu row: key caps, label and an optional value,
// e.g. "[A] Audio (mp3)" or "[Alt]+[A] Audio  mp3" or "[F] Change Format... FALSE".
type rowStyle struct {
	keys     []string // caps joined with "+", e.g. {"Alt", "A"}; keyEnter for Enter
	label    string
	detail   string  // gray text after the label
	value    string  // right-aligned value, e.g. "TRUE"
	valueOn  bool    // value in white instead of gray
	labelMin unit.Dp // minimum label width, to line up details
	fill     bool    // use the full width (needed for right-aligned values)
	dimmed   bool    // drawn at 35 %, e.g. while the link field is empty
	text     unit.Sp // 14 by default
	padY     unit.Dp // 6 by default
	minH     unit.Dp // minimum height, 0 = none
}

// row draws a menu row and registers it for mouse and keyboard focus.
func (u *UI) row(gtx layout.Context, p *press, st rowStyle) layout.Dimensions {
	if st.text == 0 {
		st.text = 14
	}
	if st.padY == 0 {
		st.padY = 6
	}
	hot := p.hot(gtx, &u.kb) && !st.dimmed
	down := p.down(&u.kb)

	textCol := colText
	if hot {
		textCol = u.accent
	}

	// Lay out the content first to know the row's size.
	m := op.Record(gtx.Ops)
	cgtx := gtx
	padX := gtx.Dp(rowPadX)
	cgtx.Constraints.Min = image.Point{}
	cgtx.Constraints.Max.X = max(gtx.Constraints.Max.X-2*padX, 0)
	content := layout.Flex{Alignment: layout.Middle, Spacing: layout.SpaceBetween}
	var children []layout.FlexChild
	children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
		return u.rowLead(gtx, st, textCol, down)
	}))
	if st.value != "" {
		vc := colMuted
		if st.valueOn {
			vc = colHeading
		}
		children = append(children,
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				// Values are at least as wide as FALSE, so a row does not
				// move when it switches between TRUE and FALSE.
				ts := textStyle{Size: st.text, Color: vc}
				m := op.Record(gtx.Ops)
				w := label(gtx, u.shaper, ts, valueWidest).Size.X
				m.Stop()
				d := label(gtx, u.shaper, ts, st.value)
				d.Size.X = max(d.Size.X, w)
				return d
			}))
	}
	if st.fill {
		cgtx.Constraints.Min.X = cgtx.Constraints.Max.X
	}
	cdims := content.Layout(cgtx, children...)
	call := m.Stop()

	padY := gtx.Dp(st.padY)
	size := image.Pt(cdims.Size.X+2*padX, max(cdims.Size.Y+2*padY, gtx.Dp(st.minH)))

	var opacity paint.OpacityStack
	if st.dimmed {
		opacity = paint.PushOpacity(gtx.Ops, dimOpacity)
	}
	if hot {
		paint.FillShape(gtx.Ops, colRowHot, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(4)).Op(gtx.Ops))
	}
	off := op.Offset(image.Pt(padX, (size.Y-cdims.Size.Y)/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	if st.dimmed {
		opacity.Pop()
	} else {
		p.add(gtx, size)
	}
	return layout.Dimensions{Size: size}
}

// rowLead draws the caps, the label and the detail.
func (u *UI) rowLead(gtx layout.Context, st rowStyle, textCol color.NRGBA, down bool) layout.Dimensions {
	var children []layout.FlexChild
	for i, k := range st.keys {
		if i > 0 {
			children = append(children,
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return label(gtx, u.shaper, textStyle{Size: 12, Color: colMuted}, "+")
				}),
				layout.Rigid(layout.Spacer{Width: 10}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if k == keyEnter {
				return drawEnterCap(gtx, u.shaper, capNormal, u.isoEnter, down)
			}
			return drawKeycap(gtx, u.shaper, capNormal, k, down)
		}))
	}
	gap := unit.Dp(10)
	if len(st.keys) == 1 && st.keys[0] == keyEnter {
		gap = 12
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Width: gap}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			d := label(gtx, u.shaper, textStyle{Size: st.text, Color: textCol}, st.label)
			if w := gtx.Dp(st.labelMin); d.Size.X < w {
				d.Size.X = w
			}
			return d
		}))
	if st.detail != "" {
		children = append(children,
			layout.Rigid(layout.Spacer{Width: 10}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return label(gtx, u.shaper, textStyle{Size: st.text, Color: colMuted}, st.detail)
			}))
	}
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
}

// rowPadX is the row's inner padding left and right. Rows are moved left by
// it (CSS margin-left: -10px), so their text lines up with the text above
// and only the hover background reaches into the margin.
const rowPadX unit.Dp = 10

// outdent lays out w moved left by rowPadX, with that much more room.
func outdent(gtx layout.Context, w layout.Widget) layout.Dimensions {
	pad := gtx.Dp(rowPadX)
	gtx.Constraints.Max.X += pad
	off := op.Offset(image.Pt(-pad, 0)).Push(gtx.Ops)
	d := w(gtx)
	off.Pop()
	d.Size.X = max(d.Size.X-pad, 0)
	return d
}

// rowOutdent draws an outdented row.
func (u *UI) rowOutdent(gtx layout.Context, p *press, st rowStyle) layout.Dimensions {
	return outdent(gtx, func(gtx layout.Context) layout.Dimensions {
		return u.row(gtx, p, st)
	})
}

// rowWidth is the width row st needs, without filling the space it gets.
func (u *UI) rowWidth(gtx layout.Context, st rowStyle) int {
	st.fill = false
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<20, 1<<20)}
	m := op.Record(gtx.Ops)
	d := u.row(gtx, new(press), st)
	m.Stop()
	return d.Size.X
}
