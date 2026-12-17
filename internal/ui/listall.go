package ui

import (
	"context"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/eppic/ytBATCH/internal/config"
	"github.com/eppic/ytBATCH/internal/ytdlp"
)

// List All (ui/design.md section 8, screens/inventory.md 4.5): the formats
// yt-dlp reports for a link, as two tables. A row picked with the arrows or
// the mouse fills CODE/ID; typing an ID works as in 2.9.3. Enter downloads.

var (
	colTableLine  = rgb(0x2A2A2A) // under the column names, above CODE/ID
	colRowLine    = rgb(0x161616) // between rows
	colRowHover   = rgb(0x161616)
	colRowPicked  = rgb(0xF2F2F2) // the picked row is inverted
	colPickedText = rgb(0x000000)
)

type listState int

const (
	listLoading listState = iota
	listFailed
	listReady
)

// listRow is a row of the tables.
type listRow struct {
	f     ytdlp.Format
	click gesture.Click
}

type listResult struct {
	key  string
	info ytdlp.Info
	err  error
}

type listAll struct {
	link string
	opts linkOptions // for the download
	from screenID    // Go Back returns there

	state   listState
	info    ytdlp.Info
	err     string
	missing bool // no yt-dlp
	cancel  context.CancelFunc
	done    chan listResult
	started time.Time
	cache   map[string]ytdlp.Info // per link and cookies, for this session

	rows     []listRow // audio, then video
	sel      int       // the picked row, -1: none
	field    widget.Editor
	fieldBox gesture.Click
	lastText string
	download press // Enter
	back     press
	notice   string // red, instead of the summary
	chosen   string // the -f selection of the last download (for the download screen)

	enter     bool
	reveal    bool // scroll the picked row into view
	scroll    scroller
	lastFocus event.Tag
}

// fetchFormats runs yt-dlp; tests replace it.
var fetchFormats = func(ctx context.Context, link string, cookies bool) (ytdlp.Info, error) {
	root := config.RootDir()
	exe, err := ytdlp.Find(root)
	if err != nil {
		return ytdlp.Info{}, err
	}
	o := ytdlp.Options{Root: root}
	if cookies {
		if p := cookiesPath(); fileExists(p) {
			o.Cookies = p
		}
	}
	return ytdlp.Formats(ctx, exe, o, link)
}

// cookiesPath is the cookies.txt the Cookies option uses. A variable, so
// tests can replace it.
var cookiesPath = func() string { return filepath.Join(config.Dir(), "cookies.txt") }

func fileExists(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir()
}

// openListAll shows the formats of link. They are asked for once per link
// (and Cookies setting) in a session; Go Back returns to the current screen.
func (u *UI) openListAll(link string, opts linkOptions) {
	l := &u.listAll
	l.stop()
	cache := l.cache
	if cache == nil {
		cache = map[string]ytdlp.Info{}
	}
	*l = listAll{
		link: link, opts: opts, from: u.cur, sel: -1, cache: cache,
		field: widget.Editor{SingleLine: true},
	}
	if info, ok := cache[l.key()]; ok {
		l.setInfo(info)
	} else {
		l.start(u.wake)
	}
	u.show(scrListAll)
}

func (l *listAll) key() string { return l.link + "\x00" + strconv.FormatBool(l.opts.cookies) }

// start runs yt-dlp in the background.
func (l *listAll) start(wake func()) {
	ctx, cancel := context.WithCancel(context.Background())
	ch := make(chan listResult, 1)
	l.state, l.cancel, l.done, l.started = listLoading, cancel, ch, time.Time{}
	link, cookies, k := l.link, l.opts.cookies, l.key()
	go func() {
		info, err := fetchFormats(ctx, link, cookies)
		ch <- listResult{key: k, info: info, err: err}
		if wake != nil {
			wake()
		}
	}()
}

// stop ends a run of yt-dlp that is still going.
func (l *listAll) stop() {
	if l.cancel != nil {
		l.cancel()
		l.cancel, l.done = nil, nil
	}
}

