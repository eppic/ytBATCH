package ui

import (
	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/layout"
)

// screenID names a screen of the app.
type screenID int

const (
	scrHome screenID = iota
	scrAction
	scrListAll
	scrDownloadAudio
	scrDownloadVideo
	scrPreferences
)

// title is the screen's name, as in 2.9.3. It shows in the title bar
// (except on Home) and in the taskbar.
func (s screenID) title() string {
	switch s {
	case scrAction:
		return "Enter Action"
	case scrListAll:
		return "Choose Format"
	case scrDownloadAudio:
		return "Download Audio"
	case scrDownloadVideo:
		return "Download Video"
	case scrPreferences:
		return "Preferences"
	}
	return "Enter Link"
}

// show switches to screen s.
func (u *UI) show(s screenID) {
	u.cur = s
	u.kb = keyboard{}
	switch s {
	case scrHome:
		u.home.enter = true
	default:
		u.stub.enter = true
	}
}

// update handles the current screen's input. A screen can switch to
// another one; that one then handles its input in the same frame.
func (u *UI) update(gtx layout.Context) {
	for range 3 {
		s := u.cur
		switch s {
		case scrHome:
			u.updateHome(gtx)
		default:
			u.updateStub(gtx)
		}
		if u.cur == s {
			return
		}
	}
}

func (u *UI) layoutScreen(gtx layout.Context) layout.Dimensions {
	switch u.cur {
	case scrHome:
		return u.layoutHome(gtx)
	default:
		return u.layoutStub(gtx)
	}
}

// stub stands in for the screens that later steps build.
type stub struct {
	back  press
	enter bool
}

func (u *UI) updateStub(gtx layout.Context) {
	s := &u.stub
	u.home.autoPaste = false
	if s.enter {
		s.enter = false
		gtx.Execute(key.FocusCmd{Tag: nil})
	}
	back := u.kb.hotkeys(gtx, []binding{{key: "B", p: &s.back}})
	navigate(gtx, navGrid{{&s.back}}, true)
	u.kb.typed = ""
	if s.back.update(gtx, &u.kb) || back {
		u.show(scrHome)
	}
}

func (u *UI) layoutStub(gtx layout.Context) layout.Dimensions {
	s := &u.stub
	return layout.Inset{Top: 4, Left: contentPaddingX, Right: contentPaddingX, Bottom: 16}.Layout(gtx,
		func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return label(gtx, u.shaper, textStyle{Size: 18, Weight: font.SemiBold, Color: colHeading}, u.cur.title())
				}),
				layout.Rigid(layout.Spacer{Height: 12}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return label(gtx, u.shaper, textStyle{Size: 13, Color: colMuted}, "This screen is built in a later step.")
				}),
				layout.Rigid(layout.Spacer{Height: 20}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return u.rowOutdent(gtx, &s.back, rowStyle{keys: []string{"B"}, label: "Go Back..."})
				}),
			)
		})
}
