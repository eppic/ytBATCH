package ui

import (
	"image"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// Every screen has the same frame (user, 2026-12-14): its header (the logo,
// or the screen's name) stays at the top and the key hints stay at the
// bottom. Only the part between them scrolls, with a scroll bar that shows
// while it is used and fades out after.

// Scroll bar sizes and timing.
const (
	barThin     unit.Dp = 4  // the thumb while the bar only shows
	barWide     unit.Dp = 8  // the thumb under the mouse or while dragged
	barHit      unit.Dp = 16 // the strip at the right edge that takes the mouse
	barMargin   unit.Dp = 4  // space between the thumb and the window edge
	barMinThumb unit.Dp = 24
	barShow             = time.Second
	barFade             = 300 * time.Millisecond
)

var colBar = rgb(0x8A8A8A)

// scroller is the scrolling part of a screen: the mouse wheel scrolls it,
// the scroll bar can be dragged, and reveal brings a part of it into view,
// e.g. the section that just got the keyboard focus.
type scroller struct {
	off    int
	scroll gesture.Scroll
	want   [2]int // content range to bring into view
	reveal bool

	// need is the height the whole screen needs without scrolling, from
	// the last frame (for the minimum window size tests).
	need int

	bar      gesture.Drag
	hover    gesture.Hover
	hovered  bool
	dragFrom int     // off when the drag began
	dragY    float32 // pointer y when the drag began
	active   time.Time
}

// show asks to bring the content range [y0, y1) into view.
func (s *scroller) show(y0, y1 int) {
	s.want, s.reveal = [2]int{y0, y1}, true
}

// screenFrame lays out a screen: header at padTop, the sections below it,
// the footer (Go Back), and the key hints at the bottom, gap apart. The
// sections scroll between the header and the footer when they do not fit.
// The footer follows the sections, but never leaves the window: when they
// scroll, it stays above the hints (user, 2026-12-14). footer may be nil.
func (u *UI) screenFrame(gtx layout.Context, s *scroller, last *event.Tag, padTop, gap unit.Dp, header layout.Widget, secs []section, footer *section) layout.Dimensions {
	size := gtx.Constraints.Max
	padX := gtx.Dp(paddingX(gtx))
	pt, pb, g := gtx.Dp(padTop), gtx.Dp(screenPadBottom), gtx.Dp(gap)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(size.X-2*padX, 0), 1<<24)}

	m := op.Record(gtx.Ops)
	hd := header(cgtx)
	headCall := m.Stop()
	m = op.Record(gtx.Ops)
	nd := u.menuHints(cgtx)
	hintsCall := m.Stop()
	m = op.Record(gtx.Ops)
	bodyH := u.stackSections(gtx, cgtx, s, last, padX, 0, gap, secs)
	bodyCall := m.Stop()

	var footCall op.CallOp
	footH, footGap := 0, 0
	if footer != nil {
		m = op.Record(gtx.Ops)
		fd := footer.w(cgtx)
		footCall = m.Stop()
		footH, footGap = fd.Size.Y, g
		if footer.gap != 0 {
			footGap = gtx.Dp(footer.gap)
		}
	}

	top := pt + hd.Size.Y + g
	view := max(size.Y-pb-nd.Size.Y-g-footH-footGap-top, 0)
	s.need = top + bodyH + footGap + footH + g + nd.Size.Y + pb
	footY := top + min(bodyH, view) + footGap
	bar := image.Rect(size.X-gtx.Dp(barHit), top, size.X, top+view)
	s.update(gtx, view, bodyH, bar)
	if u.mouseMoved && bodyH > view {
		s.active = gtx.Now // moving the mouse shows that the screen scrolls
	}

	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	s.scroll.Add(gtx.Ops) // the wheel scrolls anywhere on the screen
	place := func(call op.CallOp, x, y int) {
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
	}
	place(headCall, padX, pt)
	place(hintsCall, padX, size.Y-pb-nd.Size.Y)
	area := clip.Rect{Min: image.Pt(0, top), Max: image.Pt(size.X, top+view)}.Push(gtx.Ops)
	place(bodyCall, 0, top-s.off)
	area.Pop()
	if footer != nil {
		place(footCall, padX, footY)
	}
	s.layoutBar(gtx, bar, bodyH)
	return layout.Dimensions{Size: size}
}

