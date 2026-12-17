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
	scrMenu        // a simple menu screen (menu.go): format menus, messages, …
	scrPrompt      // a text prompt (prompt.go): custom options, output path
	scrSetup       // install or uninstall progress (setup.go)
	scrPlaceholder // any other screen of a later step, see showStub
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
	case scrRemember:
		return "Remember Window and Zoom"
	}
	return "Enter Link"
}

// showStub shows a placeholder for a screen of a later step.
func (u *UI) showStub(title, note string) {
	u.show(scrPlaceholder)
	u.stub.title, u.stub.note = title, note
}

// screenTitle is the current screen's name.
func (u *UI) screenTitle() string {
	switch u.cur {
	case scrPlaceholder:
		return u.stub.title
	case scrMenu:
		return u.menu.title
	case scrPrompt:
		return u.prompt.title
	case scrSetup:
		if u.setup.uninstall {
			return "Uninstall ytBATCH"
		}
		return "Install ytBATCH"
	}
	return u.cur.title()
}

// show switches to screen s.
func (u *UI) show(s screenID) {
	prev := u.cur
	u.cur = s
	u.shown++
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
	case scrMenu:
		u.menu.enter = true
	case scrPrompt:
		u.prompt.enter = true
	case scrSetup:
	default:
		u.stub.enter = true
		u.stub.from = prev
	}
}

// update handles the current screen's input. A screen can switch to
// another one; that one then handles its input in the same frame.
func (u *UI) update(gtx layout.Context) {
	u.tickBanner(gtx.Now)
	for range 3 {
		s, n := u.cur, u.shown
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
		case scrMenu:
			u.updateMenu(gtx)
		case scrPrompt:
			u.updatePrompt(gtx)
		case scrSetup:
			u.updateSetup(gtx)
		default:
			u.updateStub(gtx)
		}
		// A new screen, or the same kind with new content (one menu
		// screen opening the next), reads its keys in this frame too, so
		// they are routed from the next event on.
		if u.cur == s && u.shown == n {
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
	case scrMenu:
		return u.menu.backPress()
	case scrPrompt:
		return &u.prompt.goBack
	case scrSetup:
		return nil
	}
	return &u.stub.back
}

// focusGrid is the current screen's arrow-key grid and where the focus
// rests when no row has it.
func (u *UI) focusGrid() (navGrid, event.Tag) {
	switch u.cur {
	case scrHome:
		return u.homeGrid(), &u.home.field.editor
	case scrAction:
		return u.action.grid(), nil
	case scrPreferences:
		return u.prefs.grid(), nil
	case scrRemember:
		return u.remember.grid(), nil
	case scrListAll:
		return nil, &u.listAll.field
	case scrDownloadAudio, scrDownloadVideo, scrSetup:
		return nil, nil
	case scrMenu:
		return u.menu.grid(), nil
	case scrPrompt:
		return u.prompt.grid(), &u.prompt.field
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
	case scrMenu:
		return u.layoutMenu(gtx)
	case scrPrompt:
		return u.layoutPrompt(gtx)
	case scrSetup:
		return u.layoutSetup(gtx)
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
			return paragraph(gtx, u.shaper, textStyle{Size: 13, Color: colMuted}, s.note)
		}},
	}, nil, &s.back)
}

// screenHeading is the name of a screen at its top, e.g. "Preferences".
func (u *UI) screenHeading(name string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return label(gtx, u.shaper, textStyle{Size: 18, Weight: font.SemiBold, Color: colHeading}, name)
	}
}
