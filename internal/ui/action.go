package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// action is the action menu for one link (ui/design.md section 7,
// screens/inventory.md 4.2): download it, or set options for it first.
type action struct {
	link string

	audio  press // A: download audio
	video  press // V: download video
	list   press // L: List All...
	format press // F: Change Format... (toggle)

	playlist press // P: Playlist (toggle)
	subs     press // S: Subtitles (toggle)
	cookies  press // C: Cookies (toggle)
	custom   press // O: Add Custom Options...

	back press // B: Go Back...

	// Options for this link. Every link starts with them off (Cookies: see openAction).
	changeFormat bool // show the format menu before downloading
	playlistOn   bool
	subsOn       bool
	cookiesOn    bool
	customOpts   string // extra yt-dlp options, shown above the columns

	stacked   bool      // the columns are one below the other (narrow window)
	enter     bool      // just shown: restore the focus
	focus     event.Tag // the focused row, restored when coming back
	lastFocus event.Tag
	scroll    scroller
}

// openAction shows the action menu for a new link, with all options off,
// except Cookies with "Use Cookies by default".
func (u *UI) openAction(link string) {
	u.action = action{link: link, cookiesOn: u.st.s.CookiesByDefault}
	u.show(scrAction)
}

// grid is the arrow-key order: the two columns side by side, then Go Back.
func (a *action) grid() navGrid {
	return columnsGrid(a.stacked,
		[]*press{&a.audio, &a.video, &a.list, &a.format},
		[]*press{&a.playlist, &a.subs, &a.cookies, &a.custom},
		&a.back)
}

func (u *UI) updateAction(gtx layout.Context) {
	a := &u.action
	u.home.autoPaste = false
	g := a.grid()
	if a.enter {
		a.enter = false
		gtx.Execute(key.FocusCmd{Tag: a.focus})
	}

	// As in 2.9.3 a single letter acts, without Enter (on release now).
	back := u.kb.hotkeys(gtx, []binding{
		{key: "A", p: &a.audio},
		{key: "V", p: &a.video},
		{key: "L", p: &a.list},
		{key: "F", p: &a.format},
		{key: "P", p: &a.playlist},
		{key: "S", p: &a.subs},
		{key: "C", p: &a.cookies},
		{key: "O", p: &a.custom},
		{key: "B", p: &a.back},
	})
	navigate(gtx, &u.kb, g, true, nil)
	u.kb.typed = ""

	download := func(direct, withFormat screenID) func() {
		return func() { u.show(u.downloadScreen(direct, withFormat, a.changeFormat)) }
	}
	// Keys pressed together all act, in the order of the rows. A screen
	// switch ends the rest.
	var run []func()
	for _, r := range []struct {
		p  *press
		do func()
	}{
		{&a.audio, download(scrDownloadAudio, scrAudioFormat)},
		{&a.video, download(scrDownloadVideo, scrVideoFormat)},
		{&a.list, func() { u.show(scrListAll) }},
		{&a.format, func() { a.changeFormat = !a.changeFormat }},
		{&a.playlist, func() { a.playlistOn = !a.playlistOn }},
		{&a.subs, func() { a.subsOn = !a.subsOn }},
		{&a.cookies, func() { a.cookiesOn = !a.cookiesOn }},
		{&a.custom, func() { u.show(scrCustomOptions) }},
		{&a.back, func() { u.show(scrHome) }},
	} {
		if r.p.update(gtx, &u.kb) {
			run = append(run, r.do)
		}
	}
	if back {
		run = append(run, func() { u.show(scrHome) })
	}
	a.focus = focusedIn(gtx, g)
	for _, do := range run {
		do()
		if u.cur != scrAction {
			break
		}
	}
}

// Action menu layout, top to bottom: the link, the custom options if set,
// the DOWNLOAD and OPTIONS FOR THIS LINK columns, Go Back, and the key
// hints at the bottom.
func (u *UI) layoutAction(gtx layout.Context) layout.Dimensions {
	return u.action.scroll.layout(gtx, u.actionContent)
}

