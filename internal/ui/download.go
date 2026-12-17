package ui

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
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

// The download screen (ui/design.md section 9, screens/inventory.md 4.8):
// what is downloaded and where to, a progress bar, the yt-dlp output, and
// a cancel button that has to be held (keyboard) or clicked twice (mouse).
// When yt-dlp ends, any key goes back to Home, as in 2.9.3.

var (
	colTrack      = rgb(0x1F1F1F)
	colBoxLine    = rgb(0x222222)
	colBoxHead    = rgb(0x0C0C0C)
	colHoldFill   = color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0x2E}
	colCancelLine = rgb(0x8A8A8A)
)

const (
	confirmFor  = 3 * time.Second // a click on Cancel Download waits this long for the second one
	maxLogLines = 300             // lines kept in the output box
)

// linkOptions are the action menu's options for a link.
type linkOptions struct {
	playlist, subs, cookies bool
	custom                  string
}

type dlState int

const (
	dlRunning dlState = iota
	dlDone
	dlFailed
	dlCancelled
)

// dlShared is what the goroutine running yt-dlp reports to the screen.
type dlShared struct {
	mu       sync.Mutex
	lines    []string
	progLine bool // the last line is progress, the next progress replaces it
	prog     ytdlp.Progress
	hasProg  bool
	title    string
	file     string
	phase    string
	index    int
	count    int
	already  bool   // the current file was there from before
	wait     string // yt-dlp pauses: what the status line says meanwhile
	ended    bool
	err      error
	done     chan struct{} // closed when yt-dlp has ended
}

func (sh *dlShared) add(e ytdlp.Event) {
	sh.mu.Lock()
	defer sh.mu.Unlock()
	if e.Title != "" || e.Items > 0 || e.Already || e.Progress != nil || (e.Phase != "" && e.Phase != "Downloading") {
		sh.wait = "" // the pause is over
	}
	if e.Title != "" {
		sh.title, sh.hasProg, sh.already = e.Title, false, false
	}
	if e.Items > 0 {
		sh.index, sh.count, sh.hasProg, sh.already = e.Item, e.Items, false, false
	}
	if e.Already {
		sh.already = true
	}
	if e.Wait > 0 {
		sh.wait, sh.hasProg = waitText(e.Wait, e.WaitSite), false
	}
	if e.File != "" {
		sh.file = e.File
	}
	if e.Phase != "" {
		sh.phase = e.Phase
	}
	if p := e.Progress; p != nil {
		sh.prog, sh.hasProg = *p, true
		if p.Count > 0 {
			sh.index, sh.count = p.Index, p.Count
		}
	}
	if e.Line != "" {
		if e.Progress != nil && sh.progLine && len(sh.lines) > 0 {
			sh.lines[len(sh.lines)-1] = e.Line
		} else {
			sh.lines = append(sh.lines, e.Line)
			if n := len(sh.lines) - maxLogLines; n > 0 {
				sh.lines = append(sh.lines[:0], sh.lines[n:]...)
			}
		}
		sh.progLine = e.Progress != nil
	}
}

// runDownload runs yt-dlp; tests replace it.
var runDownload = func(ctx context.Context, r ytdlp.Request, cookies bool, emit func(ytdlp.Event)) error {
	root := config.RootDir()
	exe, err := ytdlp.Find(root)
	if err != nil {
		return err
	}
	o := ytdlp.Options{Root: root, Config: filepath.Join(config.Dir(), "yt-dlp.conf")}
	if cookies {
		if p := cookiesPath(); fileExists(p) {
			o.Cookies = p
		}
	}
	return ytdlp.Download(ctx, exe, o, r, emit)
}

type download struct {
	req     ytdlp.Request
	cookies bool
	from    screenID // where the download was started
	state   dlState
	err     string
	cancel  context.CancelFunc
	shared  *dlShared

	// A copy of shared, taken at the start of each frame.
	lines   []string
	prog    ytdlp.Progress
	hasProg bool
	title   string
	file    string
	phase   string
	index   int
	count   int
	already bool
	wait    string

	cancelKey press // hold Esc (or B)
	cancelBtn press // the mouse clicks it twice
	confirmAt time.Time
	closeAt   time.Time // the window was asked to close: a second time closes
	openDir   press     // D
	output    press     // O: hide or show the output
	hideOut   bool
	back      press // the Esc hint once yt-dlp has ended: continue
	keysDown  map[key.Name]bool

	log       widget.Selectable
	logText   string
	logOff    int
	logFollow bool
	logScroll gesture.Scroll

	enter     bool
	scroll    scroller
	lastFocus event.Tag
}

