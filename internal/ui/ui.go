// Package ui draws the ytBATCH window.
package ui

import (
	"image/color"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"

	"github.com/eppic/ytBATCH/internal/version"
)

// UI is the content of the ytBATCH window. It does not depend on
// app.Window, so it can also be drawn headless (see cmd/uisnap).
type UI struct {
	shaper    *text.Shaper
	perform   func(system.Action)
	wake      func() // asks for a new frame from another goroutine; nil headless
	maximized bool
	accent    color.NRGBA // hover and focus color, readable on black
	isoEnter  bool        // draw the Enter cap in the ISO shape
	kb        keyboard
	focused   bool // the window has the focus
	zoom      zoom
	st        store // settings

	mouseTag   bool      // tag for watching the mouse over the whole window
	mousePos   f32.Point // where the mouse was last seen
	mouseKnown bool      // mousePos is set
	mouseMoved bool      // the mouse moved in this frame
	focusRow   rowSpan   // the focused row of the section being laid out

	title titleBar
	logo  *logo

	cur      screenID
	shown    int // counts screen switches
	home     home
	action   action
	prefs    prefs
	remember remember
	listAll  listAll
	download download
	menu     menuScreen
	prompt   promptScreen
	setup    setup
	stub     stub
	banner   banner // the update banner on Home, and the update check
}

// New returns the UI. perform carries out window actions such as
// minimize or close.
func New(perform func(system.Action)) *UI {
	accent, ok := systemAccent()
	if !ok {
		accent = fallbackAccent
	}
	u := &UI{
		shaper:   newShaper(),
		perform:  perform,
		accent:   readableAccent(accent),
		isoEnter: isoKeyboard(),
		logo:     newLogo(),
		st:       newStore(""),
	}
	u.home.field = newLinkField()
	u.show(scrHome)
	return u
}

// SetShaper replaces the text shaper, e.g. once the system fonts are loaded.
func (u *UI) SetShaper(sh *text.Shaper) { u.shaper = sh }

// SetMaximized tells the UI whether the window is maximized.
func (u *UI) SetMaximized(m bool) { u.maximized = m }

// SetFocused tells the UI whether the window has the focus. When it gets
// the focus, Home pastes a link from the clipboard into an empty field.
// When it loses it, a held key is dropped: its release goes elsewhere.
func (u *UI) SetFocused(f bool) {
	if f && !u.focused {
		u.home.autoPaste = true
		// The settings file may have been edited meanwhile.
		if u.st.reload() {
			u.applySettings()
		}
	}
	if !f {
		u.kb.reset()
	}
	u.focused = f
}

// Title is the OS window title for the current screen.
func (u *UI) Title() string { return windowTitle(u.screenTitle()) }

// MinSize is the smallest window size that shows all of Home. It grows
// with the zoom.
func (u *UI) MinSize() (w, h unit.Dp) { return u.zoom.minSize() }

// Layout handles the input and draws one frame. The zoom applies to the
// screen, not to the title bar.
func (u *UI) Layout(gtx layout.Context) layout.Dimensions {
	u.watchMouse(gtx)
	// The window-wide area is the parent of all others, so it sees every
	// mouse move.
	defer clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops).Pop()
	event.Op(gtx.Ops, &u.mouseTag)
	u.zoom.update(gtx)
	u.saveZoom()
	u.update(u.zoom.apply(gtx))
	paint.Fill(gtx.Ops, colBackground)
	name := ""
	if u.cur != scrHome {
		name = u.screenTitle()
	}
	d := layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.title.layout(gtx, u.shaper, name, u.maximized, u.perform)
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return u.layoutScreen(u.zoom.apply(gtx))
		}),
	)
	u.zoom.layoutBox(gtx, u.shaper)
	return d
}

// watchMouse notes whether the mouse really moved (or clicked) since the
// last frame. Until it does after a key or a screen switch, rows under it
// are not highlighted: it may just rest where the new screen put a row.
// Moves to the same place, which systems send at times, do not count.
func (u *UI) watchMouse(gtx layout.Context) {
	u.mouseMoved = false
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &u.mouseTag, Kinds: pointer.Move | pointer.Drag | pointer.Press})
		if !ok {
			break
		}
		pe, ok := e.(pointer.Event)
		if !ok {
			continue
		}
		if pe.Kind == pointer.Press || !u.mouseKnown || pe.Position != u.mousePos {
			u.mouseMoved = true
			u.kb.mouse = true
		}
		u.mousePos, u.mouseKnown = pe.Position, true
	}
}

// windowTitle is the OS window title, shown in the taskbar.
func windowTitle(screen string) string {
	return screen + " - ytBATCH " + version.Version
}
