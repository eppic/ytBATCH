package ui

import (
	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/unit"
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
	scrRemember    // Preferences → Remember Window and Zoom
	scrAudioFormat // format menus, before a download with Change Format TRUE
	scrVideoFormat
	scrCustomOptions // the custom options prompt of the action menu
	scrPlaceholder   // any other screen of a later step, see showStub
)

// title is the screen's name, as in 2.9.3. It shows in the title bar
// (except on Home) and in the taskbar.
func (s screenID) title() string {
	switch s {
	case scrAction:
		return "Enter Action"
	case scrListAll:
		return "Choose Format"
	case scrDownloadAudio, scrAudioFormat:
		return "Download Audio"
	case scrDownloadVideo, scrVideoFormat:
		return "Download Video"
	case scrCustomOptions:
		return "Add Custom Options"
	case scrPreferences:
		return "Preferences"
	case scrRemember:
		return "Remember Window and Zoom"
	}
	return "Enter Link"
}

// stubNote says what a stub stands in for.
func (s screenID) stubNote() string {
	switch s {
	case scrAudioFormat:
		return "The audio format menu is built in a later step."
	case scrVideoFormat:
		return "The video format menu is built in a later step."
	case scrCustomOptions:
		return "The custom options prompt is built in a later step."
	}
	return "This screen is built in a later step."
}

// showStub shows a placeholder for a screen of a later step.
func (u *UI) showStub(title, note string) {
	u.show(scrPlaceholder)
	u.stub.title, u.stub.note = title, note
}

// screenTitle is the current screen's name.
func (u *UI) screenTitle() string {
	if u.cur == scrPlaceholder {
		return u.stub.title
	}
	return u.cur.title()
}

// show switches to screen s.
func (u *UI) show(s screenID) {
	prev := u.cur
	u.cur = s
	u.kb.reset()
	switch s {
	case scrHome:
		u.home.enter = true
	case scrAction:
		u.action.enter = true
	case scrPreferences:
		u.prefs.enter = true
	case scrRemember:
		u.remember.enter = true
	case scrListAll:
		u.listAll.enter = true
	case scrDownloadAudio, scrDownloadVideo:
		u.download.enter = true
	default:
		u.stub.enter = true
		u.stub.from = prev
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
		case scrAction:
			u.updateAction(gtx)
		case scrPreferences:
			u.updatePrefs(gtx)
		case scrRemember:
			u.updateRemember(gtx)
		case scrListAll:
			u.updateListAll(gtx)
		case scrDownloadAudio, scrDownloadVideo:
			u.updateDownload(gtx)
		default:
			u.updateStub(gtx)
		}
		if u.cur == s {
			break
		}
	}
	if u.mouseMoved {
		g, rest := u.focusGrid()
		if b := u.backPress(); b != nil {
			g = append(g, []event.Tag{b}) // the mouse over "go back" counts too
		}
		mouseTakesOver(gtx, g, rest)
	}
}

// backPress is the current screen's Go Back in the key hints, or nil.
func (u *UI) backPress() *press {
	switch u.cur {
	case scrHome:
		return nil
	case scrAction:
		return &u.action.back
	case scrPreferences:
		return &u.prefs.back
	case scrRemember:
		return &u.remember.back
	case scrListAll:
		return &u.listAll.back
	case scrDownloadAudio, scrDownloadVideo:
		if u.download.state == dlRunning {
			return nil // the cancel button takes the clicks
		}
		return &u.download.back
	}
	return &u.stub.back
}

// focusGrid is the current screen's arrow-key grid and where the focus
// rests when no row has it.
func (u *UI) focusGrid() (navGrid, event.Tag) {
	switch u.cur {
	case scrHome:
		return u.home.grid(u.home.field.hasText()), &u.home.field.editor
	case scrAction:
		return u.action.grid(), nil
	case scrPreferences:
		return u.prefs.grid(), nil
	case scrRemember:
		return u.remember.grid(), nil
	case scrListAll:
		return nil, &u.listAll.field
	case scrDownloadAudio, scrDownloadVideo:
		return nil, nil
	}
	return u.stub.grid(), nil
}

func (u *UI) layoutScreen(gtx layout.Context) layout.Dimensions {
	switch u.cur {
	case scrHome:
		return u.layoutHome(gtx)
	case scrAction:
		return u.layoutAction(gtx)
	case scrPreferences:
		return u.layoutPrefs(gtx)
	case scrRemember:
		return u.layoutRemember(gtx)
	case scrListAll:
		return u.layoutListAll(gtx)
	case scrDownloadAudio, scrDownloadVideo:
		return u.layoutDownload(gtx)
	default:
		return u.layoutStub(gtx)
	}
}

// paddingX is the space left and right of a screen's content. Windows
// keeps the window at its minimum size or larger; some Linux window
// managers (and Wine on them) do not, so narrow windows get less.
func paddingX(gtx layout.Context) unit.Dp {
	if gtx.Constraints.Max.X < gtx.Dp(narrowWidth) {
		return narrowPaddingX
	}
	return contentPaddingX
}

// stub stands in for the screens that later steps build.
type stub struct {
	from   screenID // Go Back returns there
	title  string   // scrPlaceholder only
	note   string
	back   press
	enter  bool
	scroll scroller
}

func (s *stub) grid() navGrid { return nil } // Go Back is in the key hints

func (u *UI) updateStub(gtx layout.Context) {
	s := &u.stub
	u.home.autoPaste = false
	if s.enter {
		s.enter = false
		gtx.Execute(key.FocusCmd{Tag: nil})
	}
	back := u.kb.hotkeys(gtx, []binding{{key: "B", p: &s.back}, {key: key.NameDeleteBackward, p: &s.back}})
	navigate(gtx, &u.kb, s.grid(), true, nil)
	u.kb.typed = ""
	if s.back.update(gtx, &u.kb) || back {
		u.show(s.from)
	}
}

func (u *UI) layoutStub(gtx layout.Context) layout.Dimensions {
	s := &u.stub
	var last event.Tag
	return u.screenFrame(gtx, &s.scroll, &last, 4, 12, u.screenHeading(u.screenTitle()), []section{
		{w: func(gtx layout.Context) layout.Dimensions {
			return paragraph(gtx, u.shaper, textStyle{Size: 13, Color: colMuted}, s.noteFor(u.cur))
		}},
	}, nil, &s.back)
}

// screenHeading is the name of a screen at its top, e.g. "Preferences".
func (u *UI) screenHeading(name string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return label(gtx, u.shaper, textStyle{Size: 18, Weight: font.SemiBold, Color: colHeading}, name)
	}
}

// noteFor says what the stub stands in for.
func (s *stub) noteFor(id screenID) string {
	if id == scrPlaceholder {
		return s.note
	}
	return id.stubNote()
}