// startDownload runs yt-dlp for r and shows its progress. from is the
// screen it was started on.
func (u *UI) startDownload(r ytdlp.Request, cookies bool, from screenID) {
	u.download.stop()
	r.Dir = u.downloadDir()
	r.Subfolders = u.st.s.PlaylistSubfolders
	r.EmbedThumbnail = u.st.s.EmbedThumbnail
	if u.st.s.KeepHistory {
		appendHistory(r.Link)
	}
	ctx, cancel := context.WithCancel(context.Background())
	sh := &dlShared{phase: "Starting", done: make(chan struct{})}
	u.download = download{req: r, cookies: cookies, from: from, cancel: cancel, shared: sh, logFollow: true, phase: "Starting"}
	wake, run := u.wake, runDownload
	go func() {
		err := run(ctx, r, cookies, func(e ytdlp.Event) {
			sh.add(e)
			if wake != nil {
				wake()
			}
		})
		sh.mu.Lock()
		sh.ended, sh.err = true, err
		sh.mu.Unlock()
		close(sh.done)
		if wake != nil {
			wake()
		}
	}()
	if r.Audio {
		u.show(scrDownloadAudio)
	} else {
		u.show(scrDownloadVideo)
	}
}

// appendHistory adds link to History.txt, as 2.9.3 did.
func appendHistory(link string) {
	f, err := os.OpenFile(config.HistoryPath(), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	nl := "\n"
	if runtime.GOOS == "windows" {
		nl = "\r\n"
	}
	f.WriteString(link + nl)
}

// stop cancels a running yt-dlp.
func (d *download) stop() {
	if d.cancel != nil {
		d.cancel()
	}
}

// AllowClose reports whether the window may close now. While a download
// runs, the first request (×, Alt+F4, the taskbar) only asks; a second one
// within a few seconds cancels the download and closes, as a click on
// Cancel Download does.
func (u *UI) AllowClose(now time.Time) bool {
	d := &u.download
	if d.shared == nil || d.state != dlRunning {
		return true
	}
	if !d.closeAt.IsZero() && now.Sub(d.closeAt) < confirmFor {
		return true
	}
	d.closeAt = now
	return false
}

// Shutdown ends a running download when the window closes, and waits a
// moment for yt-dlp and ffmpeg to be gone.
func (u *UI) Shutdown() {
	d := &u.download
	if d.shared == nil || d.state != dlRunning {
		return
	}
	d.stop()
	select {
	case <-d.shared.done:
	case <-time.After(3 * time.Second):
	}
}

// folder is where the files go: the finished file's folder (a playlist's
// subfolder), or the download folder.
func (d *download) folder() string {
	if d.file != "" {
		return filepath.Dir(d.file)
	}
	return d.req.Dir
}

// poll copies what yt-dlp reported, and handles its end.
func (u *UI) pollDownload() {
	d := &u.download
	sh := d.shared
	if sh == nil || d.state != dlRunning {
		return // after the end nothing changes; the end's phase stays
	}
	sh.mu.Lock()
	d.lines = append(d.lines[:0], sh.lines...)
	d.prog, d.hasProg = sh.prog, sh.hasProg
	d.title, d.file, d.phase = sh.title, sh.file, sh.phase
	d.index, d.count, d.already, d.wait = sh.index, sh.count, sh.already, sh.wait
	ended, err := sh.ended, sh.err
	sh.mu.Unlock()
	if !ended {
		return
	}
	d.cancel = nil
	switch {
	case err == nil:
		d.state, d.phase = dlDone, "Done"
		if u.st.s.OpenFolderAfterDownload {
			openFolder(d.folder())
		}
	case errors.Is(err, context.Canceled):
		d.state, d.phase = dlCancelled, "Cancelled"
	case errors.Is(err, ytdlp.ErrPlaylist):
		d.state, d.phase = dlCancelled, "Cancelled"
		u.playlistOff()
		return
	case errors.Is(err, ytdlp.ErrNotFound):
		d.state, d.phase = dlFailed, "Failed"
		d.err = `yt-dlp was not found. ytBATCH looks for it in the "tools" folder next to ytBATCH.exe, then on the PATH.`
	default:
		d.state, d.phase = dlFailed, "Failed"
		d.err = err.Error()
	}
	// Keys still down from before (e.g. the held Esc) do not continue.
	u.kb.reset()
	d.keysDown = map[key.Name]bool{}
}

// playlistOff says that the link is a playlist while Playlist is off;
// yt-dlp was stopped before it downloaded anything. A playlist is only
// downloaded when the user turns Playlist on (user, 2026-12-17): P does
// that and starts again, Go Back returns to where the download started.
func (u *UI) playlistOff() {
	d := &u.download
	r, cookies, from := d.req, d.cookies, d.from
	title := scrDownloadVideo.title()
	if r.Audio {
		title = scrDownloadAudio.title()
	}
	u.openMenu(menuScreen{
		title:   title,
		heading: "Playlist",
		alert:   "This link is a playlist.",
		text: []string{
			"Playlist is off for this link, so nothing was downloaded. Turn Playlist on to download the whole playlist.",
		},
		items: []choice{{key: "P", label: "Download the Playlist", do: func() {
			r.Playlist = true
			u.startDownload(r, cookies, from)
		}}},
		back: func() { u.show(from) },
	}, -1)
}

// holdTime is how long Esc is held to cancel; 0 = a normal press.
func (u *UI) holdTime() time.Duration {
	return time.Duration(u.st.s.HoldSeconds) * time.Second
}

func (u *UI) updateDownload(gtx layout.Context) {
	d := &u.download
	u.home.autoPaste = false
	if d.enter {
		d.enter = false
		gtx.Execute(key.FocusCmd{Tag: nil})
	}
	u.pollDownload()
	if u.cur != scrDownloadAudio && u.cur != scrDownloadVideo {
		return // the download ended in a message
	}

	// The arrows move between Hide Output, Cancel Download and Open
	// Download Directory; they do not count as "any key".
	navigate(gtx, &u.kb, d.grid(), true, nil)

	if d.state == dlRunning {
		// Holding Esc (or B) cancels. Esc is read here, before hotkeys
		// would take it as Go Back.
		for {
			e, ok := gtx.Event(key.Filter{Name: key.NameEscape, Optional: key.ModShift | key.ModAlt | key.ModCtrl})
			if !ok {
				break
			}
			if ke, ok := e.(key.Event); ok {
				if ke.State == key.Press {
					u.kb.press(&d.cancelKey, key.NameEscape, u.holdTime(), gtx.Now)
				} else {
					u.kb.release(key.NameEscape)
				}
			}
		}
		u.kb.hotkeys(gtx, []binding{
			{key: "B", hold: u.holdTime(), p: &d.cancelKey},
			{key: "D", p: &d.openDir},
			{key: "O", p: &d.output},
		})
		if d.cancelKey.update(gtx, &u.kb) {
			d.stop()
		}
		if d.cancelBtn.update(gtx, &u.kb) {
			if !d.confirmAt.IsZero() && gtx.Now.Sub(d.confirmAt) < confirmFor {
				d.stop()
			} else {
				d.confirmAt = gtx.Now
			}
		}
		for _, at := range []time.Time{d.confirmAt, d.closeAt} {
			if !at.IsZero() && gtx.Now.Sub(at) < confirmFor {
				gtx.Execute(op.InvalidateCmd{At: at.Add(confirmFor)})
			}
		}
	} else {
		back := u.kb.hotkeys(gtx, []binding{{key: "D", p: &d.openDir}, {key: "O", p: &d.output}})
		// Any other key continues, on its release, as "Press any key" in
		// 2.9.3. Ctrl+C copies from the output instead. While the arrows
		// have put the focus on a button, Enter and Space are that
		// button's (and Esc still continues).
		cont := false
		for focusedIn(gtx, d.grid()) == nil {
			e, ok := gtx.Event(key.Filter{Name: "", Optional: key.ModShift})
			if !ok {
				break
			}
			ke, ok := e.(key.Event)
			if !ok || ke.Name == key.NameShift || ke.Name == key.NameCtrl || ke.Name == key.NameAlt || ke.Name == key.NameSuper || isArrow(ke.Name) {
				continue
			}
			if ke.State == key.Press {
				d.keysDown[ke.Name] = true
			} else if d.keysDown[ke.Name] {
				cont = true
			}
		}
		if d.back.update(gtx, &u.kb) || back || cont {
			u.show(scrHome)
			return
		}
	}
	if d.openDir.update(gtx, &u.kb) {
		openFolder(d.folder())
	}
	if d.output.update(gtx, &u.kb) {
		d.hideOut = !d.hideOut
	}
	d.log.Update(gtx)
}

// grid is the arrow-key order of the download screen.
func (d *download) grid() navGrid {
	if d.state == dlRunning {
		return navGrid{{&d.output}, {&d.cancelBtn, &d.openDir}}
	}
	return navGrid{{&d.output}, {&d.openDir}}
}

func isArrow(n key.Name) bool {
	switch n {
	case key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow:
		return true
	}
	return false
}

// playlist reports whether this is a playlist download: asked for, or
// yt-dlp counts several items.
func (d *download) playlist() bool { return d.req.Playlist || d.count > 1 }

// downloadKind is the gray line above the title, e.g. "AUDIO · MP3 · PLAYLIST".
func (d *download) kind() string {
	parts := []string{"VIDEO"}
	if d.req.Audio {
		parts[0] = "AUDIO"
	}
	switch {
	case d.req.Spec != "" && d.req.SpecTyped:
		// Typed into List All: audio or video is not known.
		parts = []string{"FORMAT " + d.req.SpecName}
	case d.req.Spec != "":
		parts = append(parts, "FORMAT "+cmp.Or(d.req.SpecName, d.req.Spec))
	case d.req.Format != "":
		parts = append(parts, strings.ToUpper(d.req.Format))
	}
	if d.playlist() {
		parts = append(parts, "PLAYLIST")
	}
	return strings.Join(parts, " · ")
}

func (u *UI) layoutDownload(gtx layout.Context) layout.Dimensions {
	d := &u.download
	var back *press
	if d.state != dlRunning {
		back = &d.back
	}
	return u.screenFrame(gtx, &d.scroll, &d.lastFocus, 8, 22, u.downloadHeader,
		[]section{{w: u.downloadBody}}, u.downloadFooter, back)
}

// downloadHeader: what, the title (the link until yt-dlp names it) and the
// target.
func (u *UI) downloadHeader(gtx layout.Context) layout.Dimensions {
	d := &u.download
	title := d.title
	if title == "" {
		title = d.req.Link
	}
	// A single video shows its file once it is there, a playlist its
	// folder (the file would be the one before).
	target := d.folder()
	if d.file != "" && !d.playlist() {
		target = d.file
	}
	gtx.Constraints.Min = image.Point{}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted, Tracking: 1}, d.kind())
		}),
		layout.Rigid(layout.Spacer{Height: 4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 18, Weight: font.SemiBold, Color: colHeading}, title)
		}),
		layout.Rigid(layout.Spacer{Height: 4}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 12, Color: colSecondary}, "→ "+target)
		}),
	)
}