// poll takes the result of yt-dlp once it is there.
func (l *listAll) poll() {
	if l.done == nil {
		return
	}
	select {
	case r := <-l.done:
		l.cancel, l.done = nil, nil
		if r.err != nil {
			l.state, l.err = listFailed, r.err.Error()
			l.missing = errors.Is(r.err, ytdlp.ErrNotFound)
			return
		}
		l.cache[r.key] = r.info
		l.setInfo(r.info)
	default:
	}
}

func (l *listAll) setInfo(info ytdlp.Info) {
	l.state, l.info = listReady, info
	l.rows = l.rows[:0]
	for _, f := range append(append([]ytdlp.Format{}, info.Audio...), info.Video...) {
		l.rows = append(l.rows, listRow{f: f})
	}
	l.matchText()
}

// pick makes row i the picked one and puts its ID into CODE/ID.
func (l *listAll) pick(i int) {
	l.sel, l.reveal, l.notice = i, true, ""
	id := l.rows[i].f.ID
	l.field.SetText(id)
	l.field.SetCaret(len([]rune(id)), len([]rune(id)))
	l.lastText = id
}

// move picks the row d rows further, staying in the list.
func (l *listAll) move(d int) {
	n := len(l.rows)
	if n == 0 {
		return
	}
	i := l.sel + d
	if l.sel < 0 {
		i = 0
		if d < 0 {
			i = n - 1
		}
	}
	l.pick(min(max(i, 0), n-1))
}

// matchText picks the row whose ID was typed, or none.
func (l *listAll) matchText() {
	t := strings.TrimSpace(l.field.Text())
	l.lastText = l.field.Text()
	l.sel = -1
	for i, r := range l.rows {
		if r.f.ID == t {
			l.sel, l.reveal = i, true
			return
		}
	}
}

// picked is the picked row's format, if CODE/ID still holds its ID.
func (l *listAll) picked() (ytdlp.Format, bool) {
	if l.sel < 0 || l.sel >= len(l.rows) {
		return ytdlp.Format{}, false
	}
	f := l.rows[l.sel].f
	return f, strings.TrimSpace(l.field.Text()) == f.ID
}

func (u *UI) updateListAll(gtx layout.Context) {
	l := &u.listAll
	u.home.autoPaste = false
	l.poll()
	if l.enter {
		l.enter = false
		gtx.Execute(key.FocusCmd{Tag: &l.field})
	}
	if l.state == listLoading {
		if l.started.IsZero() {
			l.started = gtx.Now
		}
		gtx.Execute(op.InvalidateCmd{At: gtx.Now.Add(400 * time.Millisecond)}) // the dots
	}
	back := u.kb.hotkeys(gtx, nil)

	// Enter downloads, ↑↓ pick a row. Read before the editor takes them.
	for {
		e, ok := gtx.Event(
			key.Filter{Focus: &l.field, Name: key.NameReturn, Optional: key.ModShift},
			key.Filter{Focus: &l.field, Name: key.NameEnter, Optional: key.ModShift},
			key.Filter{Focus: &l.field, Name: key.NameUpArrow},
			key.Filter{Focus: &l.field, Name: key.NameDownArrow},
			key.Filter{Focus: &l.field, Name: key.NamePageUp},
			key.Filter{Focus: &l.field, Name: key.NamePageDown},
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
		)
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if !ok {
			continue
		}
		switch ke.Name {
		case key.NameReturn, key.NameEnter:
			// Enter only works once the list is there (user, 2026-12-14).
			if l.state == listLoading {
				continue
			}
			if ke.State == key.Press {
				u.kb.press(&l.download, ke.Name, 0, gtx.Now)
			} else {
				u.kb.release(ke.Name)
			}
		default:
			if ke.State != key.Press {
				continue
			}
			u.kb.mouse = false
			gtx.Execute(key.FocusCmd{Tag: &l.field})
			switch ke.Name {
			case key.NameUpArrow:
				l.move(-1)
			case key.NameDownArrow:
				l.move(1)
			case key.NamePageUp:
				l.move(-10)
			case key.NamePageDown:
				l.move(10)
			}
		}
	}

	for {
		e, ok := l.fieldBox.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindPress {
			gtx.Execute(key.FocusCmd{Tag: &l.field})
		}
	}
	for {
		e, ok := l.field.Update(gtx)
		if !ok {
			break
		}
		if _, typed := e.(widget.ChangeEvent); typed {
			u.kb.mouse = false
		}
	}
	if l.field.Text() != l.lastText {
		l.notice = ""
		l.matchText()
	}

	// A click picks a row, a double click downloads it.
	run := false
	for i := range l.rows {
		for {
			e, ok := l.rows[i].click.Update(gtx.Source)
			if !ok {
				break
			}
			if e.Kind == gesture.KindClick {
				l.pick(i)
				l.reveal = false
				gtx.Execute(key.FocusCmd{Tag: &l.field})
				run = run || e.NumClicks >= 2
			}
		}
	}
	if l.download.update(gtx, &u.kb) {
		run = true
	}
	if l.back.update(gtx, &u.kb) || back {
		l.stop()
		u.show(l.from)
		return
	}
	if run {
		u.listDownload()
	}
}

