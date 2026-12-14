// Package ui draws the ytBATCH window.
package ui

import (
	"image/color"

	"gioui.org/io/system"
	"gioui.org/layout"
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
	maximized bool
	accent    color.NRGBA // hover and focus color, readable on black
	isoEnter  bool        // draw the Enter cap in the ISO shape
	kb        keyboard
	focused   bool // the window has the focus
	zoom      zoom

	title titleBar
	logo  *logo

	cur    screenID
	home   home
	action action
	stub   stub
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
	}
	if !f {
		u.kb.reset()
	}
	u.focused = f
}

// Title is the OS window title for the current screen.
func (u *UI) Title() string { return windowTitle(u.cur.title()) }

// MinSize is the smallest window size that shows all of Home. It grows
// with the zoom.
func (u *UI) MinSize() (w, h unit.Dp) { return u.zoom.minSize() }

// Layout handles the input and draws one frame. The zoom applies to the
// screen, not to the title bar.
func (u *UI) Layout(gtx layout.Context) layout.Dimensions {
	u.zoom.update(gtx)
	u.update(u.zoom.apply(gtx))
	paint.Fill(gtx.Ops, colBackground)
	name := ""
	if u.cur != scrHome {
		name = u.cur.title()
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

// windowTitle is the OS window title, shown in the taskbar.
func windowTitle(screen string) string {
	return screen + " - ytBATCH " + version.Version
}