// downloadBody is the progress, the playlist position and the output box,
// which takes the height that is left.
func (u *UI) downloadBody(gtx layout.Context) layout.Dimensions {
	d := &u.download
	gtx.Constraints.Min = image.Point{}
	width := gtx.Constraints.Max.X
	var st vstack
	st.add(gtx, u.downloadProgress)
	if d.count > 1 {
		st.y += gtx.Dp(22)
		st.add(gtx, u.downloadPlaylist)
	}
	st.y += gtx.Dp(22)
	h := gtx.Dp(30)
	if !d.hideOut {
		view := d.scroll.view
		if view == 0 {
			view = gtx.Dp(300)
		}
		h = max(view-st.y, gtx.Dp(90))
	}
	st.add(gtx, func(gtx layout.Context) layout.Dimensions { return u.outputBox(gtx, width, h) })
	return layout.Dimensions{Size: image.Pt(width, st.y)}
}

func (u *UI) downloadProgress(gtx layout.Context) layout.Dimensions {
	d := &u.download
	width := gtx.Constraints.Max.X
	frac, pct := float32(0), ""
	if d.hasProg {
		frac, pct = d.prog.Fraction(), d.prog.Percent
	}
	switch {
	case d.state == dlDone, d.state == dlRunning && d.phase != "Downloading" && d.phase != "Starting":
		frac, pct = 1, "100%"
	case d.state != dlRunning:
		pct = ""
	}
	phaseCol := colHeading
	if d.state == dlFailed {
		phaseCol = colError
	}
	var st vstack
	st.add(gtx, func(gtx layout.Context) layout.Dimensions {
		l := label(gtx, u.shaper, textStyle{Size: 13, Color: phaseCol}, d.phase)
		if pct != "" {
			m := op.Record(gtx.Ops)
			r := label(gtx, u.shaper, textStyle{Size: 13, Weight: font.SemiBold, Color: colHeading}, pct)
			call := m.Stop()
			off := op.Offset(image.Pt(width-r.Size.X, 0)).Push(gtx.Ops)
			call.Add(gtx.Ops)
			off.Pop()
		}
		return layout.Dimensions{Size: image.Pt(width, l.Size.Y)}
	})
	st.y += gtx.Dp(10)
	st.add(gtx, func(gtx layout.Context) layout.Dimensions {
		return progressBar(gtx, width, 10, frac, colRowPicked)
	})
	st.y += gtx.Dp(10)
	st.add(gtx, func(gtx layout.Context) layout.Dimensions {
		switch d.state {
		case dlFailed:
			// A sentence that says what to do, if the error is a known
			// one, then yt-dlp's own message.
			why := ytdlp.Explain(d.err)
			if why == "" {
				return paragraph(gtx, u.shaper, textStyle{Size: 12, Color: colError}, d.err)
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return paragraph(gtx, u.shaper, textStyle{Size: 13, Color: colError}, why)
				}),
				layout.Rigid(layout.Spacer{Height: 4}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return paragraph(gtx, u.shaper, textStyle{Size: 12, Color: colMuted}, d.err)
				}))
		case dlCancelled:
			return label(gtx, u.shaper, textStyle{Size: 12, Color: colSecondary}, "The download was cancelled.")
		}
		if !d.hasProg {
			s := " " // keeps the line's height
			switch {
			case d.state == dlRunning && d.phase == "Starting":
				s = "Starting yt-dlp..."
			case d.already:
				s = "The file was there already."
			case d.state == dlRunning && d.wait != "":
				s = d.wait
			case d.state == dlRunning:
				s = "Preparing the download..."
			}
			return label(gtx, u.shaper, textStyle{Size: 12, Color: colMuted}, s)
		}
		return flow(gtx, 22, 4, u.statText(d.sizeText()), u.statText(speedText(d.prog.Speed)), u.statText(etaText(d.prog, d.state)))
	})
	return layout.Dimensions{Size: image.Pt(width, st.y)}
}