// listDownload downloads the format in CODE/ID, with the link's options.
func (u *UI) listDownload() {
	l := &u.listAll
	typed := strings.TrimSpace(l.field.Text())
	if typed == "" {
		l.notice = "Pick a row or type an ID."
		return
	}
	r := ytdlp.Request{Link: l.link, SpecName: typed, SpecTyped: true}
	if f, ok := l.picked(); ok {
		l.chosen, r.Audio, r.SpecName, r.SpecTyped = f.Spec(), f.Audio, f.ID, false
	} else {
		l.chosen = ytdlp.Spec(typed)
	}
	l.stop()
	o := l.opts
	r.Spec, r.Playlist, r.Subs, r.Custom = l.chosen, o.playlist, o.subs, o.custom
	u.startDownload(r, o.cookies, scrListAll)
}

// Layout: "Formats" with the video's title at the top, the tables in the
// middle, CODE/ID above the key hints.
func (u *UI) layoutListAll(gtx layout.Context) layout.Dimensions {
	l := &u.listAll
	var sec section
	switch l.state {
	case listLoading:
		sec.w = u.listLoading
	case listFailed:
		sec.w = u.listFailed
	default:
		sec.w = u.listTables
		sec.reveal = l.reveal
		l.reveal = false
	}
	return u.screenFrame(gtx, &l.scroll, &l.lastFocus, 4, 14, u.listHeader, []section{sec}, u.listFooter, &l.back)
}

// listHeader is "Formats" and, gray beside it, the title and length, or
// the link while they are not known.
func (u *UI) listHeader(gtx layout.Context) layout.Dimensions {
	l := &u.listAll
	sub := `"` + l.link + `"`
	if l.state == listReady && l.info.Title != "" {
		sub = l.info.Title
		if l.info.Duration != "" {
			sub += " · " + l.info.Duration
		}
		if l.info.Playlist {
			sub += " · first video of the playlist"
		}
	}
	gtx.Constraints.Min = image.Point{}
	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 18, Weight: font.SemiBold, Color: colHeading}, "Formats")
		}),
		layout.Rigid(layout.Spacer{Width: 16}.Layout),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 12, Color: colMuted}, sub)
		}),
	)
}

func (u *UI) listLoading(gtx layout.Context) layout.Dimensions {
	dots := max(int(gtx.Now.Sub(u.listAll.started)/(400*time.Millisecond)), 0) % 4
	return label(gtx, u.shaper, textStyle{Size: 13, Color: colMuted}, "Checking available formats"+strings.Repeat(".", dots))
}