func (u *UI) actionContent(gtx layout.Context) layout.Dimensions {
	a := &u.action
	padX, padTop, padBottom := gtx.Dp(paddingX(gtx)), gtx.Dp(8), gtx.Dp(screenPadBottom)
	gap := unit.Dp(24)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-2*padX, 0), 1<<24)}

	secs := []section{{w: u.actionLink}}
	if a.customOpts != "" {
		secs = append(secs, section{w: u.actionCustom, gap: 14})
	}
	secs = append(secs,
		section{w: u.actionColumns, tags: []event.Tag{
			&a.audio, &a.video, &a.list, &a.format, &a.playlist, &a.subs, &a.cookies, &a.custom,
		}},
		section{w: func(gtx layout.Context) layout.Dimensions {
			return u.rowOutdent(gtx, &a.back, rowStyle{keys: []string{"B"}, label: "Go Back..."})
		}, tags: []event.Tag{&a.back}},
	)
	y := stackSections(gtx, cgtx, &a.scroll, &a.lastFocus, padX, padTop, gap, secs)

	m := op.Record(gtx.Ops)
	hd := u.menuHints(cgtx)
	hints := m.Stop()
	hy := max(y+gtx.Dp(gap), gtx.Constraints.Min.Y-padBottom-hd.Size.Y)
	off := op.Offset(image.Pt(padX, hy)).Push(gtx.Ops)
	hints.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, hy+hd.Size.Y+padBottom)}
}

// actionLink is the small logo with the link, in quotes as in 2.9.3 and cut
// with "…" when it is too long.
func (u *UI) actionLink(gtx layout.Context) layout.Dimensions {
	return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return u.logo.layout(gtx, logoSizeSmall)
		}),
		layout.Rigid(layout.Spacer{Width: 12}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted, Tracking: 1}, "LINK")
				}),
				layout.Rigid(layout.Spacer{Height: 2}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return label(gtx, u.shaper, textStyle{Size: 14, Color: colHeading}, `"`+u.action.link+`"`)
				}),
			)
		}),
	)
}

// actionCustom is the CUSTOM OPTIONS: line. Long options wrap.
func (u *UI) actionCustom(gtx layout.Context) layout.Dimensions {
	gtx.Constraints.Min = image.Point{}
	return layout.Flex{}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 13, Color: colSecondary}, "CUSTOM OPTIONS: ")
		}),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return paragraph(gtx, u.shaper, textStyle{Size: 13, Color: colHeading}, u.action.customOpts)
		}),
	)
}

// actionColumns lays out DOWNLOAD and OPTIONS FOR THIS LINK.
func (u *UI) actionColumns(gtx layout.Context) layout.Dimensions {
	d, stacked := u.columns(gtx, []menuCol{u.actionDownload()}, []menuCol{u.actionOptions()})
	u.action.stacked = stacked
	return d
}

// actionDownload is the DOWNLOAD column.
func (u *UI) actionDownload() menuCol {
	a := &u.action
	return menuCol{heading: "DOWNLOAD", items: []menuItem{
		{p: &a.audio, st: rowStyle{keys: []string{"A"}, label: "Audio", detail: formatDetail(u.st.s.DefaultAudio)}},
		{p: &a.video, st: rowStyle{keys: []string{"V"}, label: "Video", detail: formatDetail(u.st.s.DefaultVideo)}},
		{p: &a.list, st: rowStyle{keys: []string{"L"}, label: "List All..."}},
		{space: 12},
		{p: &a.format, st: toggleRow("F", "Change Format...", a.changeFormat)},
		{hint: "TRUE: pick the format before each download"},
	}}
}

// actionOptions is the OPTIONS FOR THIS LINK column. Custom options show
// in their own line above the columns, so their row has no value.
func (u *UI) actionOptions() menuCol {
	a := &u.action
	items := []menuItem{
		{p: &a.playlist, st: toggleRow("P", "Playlist", a.playlistOn)},
		{p: &a.subs, st: toggleRow("S", "Subtitles", a.subsOn)},
	}
	if a.subsOn {
		items = append(items, menuItem{hint: `Only downloads 1 language · Default: "en"`})
	}
	items = append(items,
		menuItem{p: &a.cookies, st: toggleRow("C", "Cookies", a.cookiesOn)},
		menuItem{p: &a.custom, st: rowStyle{keys: []string{"O"}, label: "Add Custom Options..."}},
	)
	return menuCol{heading: "OPTIONS FOR THIS LINK", items: items}
}

// downloadScreen is where a download starts: the format menu if asked
// for, or if there is no default format, as in 2.9.3; otherwise the
// download itself.
func (u *UI) downloadScreen(direct, withFormat screenID, changeFormat bool) screenID {
	def := u.st.s.DefaultAudio
	if direct == scrDownloadVideo {
		def = u.st.s.DefaultVideo
	}
	if changeFormat || def == "none" {
		return withFormat
	}
	return direct
}

// formatDetail is the gray format after Audio and Video, e.g. "(mp3)".
// Without a default format there is none, as in 2.9.3.
func formatDetail(f string) string {
	if f == "" || f == "none" {
		return ""
	}
	return "(" + f + ")"
}