func (u *UI) statText(s string) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		if s == "" {
			return layout.Dimensions{}
		}
		return label(gtx, u.shaper, textStyle{Size: 12, Color: colSecondary}, s)
	}
}

// sizeText is "2.2 / 3.4 MB" (MB as Windows counts them).
func (d *download) sizeText() string {
	p := d.prog
	if p.Total <= 0 {
		return mb(p.Done)
	}
	t := mb(p.Total)
	if p.Estimate {
		t = "~" + t
	}
	return fmt.Sprintf("%.1f / %s", float64(p.Done)/(1<<20), t)
}

// waitText is the status line while yt-dlp pauses for secs seconds.
func waitText(secs float64, site bool) string {
	s := fmt.Sprintf("Waiting %d s", int(math.Ceil(secs)))
	if site {
		s += " (the site asks for it)"
	}
	return s + "..."
}

func mb(b int64) string { return fmt.Sprintf("%.1f MB", float64(b)/(1<<20)) }

func speedText(v float64) string {
	if v <= 0 {
		return ""
	}
	return fmt.Sprintf("%.1f MB/s", v/(1<<20))
}

func etaText(p ytdlp.Progress, s dlState) string {
	if p.ETA == "" || p.Finished || s != dlRunning {
		return ""
	}
	return "ETA " + p.ETA
}