func (u *UI) listFailed(gtx layout.Context) layout.Dimensions {
	l := &u.listAll
	head, body := "Could not list the formats.", l.err
	if why := ytdlp.Explain(l.err); why != "" {
		head = why
	}
	if l.missing {
		head = "yt-dlp was not found."
		body = `ytBATCH looks for it in the "tools" folder next to ytBATCH.exe, then on the PATH. Setting up the tools is built in a later step.`
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return paragraph(gtx, u.shaper, textStyle{Size: 14, Color: colError}, head)
		}),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return paragraph(gtx, u.shaper, textStyle{Size: 13, Color: colMuted}, body)
		}),
		layout.Rigid(layout.Spacer{Height: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return paragraph(gtx, u.shaper, textStyle{Size: 12, Color: colMuted}, "Typing an ID into CODE/ID still works.")
		}),
	)
}

// Table sizes from the design.
const (
	cellPadX   unit.Dp = 10
	cellPadY   unit.Dp = 5
	tableText  unit.Sp = 13
	tableHead  unit.Sp = 11
	pickMarker         = "› "
)

var tableColumns = []string{"ID", "EXT", "QUALITY", "SIZE", "CODEC", "NOTE"}

func cells(f ytdlp.Format) []string {
	return []string{f.ID, f.Ext, f.Quality, f.Size, f.Codec, f.Note}
}

// textWidth is the width of s in px.
func (u *UI) textWidth(gtx layout.Context, st textStyle, s string) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<24, 1<<24)}
	m := op.Record(gtx.Ops)
	d := label(gtx, u.shaper, st, s)
	m.Stop()
	return d.Size.X
}

// textHeight is the height of a line of text in px.
func (u *UI) textHeight(gtx layout.Context, st textStyle) int {
	gtx.Constraints = layout.Constraints{Max: image.Pt(1<<24, 1<<24)}
	m := op.Record(gtx.Ops)
	d := label(gtx, u.shaper, st, "0")
	m.Stop()
	return d.Size.Y
}

// columnWidths fits the columns into width: each as wide as its widest
// text, the rest shared out evenly. If they do not fit, CODEC, then NOTE,
// then QUALITY get narrower (their text is cut with "…").
func (u *UI) columnWidths(gtx layout.Context, width int) []int {
	l := &u.listAll
	pad := 2 * gtx.Dp(cellPadX)
	w := make([]int, len(tableColumns))
	for i, c := range tableColumns {
		w[i] = u.textWidth(gtx, textStyle{Size: tableHead, Tracking: 1}, c) + pad
	}
	minW := append([]int(nil), w...)
	for _, r := range l.rows {
		for i, s := range cells(r.f) {
			if i == 0 {
				s = pickMarker + s
			}
			w[i] = max(w[i], u.textWidth(gtx, textStyle{Size: tableText, Weight: font.Bold}, s)+pad)
		}
	}
	sum := 0
	for _, x := range w {
		sum += x
	}
	if sum <= width {
		extra := (width - sum) / len(w)
		for i := range w {
			w[i] += extra
		}
		w[len(w)-1] += width - sum - extra*len(w)
		return w
	}
	for _, i := range []int{4, 5, 2} {
		over := sum - width
		if over <= 0 {
			break
		}
		cut := min(over, w[i]-minW[i])
		w[i] -= cut
		sum -= cut
	}
	return w
}

