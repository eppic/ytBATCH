package ui

import (
	"image"
	"strings"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"github.com/eppic/ytBATCH/internal/version"
)

// home is the main menu (3dot0-UI-PLAN.md section 4, 3dot0-PLAN.md 4.1).
type home struct {
	field linkField

	action press // Enter: Action Menu...
	audio  press // Alt+A: download audio with the default format
	video  press // Alt+V: download video with the default format
	list   press // Alt+L: List All...
	prefs  press // P + Enter, Alt+P: Preferences...
	dir    press // D + Enter, Alt+D: Open Download Directory...
	exit   press // X + Enter: exit (not shown)

	enter     bool // just shown: give the field the focus
	autoPaste bool // the window got the focus: paste a link from the clipboard
	invalid   invalidInput
	lastFocus event.Tag
	scroll    scroller
}

func (u *UI) updateHome(gtx layout.Context) {
	h := &u.home
	f := &h.field
	if h.enter {
		h.enter = false
		f.focus(gtx)
	}
	if h.autoPaste {
		h.autoPaste = false
		if !f.hasText() {
			f.requestPaste(gtx, pasteAuto)
		}
	}

	// Enter in the field runs what the text says, as in 2.9.3: P, D and X
	// are commands, anything else goes to the action menu if it is a link.
	// The target's cap sinks while Enter is down.
	for {
		e, ok := gtx.Event(
			key.Filter{Focus: &f.editor, Name: key.NameReturn, Optional: key.ModShift},
			key.Filter{Focus: &f.editor, Name: key.NameEnter, Optional: key.ModShift},
		)
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if !ok {
			continue
		}
		switch ke.State {
		case key.Press:
			if p := h.enterTarget(); p != nil {
				u.kb.press(p, ke.Name, 0, gtx.Now)
			}
		case key.Release:
			u.kb.release(ke.Name)
		}
	}

	navigate(gtx, &u.kb, u.homeGrid(), !gtx.Focused(&f.editor), &f.editor)
	f.update(gtx, &u.kb)

	// Alt+P and Alt+D are hidden extras. Plain letters go into the field.
	bindings := []binding{
		{key: "P", alt: true, p: &h.prefs},
		{key: "D", alt: true, p: &h.dir},
	}
	if f.hasText() {
		bindings = append(bindings,
			binding{key: "A", alt: true, p: &h.audio},
			binding{key: "V", alt: true, p: &h.video},
			binding{key: "L", alt: true, p: &h.list})
	}
	bindings = append(bindings, u.bannerBindings()...)
	// Esc empties the field; on an empty field it exits.
	if u.kb.hotkeys(gtx, bindings) {
		if f.editor.Text() != "" {
			f.editor.SetText("")
			f.focus(gtx)
		} else {
			u.perform(system.ActionClose)
		}
	}

	// The rows below the field need a link. Other text is cleared, as the
	// old console prompt did, and the message says why (Ctrl+Z brings the
	// text back).
	withLink := func(open func(link string)) func() {
		return func() {
			link := cleanLink(f.text())
			if !isLink(link) {
				f.editor.SetText("")
				f.setNotice(h.invalid.message(link), true, gtx.Now)
				f.focus(gtx)
				return
			}
			h.invalid.reset()
			if link != f.editor.Text() {
				f.editor.SetText(link)
			}
			// Back on Home the link is selected, as after a paste, so the
			// next one replaces it (user, 2026-12-14).
			f.editor.SetCaret(f.editor.Len(), 0)
			open(link)
		}
	}
	// DOWNLOAD NOW: the default format, no options.
	now := func(audio bool) func(string) {
		return func(link string) {
			u.downloadOrPick(pendingDownload{link: link, audio: audio, cookies: u.st.s.CookiesByDefault, from: scrHome}, false)
		}
	}
	var run func()
	var ran *press
	for _, a := range []struct {
		p  *press
		do func()
	}{
		{&h.action, withLink(u.openAction)},
		{&h.audio, withLink(now(true))},
		{&h.video, withLink(now(false))},
		{&h.list, withLink(func(link string) {
			u.openListAll(link, linkOptions{cookies: u.st.s.CookiesByDefault})
		})},
		{&h.prefs, func() { u.show(scrPreferences) }},
		{&h.dir, func() { openFolder(u.downloadDir()) }},
		{&h.exit, func() { u.perform(system.ActionClose) }},
	} {
		if a.p.update(gtx, &u.kb) {
			run, ran = a.do, a.p
		}
	}
	u.updateBanner(gtx)
	// Text typed while a row has the focus goes into the field.
	if t := u.kb.typed; t != "" {
		u.kb.typed = ""
		f.editor.SetCaret(f.editor.Len(), f.editor.Len())
		f.editor.Insert(t)
		f.focus(gtx)
	}
	if run != nil {
		if t := h.enterTarget(); t == ran && t != &h.action {
			f.editor.SetText("") // a typed command is used up; a link stays
			h.invalid.reset()
		}
		run()
	}
}

