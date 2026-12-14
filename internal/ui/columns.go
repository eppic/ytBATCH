package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Menu screens (action menu, Preferences) show their rows in two columns,
// each made of one or more groups with a small heading.

// menuCol is a group of a column: a small heading and the items.
type menuCol struct {
	heading string
	items   []menuItem
	dense   bool // Preferences: smaller text, rows without gaps
}

// menuItem is a row, a hint line below the row before it, or extra space.
type menuItem struct {
	p     *press
	st    rowStyle
	hint  string
	space unit.Dp
}

// groupGap is the space between the groups of a column.
const groupGap unit.Dp = 18

// rowStyle returns the item's row style as the group draws it.
func (c menuCol) rowStyle(st rowStyle) rowStyle {
	st.fill = true
	if c.dense {
		st.text, st.padY, st.minH = 13, 4, 31
	}
	return st
}

// columnWidth is the width the groups need so no row is cut. Hint lines
// wrap and do not count.
func (u *UI) columnWidth(gtx layout.Context, groups []menuCol) int {
	w := 0
	for _, g := range groups {
		for _, it := range g.items {
			if it.p != nil {
				w = max(w, u.rowWidth(gtx, g.rowStyle(it.st))-gtx.Dp(rowPadX))
			}
		}
	}
	return w
}

// columns lays out two columns side by side as two halves, as in the
// design. In narrow windows a column that needs more than half the width
// gets it, and the gap shrinks; if they still do not fit, they go one below
// the other, and stacked reports that. Text sizes are rounded to whole
// pixels, so at small zoom levels text is a bit wider than the zoom.
func (u *UI) columns(gtx layout.Context, left, right []menuCol) (d layout.Dimensions, stacked bool) {
	width := gtx.Constraints.Max.X
	lw, rw := u.columnWidth(gtx, left), u.columnWidth(gtx, right)
	// The smallest gap lets the hover backgrounds touch; the text keeps the
	// row padding apart.
	var gap int
	for _, g := range []unit.Dp{32, 16, rowPadX} {
		if gap = gtx.Dp(g); lw+gap+rw <= width {
			break
		}
	}
	if lw+gap+rw > width {
		return u.menuGroups(gtx, append(append([]menuCol{}, left...), right...)), true
	}
	half := (width - gap) / 2
	leftW := max(lw, min(half, width-gap-rw))
	rightX := leftW + gap

	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(leftW, gtx.Constraints.Max.Y)}
	ld := u.menuGroups(cgtx, left)
	cgtx.Constraints.Max.X = width - rightX
	off := op.Offset(image.Pt(rightX, 0)).Push(gtx.Ops)
	rd := u.menuGroups(cgtx, right)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(width, max(ld.Size.Y, rd.Size.Y))}, false
}

// menuGroups draws groups one below the other.
func (u *UI) menuGroups(gtx layout.Context, groups []menuCol) layout.Dimensions {
	var st vstack
	for i, g := range groups {
		if i > 0 {
			gap := groupGap
			if !g.dense {
				gap = 24
			}
			st.y += gtx.Dp(gap)
		}
		y := st.y
		before := u.focusRow
		u.focusRow.set = false
		st.add(gtx, func(gtx layout.Context) layout.Dimensions { return u.menuColumn(gtx, g) })
		if u.focusRow.set {
			u.focusRow = u.focusRow.moved(y)
		} else {
			u.focusRow = before
		}
	}
	return st.dims()
}

// menuColumn draws a group. Rows are outdented and fill the column, so the
// hover background spans it and values sit on the right. It notes where
// the focused row is (UI.focusRow), so the screen can scroll to it.
func (u *UI) menuColumn(gtx layout.Context, col menuCol) layout.Dimensions {
	headGap, rowGap := unit.Dp(6), unit.Dp(2)
	if col.dense {
		headGap, rowGap = 4, 0
	}
	var st vstack
	st.add(gtx, func(gtx layout.Context) layout.Dimensions {
		return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted, Tracking: 1}, col.heading)
	})
	st.y += gtx.Dp(headGap)
	var last rowStyle
	for i, it := range col.items {
		switch {
		case it.space > 0:
			st.y += gtx.Dp(it.space)
		case it.hint != "":
			st.add(gtx, u.rowHint(last, it.hint))
		default:
			if i > 0 {
				st.y += gtx.Dp(rowGap)
			}
			rs := col.rowStyle(it.st)
			last = rs
			y0 := st.y
			st.add(gtx, func(gtx layout.Context) layout.Dimensions {
				return u.rowOutdent(gtx, it.p, rs)
			})
			if gtx.Focused(it.p) {
				u.focusRow = rowSpan{y0: y0, y1: st.y, set: true}
			}
		}
	}
	return st.dims()
}

// vstack lays out widgets top to bottom and knows where each one went.
type vstack struct {
	y, w int
}

func (s *vstack) add(gtx layout.Context, w layout.Widget) {
	gtx.Constraints.Min = image.Point{}
	off := op.Offset(image.Pt(0, s.y)).Push(gtx.Ops)
	d := w(gtx)
	off.Pop()
	s.y += d.Size.Y
	s.w = max(s.w, d.Size.X)
}

func (s *vstack) dims() layout.Dimensions {
	return layout.Dimensions{Size: image.Pt(s.w, s.y)}
}

// rowHint is a small gray text below the row st, lined up with its label.
// It wraps when the column is narrow.
func (u *UI) rowHint(st rowStyle, s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		m := op.Record(gtx.Ops)
		cd := drawKeycap(gtx, u.shaper, capNormal, st.keys[0], false)
		m.Stop()
		x := cd.Size.X + gtx.Dp(10)
		gtx.Constraints.Max.X = max(gtx.Constraints.Max.X-x, 0)
		off := op.Offset(image.Pt(x, gtx.Dp(2))).Push(gtx.Ops)
		d := paragraph(gtx, u.shaper, textStyle{Size: 11, Color: colMuted}, s)
		off.Pop()
		return layout.Dimensions{Size: image.Pt(x+d.Size.X, d.Size.Y+gtx.Dp(4))}
	}
}

// columnsGrid is the arrow-key order of two columns: side by side, or one
// below the other when stacked, then the elements of tail, each on its own
// line. Where one column is longer, the other has navSkip, so ↑ and ↓
// stay in their column.
func columnsGrid(stacked bool, left, right []*press, tail ...event.Tag) navGrid {
	var g navGrid
	if stacked {
		for _, p := range append(append([]*press{}, left...), right...) {
			g = append(g, []event.Tag{p})
		}
	} else {
		for i := range max(len(left), len(right)) {
			line := []event.Tag{navSkip, navSkip}
			if i < len(left) {
				line[0] = left[i]
			}
			if i < len(right) {
				line[1] = right[i]
			}
			g = append(g, line)
		}
	}
	for _, t := range tail {
		g = append(g, []event.Tag{t})
	}
	return g
}

// toggleRow is a row with a TRUE / FALSE value.
func toggleRow(k, name string, on bool) rowStyle {
	v := "FALSE"
	if on {
		v = "TRUE"
	}
	return rowStyle{keys: []string{k}, label: name, value: v, valueOn: on}
}