// listTables draws AUDIO ONLY and VIDEO, with the same columns.
func (u *UI) listTables(gtx layout.Context) layout.Dimensions {
	l := &u.listAll
	gtx.Constraints.Min = image.Point{}
	width := gtx.Constraints.Max.X
	if len(l.rows) == 0 {
		return label(gtx, u.shaper, textStyle{Size: 13, Color: colMuted}, "yt-dlp reported no formats for this link.")
	}
	cols := u.columnWidths(gtx, width)
	nAudio := len(l.info.Audio)
	var st vstack
	group := func(heading layout.Widget, from, to int) {
		if from == to {
			return
		}
		if st.y > 0 {
			st.y += gtx.Dp(18)
		}
		top := st.y
		st.add(gtx, heading)
		st.y += gtx.Dp(10)
		st.add(gtx, func(gtx layout.Context) layout.Dimensions { return u.tableHead(gtx, cols, width) })
		for i := from; i < to; i++ {
			y := st.y
			st.add(gtx, func(gtx layout.Context) layout.Dimensions { return u.tableRow(gtx, i, cols, width, i == to-1) })
			if i == l.sel {
				if i == from {
					y = top // the first row brings its heading along
				}
				u.focusRow = rowSpan{y0: y, y1: st.y, set: true}
			}
		}
	}
	muted := func(s string, tracking unit.Dp) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted, Tracking: tracking}, s)
		}
	}
	group(muted("AUDIO ONLY", 1), 0, nAudio)
	group(func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{}.Layout(gtx,
			layout.Rigid(muted("VIDEO", 1)),
			layout.Flexed(1, muted(" · downloads with best audio", 0)))
	}, nAudio, len(l.rows))
	return layout.Dimensions{Size: image.Pt(width, st.y)}
}

// tableHead is the line of column names.
func (u *UI) tableHead(gtx layout.Context, cols []int, width int) layout.Dimensions {
	px, py := gtx.Dp(cellPadX), gtx.Dp(cellPadY)
	x, h := 0, 0
	for i, c := range tableColumns {
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(max(cols[i]-2*px, 0), 1<<24)}
		off := op.Offset(image.Pt(x+px, py)).Push(gtx.Ops)
		d := label(cgtx, u.shaper, textStyle{Size: tableHead, Color: colMuted, Tracking: 1}, c)
		off.Pop()
		h = max(h, d.Size.Y)
		x += cols[i]
	}
	h += 2 * py
	line := gtx.Dp(1)
	paint.FillShape(gtx.Ops, colTableLine, clip.Rect{Min: image.Pt(0, h), Max: image.Pt(width, h+line)}.Op())
	return layout.Dimensions{Size: image.Pt(width, h+line)}
}

// tableRow is a format: inverted when picked, darker under the mouse.
func (u *UI) tableRow(gtx layout.Context, i int, cols []int, width int, last bool) layout.Dimensions {
	l := &u.listAll
	r := &l.rows[i]
	px, py := gtx.Dp(cellPadX), gtx.Dp(cellPadY)
	picked := i == l.sel
	lineH := u.textHeight(gtx, textStyle{Size: tableText}) + 2*py
	line := 0
	if !last {
		line = gtx.Dp(1)
	}
	size := image.Pt(width, lineH)
	switch {
	case picked:
		paint.FillShape(gtx.Ops, colRowPicked, clip.Rect{Max: size}.Op())
	case u.kb.mouse && r.click.Hovered():
		paint.FillShape(gtx.Ops, colRowHover, clip.Rect{Max: size}.Op())
	}
	colors := []textStyle{
		{Size: tableText, Weight: font.SemiBold, Color: colHeading},
		{Size: tableText, Color: colText},
		{Size: tableText, Color: colText},
		{Size: tableText, Color: colText},
		{Size: tableText, Color: colSecondary},
		{Size: tableText, Color: colMuted},
	}
	x := 0
	for c, s := range cells(r.f) {
		st := colors[c]
		if picked {
			st.Color = colPickedText
			if c == 0 {
				st.Weight = font.Bold
				s = pickMarker + s
			}
		}
		cgtx := gtx
		cgtx.Constraints = layout.Constraints{Max: image.Pt(max(cols[c]-2*px, 0), lineH)}
		m := op.Record(gtx.Ops)
		d := label(cgtx, u.shaper, st, s)
		call := m.Stop()
		off := op.Offset(image.Pt(x+px, (lineH-d.Size.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		x += cols[c]
	}
	if line > 0 {
		paint.FillShape(gtx.Ops, colRowLine, clip.Rect{Min: image.Pt(0, lineH), Max: image.Pt(width, lineH+line)}.Op())
	}
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	pointer.CursorPointer.Add(gtx.Ops)
	r.click.Add(gtx.Ops)
	area.Pop()
	return layout.Dimensions{Size: image.Pt(width, lineH+line)}
}

// listFooter is CODE/ID: with its field and what Enter will download.
func (u *UI) listFooter(gtx layout.Context) layout.Dimensions {
	l := &u.listAll
	gtx.Constraints.Min = image.Point{}
	summary := func(gtx layout.Context) layout.Dimensions {
		if l.notice != "" {
			return label(gtx, u.shaper, textStyle{Size: 12, Color: colError}, l.notice)
		}
		st := textStyle{Size: 12, Color: colSecondary}
		enter := textStyle{Size: 12, Color: colHeading}
		if l.state == listLoading { // Enter waits for the list
			st.Color, enter.Color = colMuted, colMuted
		}
		parts := []layout.Widget{}
		if s := l.summary(); s != "" {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions { return label(gtx, u.shaper, st, s+" · ") })
		}
		parts = append(parts,
			func(gtx layout.Context) layout.Dimensions {
				return label(gtx, u.shaper, enter, "Enter")
			},
			func(gtx layout.Context) layout.Dimensions { return label(gtx, u.shaper, st, " downloads") })
		return u.hint(0, parts...)(gtx)
	}
	return flow(gtx, 14, 8,
		func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 13, Color: colSecondary, Tracking: 1}, "CODE/ID:")
		},
		u.codeField,
		summary,
	)
}