// enterTarget is what Enter in the field runs.
func (h *home) enterTarget() *press {
	switch strings.ToUpper(h.field.text()) {
	case "":
		return nil
	case "P":
		return &h.prefs
	case "D":
		return &h.dir
	case "X":
		return &h.exit
	}
	return &h.action
}

// homeGrid is the arrow-key order: the field, the rows below it,
// Preferences and Open Download Directory side by side, then the update
// banner's buttons. Rows that are dimmed are skipped.
func (u *UI) homeGrid() navGrid {
	h := &u.home
	g := navGrid{{&h.field.editor}}
	if h.field.hasText() {
		g = append(g, []event.Tag{&h.action}, []event.Tag{&h.audio}, []event.Tag{&h.video}, []event.Tag{&h.list})
	}
	g = append(g, []event.Tag{&h.prefs, &h.dir})
	if b := u.bannerGrid(); b != nil {
		g = append(g, b)
	}
	return g
}

// Home layout, top to bottom: header, link block, DOWNLOAD NOW, Preferences
// and Open Download Directory, the key hints, and the update banner across
// the bottom edge when there is news.
func (u *UI) layoutHome(gtx layout.Context) layout.Dimensions {
	h := &u.home
	frame := func(gtx layout.Context) layout.Dimensions {
		return u.screenFrame(gtx, &h.scroll, &h.lastFocus, 4, 20, u.layoutHeader, []section{
			{w: u.homeLink, tags: []event.Tag{&h.field.editor, &h.field.clear, &h.field.paste, &h.action}},
			{w: u.homeDownload, tags: []event.Tag{&h.audio, &h.video, &h.list}},
			{w: u.homeMore, tags: []event.Tag{&h.prefs, &h.dir}},
		}, nil, nil)
	}
	if !u.bannerShown() {
		return frame(gtx)
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Flexed(1, frame),
		layout.Rigid(u.layoutBanner),
	)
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

// homeLink is the LINK/COMMAND: label with the paste notice, the field and
// the Action Menu row.
func (u *UI) homeLink(gtx layout.Context) layout.Dimensions {
	h := &u.home
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(u.homeLinkLabel),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return h.field.layout(gtx, u.shaper, &u.kb)
		}),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.rowOutdent(gtx, &h.action, rowStyle{
				keys:   []string{keyEnter},
				label:  "Action Menu...",
				dimmed: !h.field.hasText(),
			})
		}),
	)
}

func (u *UI) homeLinkLabel(gtx layout.Context) layout.Dimensions {
	f := &u.home.field
	width := gtx.Constraints.Max.X
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}

	m := op.Record(gtx.Ops)
	ld := label(cgtx, u.shaper, textStyle{Size: 13, Color: colSecondary, Tracking: 1}, "LINK/COMMAND:")
	lcall := m.Stop()
	lineH := max(ld.Size.Y, gtx.Dp(20))
	place := func(call op.CallOp, x, y int) {
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
	}
	if !f.noticeShown() {
		place(lcall, 0, (lineH-ld.Size.Y)/2)
		return layout.Dimensions{Size: image.Pt(width, lineH)}
	}

	c, animating := f.noticeColor(gtx.Now)
	if animating {
		gtx.Execute(op.InvalidateCmd{})
	}
	ic := iconCheck
	if f.noticeErr {
		ic = iconCross
	}
	m = op.Record(gtx.Ops)
	nd := layout.Flex{Alignment: layout.Middle}.Layout(cgtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return drawIcon(gtx, ic, 12, 12, 1.6, c)
		}),
		layout.Rigid(layout.Spacer{Width: 6}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 12, Color: c}, f.notice)
		}),
	)
	ncall := m.Stop()

	// The notice sits on the right of the label, or below it if the window
	// is too narrow.
	if ld.Size.X+gtx.Dp(12)+nd.Size.X <= width {
		h := max(lineH, nd.Size.Y)
		place(lcall, 0, (h-ld.Size.Y)/2)
		place(ncall, width-nd.Size.X, (h-nd.Size.Y)/2)
		return layout.Dimensions{Size: image.Pt(width, h)}
	}
	place(lcall, 0, (lineH-ld.Size.Y)/2)
	y := lineH + gtx.Dp(4)
	place(ncall, 0, y)
	return layout.Dimensions{Size: image.Pt(width, y+nd.Size.Y)}
}

