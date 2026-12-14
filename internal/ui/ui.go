// Package ui draws the ytBATCH window.
package ui

import (
	"image/color"

	"gioui.org/font"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op/paint"
	"gioui.org/text"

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

	title titleBar
	logo  *logo
}

// New returns the UI. perform carries out window actions such as
// minimize or close.
func New(perform func(system.Action)) *UI {
	accent, ok := systemAccent()
	if !ok {
		accent = fallbackAccent
	}
	return &UI{
		shaper:   newShaper(),
		perform:  perform,
		accent:   readableAccent(accent),
		isoEnter: isoKeyboard(),
		logo:     newLogo(),
	}
}

// SetShaper replaces the text shaper, e.g. once the system fonts are loaded.
func (u *UI) SetShaper(sh *text.Shaper) { u.shaper = sh }

// SetMaximized tells the UI whether the window is maximized.
func (u *UI) SetMaximized(m bool) { u.maximized = m }

// Layout draws one frame.
func (u *UI) Layout(gtx layout.Context) layout.Dimensions {
	paint.Fill(gtx.Ops, colBackground)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.title.layout(gtx, u.shaper, "", u.maximized, u.perform)
		}),
		layout.Flexed(1, u.layoutHome),
	)
}

func (u *UI) layoutHome(gtx layout.Context) layout.Dimensions {
	return layout.Inset{Top: 4, Left: contentPaddingX, Right: contentPaddingX, Bottom: 16}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(u.layoutHeader),
			)
		})
}

// layoutHeader draws the logo with the name and the version next to it.
func (u *UI) layoutHeader(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.logo.layout(gtx, logoSizeHome)
		}),
		layout.Rigid(layout.Spacer{Width: 16}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return label(gtx, u.shaper, textStyle{Size: 26, Weight: font.Bold, Color: colHeading, Tracking: -0.5}, "ytBATCH")
				}),
				layout.Rigid(layout.Spacer{Height: 2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return label(gtx, u.shaper, textStyle{Size: 12, Weight: font.Light, Color: colSecondary, Tracking: 0.5}, version.Version)
				}),
			)
		}),
	)
}

// windowTitle is the OS window title, shown in the taskbar.
func windowTitle(screen string) string {
	return screen + " - ytBATCH " + version.Version
}