// progressBar draws a rounded bar, frac of it filled.
func progressBar(gtx layout.Context, width int, height unit.Dp, frac float32, fill color.NRGBA) layout.Dimensions {
	h := gtx.Dp(height)
	r := h / 2
	paint.FillShape(gtx.Ops, colTrack, clip.UniformRRect(image.Rect(0, 0, width, h), r).Op(gtx.Ops))
	if w := int(float32(width) * min(max(frac, 0), 1)); w > 0 {
		paint.FillShape(gtx.Ops, fill, clip.UniformRRect(image.Rect(0, 0, max(w, h), h), r).Op(gtx.Ops))
	}
	return layout.Dimensions{Size: image.Pt(width, h)}
}

// downloadPlaylist is "Playlist  3 of 12" with a thin bar.
func (u *UI) downloadPlaylist(gtx layout.Context) layout.Dimensions {
	d := &u.download
	width := gtx.Constraints.Max.X
	st := textStyle{Size: 12, Color: colSecondary}
	var vs vstack
	vs.add(gtx, func(gtx layout.Context) layout.Dimensions {
		l := label(gtx, u.shaper, st, "Playlist")
		m := op.Record(gtx.Ops)
		r := label(gtx, u.shaper, st, fmt.Sprintf("%d of %d", d.index, d.count))
		call := m.Stop()
		off := op.Offset(image.Pt(width-r.Size.X, 0)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		return layout.Dimensions{Size: image.Pt(width, l.Size.Y)}
	})
	vs.y += gtx.Dp(8)
	done := float32(max(d.index-1, 0))
	if d.hasProg {
		done += d.prog.Fraction()
	}
	if d.state == dlDone {
		done = float32(d.count)
	}
	vs.add(gtx, func(gtx layout.Context) layout.Dimensions {
		return progressBar(gtx, width, 4, done/float32(d.count), colMuted)
	})
	return layout.Dimensions{Size: image.Pt(width, vs.y)}
}

// outputBox is yt-dlp's output in a box, h high, with a head line that
// hides or shows it. The text can be selected and copied; new lines
// scroll it to the end unless it was scrolled up.
func (u *UI) outputBox(gtx layout.Context, width, h int) layout.Dimensions {
	d := &u.download
	size := image.Pt(width, h)
	r := gtx.Dp(6)
	line := gtx.Dp(1)
	paint.FillShape(gtx.Ops, colBoxLine, clip.UniformRRect(image.Rectangle{Max: size}, r).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colBackground, clip.UniformRRect(image.Rect(line, line, width-line, h-line), r-line).Op(gtx.Ops))

	// The head line.
	headH := gtx.Dp(30)
	head := image.Rect(line, line, width-line, headH)
	paint.FillShape(gtx.Ops, colBoxHead, clip.UniformRRect(head, r-line).Op(gtx.Ops))
	if !d.hideOut {
		paint.FillShape(gtx.Ops, colBoxLine, clip.Rect{Min: image.Pt(line, headH-line), Max: image.Pt(width-line, headH)}.Op())
	}
	hgtx := gtx
	hgtx.Constraints = layout.Constraints{Max: image.Pt(width-2*gtx.Dp(12), headH)}
	m := op.Record(gtx.Ops)
	text := "Hide Output"
	if d.hideOut {
		text = "Show Output"
	}
	hot := d.output.hot(gtx, &u.kb)
	labelCol := colSecondary
	if hot {
		labelCol = u.accent
	}
	hd := flow(hgtx, 16, 0,
		func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: labelCol, Tracking: 1}, "OUTPUT · yt-dlp")
		},
		u.hint(6, func(gtx layout.Context) layout.Dimensions {
			return drawKeycap(gtx, u.shaper, capSmall, "O", d.output.down(&u.kb))
		}, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: labelCol}, text)
		}),
		func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted}, "Ctrl+C copies selected text")
		},
	)
	call := m.Stop()
	off := op.Offset(image.Pt(gtx.Dp(12), (headH-min(hd.Size.Y, headH))/2)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()
	hoff := op.Offset(head.Min).Push(gtx.Ops)
	d.output.add(gtx, head.Size())
	hoff.Pop()
	if d.hideOut {
		return layout.Dimensions{Size: image.Pt(width, headH)}
	}

	// The text, scrolled within the box.
	pad := image.Pt(gtx.Dp(12), gtx.Dp(8))
	body := image.Rect(line, headH, width-line, h-line)
	inner := body
	inner.Min = inner.Min.Add(image.Pt(pad.X, 0))
	inner.Max.X -= pad.X
	if t := strings.Join(d.lines, "\n"); t != d.logText {
		d.logText = t
		d.log.SetText(t)
	}
	tgtx := gtx
	tgtx.Constraints = layout.Constraints{Max: image.Pt(max(inner.Dx(), 0), 1<<24)}
	m = op.Record(gtx.Ops)
	tm := op.Record(gtx.Ops)
	paint.ColorOp{Color: colMuted}.Add(gtx.Ops)
	textMat := tm.Stop()
	sm := op.Record(gtx.Ops)
	paint.ColorOp{Color: u.accentSelection()}.Add(gtx.Ops)
	selMat := sm.Stop()
	d.log.LineHeight, d.log.LineHeightScale = 23, 1
	td := d.log.Layout(tgtx, u.shaper, font.Font{Typeface: typeface}, 12, textMat, selMat)
	textCall := m.Stop()

	// Scrolled to the end, whole lines show: the first one at the top.
	// Lines are lineH apart, not rounded to pixels.
	lineH := max(float32(d.log.LineHeight)*gtx.Metric.PxPerSp, 1)
	lines := int(float32(td.Size.Y)/lineH + 0.5)
	fit := max(int(float32(inner.Dy()-2*pad.Y)/lineH), 1)
	maxOff := int(float32(max(lines-fit, 0))*lineH + 0.5)
	// Scrolled text stays clear of the head line and the bottom edge.
	vis := body
	vis.Min.Y += pad.Y
	vis.Max.Y -= pad.Y
	area := clip.Rect(vis).Push(gtx.Ops)
	delta := d.logScroll.Update(gtx.Metric, gtx.Source, gtx.Now, gesture.Vertical,
		pointer.ScrollRange{}, pointer.ScrollRange{Min: -d.logOff, Max: maxOff - d.logOff})
	if delta != 0 {
		d.logOff += delta
		d.logFollow = d.logOff >= maxOff
	}
	if d.logFollow {
		d.logOff = maxOff
	}
	d.logOff = min(max(d.logOff, 0), maxOff)
	d.logScroll.Add(gtx.Ops)
	toff := op.Offset(image.Pt(inner.Min.X, inner.Min.Y+pad.Y-d.logOff)).Push(gtx.Ops)
	textCall.Add(gtx.Ops)
	toff.Pop()
	area.Pop()
	return layout.Dimensions{Size: size}
}