// homeDownload is the DOWNLOAD NOW column. It takes the left half; the
// right half is kept for the queue of a later release.
func (u *UI) homeDownload(gtx layout.Context) layout.Dimensions {
	h := &u.home
	dimmed := !h.field.hasText()
	// The left half; the full width if half is too narrow for the rows.
	half := (gtx.Constraints.Max.X - gtx.Dp(32)) / 2
	gtx.Constraints.Max.X = min(max(half, gtx.Dp(240)), gtx.Constraints.Max.X)
	row := func(p *press, k, name, format string) layout.FlexChild {
		return layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.rowOutdent(gtx, p, rowStyle{
				keys: []string{"Alt", k}, label: name, detail: format,
				labelMin: 76, fill: true, dimmed: dimmed,
			})
		})
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if dimmed {
				defer paint.PushOpacity(gtx.Ops, dimOpacity).Pop()
			}
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted, Tracking: 1}, "DOWNLOAD NOW")
		}),
		layout.Rigid(layout.Spacer{Height: 4}.Layout),
		row(&h.audio, "A", "Audio", homeFormat(u.st.s.DefaultAudio)),
		layout.Rigid(layout.Spacer{Height: 2}.Layout),
		row(&h.video, "V", "Video", homeFormat(u.st.s.DefaultVideo)),
		layout.Rigid(layout.Spacer{Height: 2}.Layout),
		row(&h.list, "L", "List All...", ""),
	)
}

// homeMore is Preferences and Open Download Directory, side by side.
func (u *UI) homeMore(gtx layout.Context) layout.Dimensions {
	h := &u.home
	return outdent(gtx, func(gtx layout.Context) layout.Dimensions {
		return flow(gtx, 18, 2,
			func(gtx layout.Context) layout.Dimensions {
				return u.row(gtx, &h.prefs, rowStyle{keys: []string{"P"}, label: "Preferences..."})
			},
			func(gtx layout.Context) layout.Dimensions {
				return u.row(gtx, &h.dir, rowStyle{keys: []string{"D"}, label: "Open Download Directory..."})
			},
		)
	})
}

// menuHints is the line of key hints at the bottom of a screen: move and
// select on the left, the Esc key on the right (user, 2026-12-14). On
// screens with Go Back (back) it is "[Esc] go back", which the mouse
// can click; on Home it is "[Esc] exit", or "[Esc] cancel" while the field
// has text (Esc empties it). If the window is too narrow, the right part
// goes below.
func (u *UI) menuHints(gtx layout.Context, back *press) layout.Dimensions {
	if u.cur == scrSetup {
		return layout.Dimensions{} // no keys while installing
	}
	text := func(s string) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted}, s)
		}
	}
	width := gtx.Constraints.Max.X
	gtx.Constraints.Min = image.Point{}

	m := op.Record(gtx.Ops)
	rd := u.escHint(back)(gtx)
	right := m.Stop()
	gap := gtx.Dp(18)

	lgtx := gtx
	lgtx.Constraints.Max.X = max(width-rd.Size.X-gap, 0)
	m = op.Record(gtx.Ops)
	ld := flow(lgtx, 18, 6,
		u.hint(4, u.smallCap("↑"), u.smallCap("↓"), u.smallCap("←"), u.smallCap("→"), text("move")),
		u.hint(4, u.smallCap("Space"), text("select")),
	)
	left := m.Stop()

	place := func(call op.CallOp, x, y int) {
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
	}
	if ld.Size.X+gap+rd.Size.X <= width && ld.Size.Y <= rd.Size.Y*3/2 {
		h := max(ld.Size.Y, rd.Size.Y)
		place(left, 0, (h-ld.Size.Y)/2)
		place(right, width-rd.Size.X, (h-rd.Size.Y)/2)
		return layout.Dimensions{Size: image.Pt(width, h)}
	}
	// Too narrow: the left part gets the full width, the right one goes below.
	m = op.Record(gtx.Ops)
	ld = flow(gtx, 18, 6,
		u.hint(4, u.smallCap("↑"), u.smallCap("↓"), u.smallCap("←"), u.smallCap("→"), text("move")),
		u.hint(4, u.smallCap("Space"), text("select")),
	)
	left = m.Stop()
	place(left, 0, 0)
	y := ld.Size.Y + gtx.Dp(6)
	place(right, max(width-rd.Size.X, 0), y)
	return layout.Dimensions{Size: image.Pt(width, y+rd.Size.Y)}
}