// summary says what CODE/ID downloads, e.g. "137 · 1080p mp4 + best audio".
func (l *listAll) summary() string {
	typed := strings.TrimSpace(l.field.Text())
	if typed == "" {
		return "Pick a row or type an ID"
	}
	f, ok := l.picked()
	if !ok {
		if ytdlp.Spec(typed) == typed {
			return typed + " · as typed"
		}
		return typed + " · + best audio"
	}
	switch {
	case f.Audio:
		return strings.TrimSpace(f.ID + " · audio " + f.Ext + " " + f.Quality)
	case f.HasAudio:
		return f.ID + " · " + videoName(f) + " with audio"
	}
	return f.ID + " · " + videoName(f) + " + best audio"
}

// videoName is "1080p mp4".
func videoName(f ytdlp.Format) string {
	if f.Height > 0 {
		return strconv.Itoa(f.Height) + "p " + f.Ext
	}
	return strings.TrimSpace(f.Quality + " " + f.Ext)
}

// codeField is the white CODE/ID field.
func (u *UI) codeField(gtx layout.Context) layout.Dimensions {
	l := &u.listAll
	size := image.Pt(gtx.Dp(120), gtx.Dp(34))
	paint.FillShape(gtx.Ops, colField, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(4)).Op(gtx.Ops))
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	pointer.CursorText.Add(gtx.Ops)
	l.fieldBox.Add(gtx.Ops)
	pad := gtx.Dp(10)
	egtx := gtx
	egtx.Constraints = layout.Exact(image.Pt(size.X-2*pad, u.textHeight(gtx, textStyle{Size: 14})))
	off := op.Offset(image.Pt(pad, (size.Y-egtx.Constraints.Max.Y)/2)).Push(gtx.Ops)
	tm := op.Record(gtx.Ops)
	paint.ColorOp{Color: colFieldText}.Add(gtx.Ops)
	textMat := tm.Stop()
	sm := op.Record(gtx.Ops)
	paint.ColorOp{Color: colFieldSelect}.Add(gtx.Ops)
	selMat := sm.Stop()
	l.field.Layout(egtx, u.shaper, font.Font{Typeface: typeface}, 14, textMat, selMat)
	off.Pop()
	area.Pop()
	return layout.Dimensions{Size: size}
}