// accentSelection is the selection color in the output box.
func (u *UI) accentSelection() color.NRGBA {
	c := u.accent
	c.A = 0x66
	return c
}

// downloadFooter: while yt-dlp runs, Cancel Download and Open Download
// Directory; afterwards the directory and "any key continues".
func (u *UI) downloadFooter(gtx layout.Context) layout.Dimensions {
	d := &u.download
	dir := func(gtx layout.Context) layout.Dimensions {
		return u.rowOutdent(gtx, &d.openDir, rowStyle{keys: []string{"D"}, label: "Open Download Directory..."})
	}
	if d.state != dlRunning {
		return flow(gtx, 18, 8, dir, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 12, Color: colMuted}, "Press any key to continue")
		})
	}
	return flow(gtx, 16, 8, u.cancelBox, dir)
}

// cancelBox is "hold [Esc] Cancel Download" in an outlined box that fills
// while Esc is held. A click asks for a second one within 3 s.
func (u *UI) cancelBox(gtx layout.Context) layout.Dimensions {
	d := &u.download
	confirm := !d.confirmAt.IsZero() && gtx.Now.Sub(d.confirmAt) < confirmFor
	text, col, border := "Cancel Download", colText, colCancelLine
	switch {
	case !d.closeAt.IsZero() && gtx.Now.Sub(d.closeAt) < confirmFor:
		text, col, border = "Close again to cancel and quit", colError, colError
	case confirm:
		text, col, border = "Click again to cancel", colError, colError
	case d.cancelBtn.hot(gtx, &u.kb):
		border = u.accent
	}
	held := u.kb.holding(&d.cancelKey) != nil
	hold := u.holdTime()
	parts := []layout.Widget{}
	if hold > 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colSecondary}, "hold")
		})
	}
	parts = append(parts,
		func(gtx layout.Context) layout.Dimensions {
			return drawKeycap(gtx, u.shaper, capNormal, "Esc", held || d.cancelBtn.down(&u.kb))
		},
		func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 13, Color: col}, text)
		})
	if held && hold > 0 {
		p := u.kb.progress(&d.cancelKey, gtx.Now)
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colSecondary},
				fmt.Sprintf("%.1f / %d s", p*float32(hold.Seconds()), int(hold.Seconds())))
		})
	}
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	cd := u.hint(10, parts...)(cgtx)
	content := m.Stop()

	padX := gtx.Dp(14)
	size := image.Pt(cd.Size.X+2*padX, gtx.Dp(38))
	r := gtx.Dp(4)
	bw := max(gtx.Dp(1.5), 1)
	paint.FillShape(gtx.Ops, border, clip.UniformRRect(image.Rectangle{Max: size}, r).Op(gtx.Ops))
	paint.FillShape(gtx.Ops, colBackground, clip.UniformRRect(image.Rect(bw, bw, size.X-bw, size.Y-bw), r-bw).Op(gtx.Ops))
	if held && hold > 0 {
		w := int(float32(size.X) * u.kb.progress(&d.cancelKey, gtx.Now))
		paint.FillShape(gtx.Ops, colHoldFill, clip.UniformRRect(image.Rect(0, 0, w, size.Y), r).Op(gtx.Ops))
	}
	off := op.Offset(image.Pt(padX, (size.Y-cd.Size.Y)/2)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	off.Pop()
	d.cancelBtn.add(gtx, size)
	return layout.Dimensions{Size: size}
}

