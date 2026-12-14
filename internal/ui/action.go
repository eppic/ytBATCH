package ui

import (
	"image"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Default formats of 2.9.3. They move to the settings with Preferences.
var (
	defaultAudioFormat = "mp3"
	defaultVideoFormat = "mp4"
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

	// Options for this link. Every link starts with them off.
	changeFormat bool // show the format menu before downloading
	playlistOn   bool
	subsOn       bool
	cookiesOn    bool
	customOpts   string // extra yt-dlp options, shown above the columns

	enter     bool      // just shown: restore the focus
	focus     event.Tag // the focused row, restored when coming back
	lastFocus event.Tag
	scroll    scroller
}

// openAction shows the action menu for a new link, with all options off.
func (u *UI) openAction(link string) {
	u.action = action{link: link}
	u.show(scrAction)
}

// grid is the arrow-key order: the two columns side by side, then Go Back.
func (a *action) grid() navGrid {
	return navGrid{
		{&a.audio, &a.playlist},
		{&a.video, &a.subs},
		{&a.list, &a.cookies},
		{&a.format, &a.custom},
		{&a.back},
	}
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
		return func() {
			if a.changeFormat {
				u.show(withFormat)
			} else {
				u.show(direct)
			}
		}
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

// actionColumns lays out DOWNLOAD and OPTIONS FOR THIS LINK side by side
// as two halves, as in the design. In narrow windows a column that needs
// more than half the width gets it, and the gap shrinks; if they still do
// not fit, they go one below the other. Text sizes are rounded to whole
// pixels, so at small zoom levels text is a bit wider than the zoom.
func (u *UI) actionColumns(gtx layout.Context) layout.Dimensions {
	left, right := u.actionDownload(), u.actionOptions()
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
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.menuColumn(gtx, left) }),
			layout.Rigid(layout.Spacer{Height: 24}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return u.menuColumn(gtx, right) }),
		)
	}
	half := (width - gap) / 2
	leftW := max(lw, min(half, width-gap-rw))
	rightX := leftW + gap

	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(leftW, gtx.Constraints.Max.Y)}
	ld := u.menuColumn(cgtx, left)
	cgtx.Constraints.Max.X = width - rightX
	off := op.Offset(image.Pt(rightX, 0)).Push(gtx.Ops)
	rd := u.menuColumn(cgtx, right)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(width, max(ld.Size.Y, rd.Size.Y))}
}

// actionDownload is the DOWNLOAD column.
func (u *UI) actionDownload() menuCol {
	a := &u.action
	return menuCol{heading: "DOWNLOAD", items: []menuItem{
		{p: &a.audio, st: rowStyle{keys: []string{"A"}, label: "Audio", detail: formatDetail(defaultAudioFormat)}},
		{p: &a.video, st: rowStyle{keys: []string{"V"}, label: "Video", detail: formatDetail(defaultVideoFormat)}},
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

// formatDetail is the gray format after Audio and Video, e.g. "(mp3)".
// Without a default format there is none, as in 2.9.3.
func formatDetail(f string) string {
	if f == "" {
		return ""
	}
	return "(" + f + ")"
}

// toggleRow is a row with a TRUE / FALSE value.
func toggleRow(k, name string, on bool) rowStyle {
	v := "FALSE"
	if on {
		v = "TRUE"
	}
	return rowStyle{keys: []string{k}, label: name, value: v, valueOn: on}
}

// menuCol is a column of a menu screen: a small heading and the items.
type menuCol struct {
	heading string
	items   []menuItem
}

// menuItem is a row, a hint line below the row before it, or extra space.
type menuItem struct {
	p     *press
	st    rowStyle
	hint  string
	space unit.Dp
}

// columnWidth is the width col needs so no row is cut. Hint lines wrap and
// do not count.
func (u *UI) columnWidth(gtx layout.Context, col menuCol) int {
	w := 0
	for _, it := range col.items {
		if it.p != nil {
			w = max(w, u.rowWidth(gtx, it.st)-gtx.Dp(rowPadX))
		}
	}
	return w
}

// menuColumn draws col. Rows are outdented and fill the column, so the
// hover background spans it and values sit on the right.
func (u *UI) menuColumn(gtx layout.Context, col menuCol) layout.Dimensions {
	children := []layout.FlexChild{
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted, Tracking: 1}, col.heading)
		}),
		layout.Rigid(layout.Spacer{Height: 6}.Layout),
	}
	var last rowStyle
	for i, it := range col.items {
		switch {
		case it.space > 0:
			children = append(children, layout.Rigid(layout.Spacer{Height: it.space}.Layout))
		case it.hint != "":
			children = append(children, layout.Rigid(u.rowHint(last, it.hint)))
		default:
			if i > 0 {
				children = append(children, layout.Rigid(layout.Spacer{Height: 2}.Layout))
			}
			st := it.st
			st.fill = true
			last = st
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.rowOutdent(gtx, it.p, st)
			}))
		}
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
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