// thumb is the scroll bar's thumb in the track bar for content px of
// content: its top and its height.
func (s *scroller) thumb(gtx layout.Context, bar image.Rectangle, content int) (y, h int) {
	view := bar.Dy()
	if content <= view || view <= 0 {
		return 0, 0
	}
	h = min(max(view*view/content, gtx.Dp(barMinThumb)), view)
	return bar.Min.Y + (view-h)*s.off/(content-view), h
}

// update applies the wheel, the scroll bar and reveal, and keeps the offset
// in range.
func (s *scroller) update(gtx layout.Context, view, content int, bar image.Rectangle) {
	maxOff := max(content-view, 0)
	before := s.off
	s.off += s.scroll.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Vertical,
		pointer.ScrollRange{}, pointer.ScrollRange{Min: -s.off, Max: maxOff - s.off})
	s.hovered = s.hover.Update(gtx.Source)
	for {
		e, ok := s.bar.Update(gtx.Metric, gtx.Source, gesture.Vertical)
		if !ok {
			break
		}
		ty, th := s.thumb(gtx, bar, content)
		track := float32(view - th)
		switch e.Kind {
		case pointer.Press:
			// A press beside the thumb moves the thumb's middle there.
			if y := int(e.Position.Y); (y < ty || y >= ty+th) && track > 0 {
				s.off = int(float32(y-bar.Min.Y-th/2) / track * float32(maxOff))
			}
			s.dragFrom, s.dragY = s.off, e.Position.Y
		case pointer.Drag:
			if track > 0 {
				s.off = s.dragFrom + int((e.Position.Y-s.dragY)/track*float32(maxOff))
			}
		}
		s.off = min(max(s.off, 0), maxOff)
	}
	if s.reveal {
		s.reveal = false
		if s.want[1]-s.off > view {
			s.off = s.want[1] - view
		}
		if s.want[0] < s.off {
			s.off = s.want[0]
		}
	}
	s.off = min(max(s.off, 0), maxOff)
	if s.off != before || s.bar.Dragging() {
		s.active = gtx.Now
	}
}

// layoutBar draws the scroll bar at the right edge of bar, if the content
// does not fit. It shows while the screen scrolls or the mouse is over it,
// and fades out after.
func (s *scroller) layoutBar(gtx layout.Context, bar image.Rectangle, content int) {
	ty, th := s.thumb(gtx, bar, content)
	if th == 0 {
		return
	}
	// The strip takes the mouse even while the bar is hidden.
	r := clip.Rect(bar).Push(gtx.Ops)
	s.hover.Add(gtx.Ops)
	s.bar.Add(gtx.Ops)
	r.Pop()

	wide := s.hovered || s.bar.Dragging()
	alpha := float32(1)
	if !wide {
		since := gtx.Now.Sub(s.active)
		switch {
		case since < barShow:
			gtx.Execute(op.InvalidateCmd{At: s.active.Add(barShow)})
		case since < barShow+barFade:
			alpha = 1 - float32(since-barShow)/float32(barFade)
			gtx.Execute(op.InvalidateCmd{})
		default:
			return
		}
	}
	w := gtx.Dp(barThin)
	if wide {
		w = gtx.Dp(barWide)
	}
	x := bar.Max.X - gtx.Dp(barMargin) - w
	c := colBar
	c.A = uint8(float32(0xB0) * alpha)
	if wide {
		c.A = 0xE0
	}
	thumb := image.Rect(x, ty, x+w, ty+th)
	paint.FillShape(gtx.Ops, c, clip.UniformRRect(thumb, w/2).Op(gtx.Ops))
}