// DemoDownload shows the download screen with a made-up playlist download
// in progress, for screenshots (cmd/uisnap).
func (u *UI) DemoDownload() {
	sh := &dlShared{done: make(chan struct{})}
	for _, l := range []string{
		"[youtube:tab] Extracting URL: https://www.youtube.com/playlist?list=PL…",
		"[download] Downloading playlist: Best of 80s",
		"[download] Downloading item 3 of 12",
		"[youtube] dQw4w9WgXcQ: Downloading webpage",
		"[info] dQw4w9WgXcQ: Downloading 1 format(s): 251",
		"[info] Downloading video thumbnail 41 ...",
		"[info] Video Thumbnail 41 does not exist",
		"[info] Writing video thumbnail 40 to: C:\\Users\\asdf\\Downloads\\ytBATCH\\Best of 80s\\03 - Rick Astley - Never Gonna Give You Up.webp",
		"[download] Destination: C:\\Users\\asdf\\Downloads\\ytBATCH\\Best of 80s\\03 - Rick Astley - Never Gonna Give You Up.webm",
	} {
		sh.add(ytdlp.Event{Line: l})
	}
	sh.add(ytdlp.Event{Title: "Rick Astley - Never Gonna Give You Up", Phase: "Downloading"})
	sh.add(ytdlp.ParseLine("[ytbatch] downloading|2306867|3565158|NA|1258291|3|12| 64.7%|   3.40MiB|   1.20MiB/s|00:01"))
	u.download = download{
		req:    ytdlp.Request{Link: "https://www.youtube.com/playlist?list=PL…", Audio: true, Format: "mp3", Playlist: true, Dir: u.downloadDir()},
		shared: sh, logFollow: true, cancel: func() {},
	}
	u.show(scrDownloadAudio)
}