// escLabel says what Esc does on the current screen.
func (u *UI) escLabel() string {
	switch u.cur {
	case scrMenu:
		if u.menu.esc != "" {
			return u.menu.esc
		}
	case scrPrompt:
		return "cancel" // Esc drops what was typed
	}
	if u.cur == scrListAll && u.listAll.state == listLoading {
		return "cancel" // Esc stops yt-dlp
	}
	if u.cur == scrDownloadAudio || u.cur == scrDownloadVideo {
		if u.download.state == dlRunning {
			return "cancel" // held, see cancelBox
		}
		return "continue" // any key goes back to Home
	}
	if u.cur == scrHome {
		if u.home.field.editor.Text() != "" {
			return "cancel"
		}
		return "exit"
	}
	return "go back"
}

// escHint is the right part of the key hints: "[Esc] go back" (B and
// Backspace go back too, without a hint), clickable, or on Home "[Esc]
// exit" / "[Esc] cancel". The cap sinks while the key is down.
func (u *UI) escHint(back *press) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		c := colMuted
		if back != nil && back.hot(gtx, &u.kb) {
			c = u.accent
		}
		// Only Esc shows, also where B and Backspace go back (user,
		// 2026-12-14). Its cap sinks while any of them is down.
		esc := u.kb.esc || (back != nil && back.down(&u.kb))
		var parts []layout.Widget
		if u.downloading() {
			// Esc cancels a download only when held, like the box says.
			esc = u.kb.holding(&u.download.cancelKey) != nil
			if u.holdTime() > 0 {
				parts = append(parts, func(gtx layout.Context) layout.Dimensions {
					return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted}, "hold")
				})
			}
		}
		parts = append(parts, []layout.Widget{
			func(gtx layout.Context) layout.Dimensions {
				return drawKeycap(gtx, u.shaper, capSmall, "Esc", esc)
			},
			func(gtx layout.Context) layout.Dimensions {
				return label(gtx, u.shaper, textStyle{Size: 11, Color: c}, u.escLabel())
			},
		}...)
		d := u.hint(4, parts...)(gtx)
		if back != nil {
			back.add(gtx, d.Size)
		}
		return d
	}
}

// downloading reports whether a download is running on screen.
func (u *UI) downloading() bool {
	return (u.cur == scrDownloadAudio || u.cur == scrDownloadVideo) && u.download.state == dlRunning
}

// hint lays out parts side by side with gap between them.
func (u *UI) hint(gap unit.Dp, parts ...layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		children := make([]layout.FlexChild, 0, 2*len(parts))
		for i, p := range parts {
			if i > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Width: gap}.Layout))
			}
			children = append(children, layout.Rigid(p))
		}
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
	}
}

func (u *UI) smallCap(name string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		return drawKeycap(gtx, u.shaper, capSmall, name, false)
	}
}

// homeFormat is the gray format after Audio and Video in DOWNLOAD NOW.
// Without a default format the format menu comes first.
func homeFormat(f string) string {
	if f == "none" {
		return ""
	}
	return f
}
