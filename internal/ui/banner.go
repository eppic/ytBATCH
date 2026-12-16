package ui

import (
	"fmt"
	"image"
	"image/color"
	"slices"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
)

// The update banner at the bottom of Home (ui/design.md section 5,
// features/updates.md). It shows what the update check found: a new
// ytBATCH (hold Alt+U to update, Dismiss hides it until the next check),
// the update in progress (× stops it), tools that were updated, or a failed
// check. Only Preferences switches it off for good. It never
// shows on other screens; a finding waits there until Home comes back.
//
// Phase A: the check and the update are made up (fakeCheck, fakeUpdateFor).
// Phase B puts the background check process and the self-updater behind
// the same states.

type bannerKind int

const (
	bannerNone      bannerKind = iota
	bannerAvailable            // a new ytBATCH: hold Alt+U Update, Dismiss
	bannerUpdating             // ytBATCH updates itself, then restarts; × stops it
	bannerTools                // tools were updated: info, ×, gone after toolsBannerFor
	bannerFailed               // the check failed: Alt+U Retry, ×
	bannerChecking             // a check the user asked for is running
)

const (
	toolsBannerFor = 6 * time.Second
	fakeUpdateFor  = 5 * time.Second         // phase A: the made-up download of the update
	restartAfter   = 1500 * time.Millisecond // phase A: "restarting" shows this long
)

var (
	colBannerSub      = color.NRGBA{A: 0xBF}                   // black at 75 %
	colBannerFill     = color.NRGBA{A: 0x38}                   // the Update box while U is held
	colBannerFillHot  = color.NRGBA{R: 0xF2, G: 0xE6, A: 0x50} // the same on the inverted (hot) box
	colBannerPlusHot  = color.NRGBA{R: 0xF2, G: 0xE6, A: 0x99}
	colBannerTrack    = color.NRGBA{A: 0x2E} // the update progress bar's track
	colBannerPlus     = color.NRGBA{A: 0x99}
	colQuietBar       = rgb(0x141414)
	colQuietLine      = rgb(0x2A2A2A)
	colQuietButton    = rgb(0x555555)
	colQuietButtonHot = rgb(0x2E2E2E)
)

// checkResult is what an update check found.
type checkResult struct {
	version string // a newer ytBATCH, or ""
	tools   string // the tools it updated, e.g. "yt-dlp 2026.12.10 · ffmpeg", or ""
	err     string // why the check failed, or ""
}

// checkUpdates checks for a newer ytBATCH and updates the tools; n counts
// the checks of this session. Replaced in tests.
var checkUpdates = fakeCheck

// fakeCheck stands in for the real check until phase B. Its answers take
// turns, so all banner states can be tried: a new version, tools updated,
// no internet, all up to date.
func fakeCheck(n int) checkResult {
	time.Sleep(1500 * time.Millisecond)
	switch n % 4 {
	case 0:
		return checkResult{version: "3.0.1"}
	case 1:
		return checkResult{tools: "yt-dlp 2026.12.10 · ffmpeg · deno"}
	case 2:
		return checkResult{err: "no internet connection"}
	}
	return checkResult{}
}

// banner is the update check's state and the banner's buttons.
type banner struct {
	kind    bannerKind
	version string    // available, updating: the new ytBATCH
	tools   string    // tools: what was updated
	err     string    // failed: why
	since   time.Time // updating: when it started; tools: when Home first showed it

	checking  bool
	checks    int
	results   chan checkResult
	lastCheck time.Time // zero: never
	last      string    // what the last check found, for Preferences

	now    time.Time // the frame's time, from tickBanner
	height int       // drawn height in the last frame, for the tests

	update  press // hold Alt+U; the mouse clicks once
	dismiss press // hides the banner until the next check; no key (user, 2026-12-16)
	stop    press // × while updating: stops the update
	retry   press // Alt+U
	close   press // ×
}

// StartUpdateCheck runs the check at start, if the settings ask for it.
func (u *UI) StartUpdateCheck() {
	if u.st.s.CheckUpdatesOnStartup {
		u.checkForUpdates(false)
	}
}

// checkForUpdates starts a check in the background. A check the user asked
// for (manual) shows "Checking…" on the banner.
func (u *UI) checkForUpdates(manual bool) {
	b := &u.banner
	if b.checking || b.kind == bannerUpdating {
		return
	}
	b.checking = true
	if manual {
		b.kind = bannerChecking
	}
	n := b.checks
	b.checks++
	ch := make(chan checkResult, 1)
	b.results = ch
	wake := u.wake
	go func() {
		ch <- checkUpdates(n)
		if wake != nil {
			wake()
		}
	}()
}

// tickBanner takes the result of a running check and moves the banner on
// with the time. It runs every frame, on every screen.
func (u *UI) tickBanner(now time.Time) {
	b := &u.banner
	b.now = now
	if b.checking {
		select {
		case r := <-b.results:
			b.checking = false
			u.checkDone(r, now)
		default:
		}
	}
	switch b.kind {
	case bannerUpdating:
		// Phase B restarts ytBATCH here.
		if now.Sub(b.since) >= fakeUpdateFor+restartAfter {
			b.kind = bannerNone
		}
	case bannerTools:
		// The time runs from when Home first showed it (updateBanner).
		if !b.since.IsZero() && now.Sub(b.since) >= toolsBannerFor {
			b.kind = bannerNone
		}
	}
}

// checkDone puts the result of a check on the banner.
func (u *UI) checkDone(r checkResult, now time.Time) {
	b := &u.banner
	b.lastCheck = now
	b.kind, b.since = bannerNone, time.Time{}
	switch {
	case r.err != "":
		b.kind, b.err = bannerFailed, r.err
		b.last = "failed, " + r.err
	case r.version != "":
		b.kind, b.version = bannerAvailable, r.version
		b.last = "ytBATCH " + r.version + " available"
	case r.tools != "":
		b.kind, b.tools = bannerTools, r.tools
		b.last = "tools updated"
	default:
		b.last = "all up to date"
	}
}

// lastCheckText is the hint under "Check for Updates now..." in Preferences.
func (b *banner) lastCheckText() string {
	switch {
	case b.checking:
		return "Checking…"
	case b.lastCheck.IsZero():
		return "Last check: never"
	}
	return "Last check " + b.lastCheck.Local().Format("15:04") + " · " + b.last
}

// bannerShown reports whether the banner is on screen: on Home, unless
// Preferences switched it off.
func (u *UI) bannerShown() bool {
	return u.cur == scrHome && u.st.s.ShowUpdateBanner && u.banner.kind != bannerNone
}

// bannerBindings are the banner's keys on Home: Alt+U, held to update, or
// Retry. The other buttons have no key; the arrow keys reach them.
func (u *UI) bannerBindings() []binding {
	if !u.bannerShown() {
		return nil
	}
	b := &u.banner
	switch b.kind {
	case bannerAvailable:
		return []binding{{key: "U", alt: true, hold: u.holdTime(), p: &b.update}}
	case bannerFailed:
		return []binding{{key: "U", alt: true, p: &b.retry}}
	}
	return nil
}

// bannerGrid is the banner's line in Home's arrow-key grid.
func (u *UI) bannerGrid() []event.Tag {
	if !u.bannerShown() {
		return nil
	}
	b := &u.banner
	switch b.kind {
	case bannerAvailable:
		return []event.Tag{&b.update, &b.dismiss}
	case bannerUpdating:
		if !b.restarting(b.now) {
			return []event.Tag{&b.stop}
		}
	case bannerTools:
		return []event.Tag{&b.close}
	case bannerFailed:
		return []event.Tag{&b.retry, &b.close}
	}
	return nil
}

// restarting reports whether the update is done and ytBATCH restarts; it
// can no longer be stopped then.
func (b *banner) restarting(now time.Time) bool {
	return b.kind == bannerUpdating && now.Sub(b.since) >= fakeUpdateFor
}

// updateBanner runs the banner's buttons. A button that had the focus and
// is gone now gives it back to the link field.
func (u *UI) updateBanner(gtx layout.Context) {
	b := &u.banner
	// Enter and Space on the focused Update button need holding too.
	b.update.hold = u.holdTime()
	for _, a := range []struct {
		p    *press
		kind bannerKind
		do   func()
	}{
		{&b.update, bannerAvailable, func() {
			b.kind, b.since = bannerUpdating, gtx.Now
			// Alt+U (or Enter) is still down, but its release no longer
			// reaches the banner: without this the box would show it as
			// held when the update is stopped.
			u.kb.forget(&b.update)
		}},
		{&b.dismiss, bannerAvailable, func() { b.kind = bannerNone }},
		{&b.stop, bannerUpdating, func() {
			// Phase B stops the download and keeps the running version.
			if !b.restarting(gtx.Now) {
				b.kind = bannerAvailable
			}
		}},
		{&b.retry, bannerFailed, func() { u.checkForUpdates(true) }},
		{&b.close, bannerNone, func() { b.kind = bannerNone }},
	} {
		if a.p.update(gtx, &u.kb) && u.bannerShown() && (a.kind == bannerNone || a.kind == b.kind) {
			a.do()
			// The keys of the new state were not read in this frame; a new
			// frame registers them, or their first press would be lost.
			gtx.Execute(op.InvalidateCmd{})
		}
	}
	if b.kind == bannerUpdating && u.cur == scrHome {
		gtx.Execute(op.InvalidateCmd{}) // the progress bar moves
	}
	if b.kind == bannerTools && u.bannerShown() {
		if b.since.IsZero() {
			b.since = gtx.Now
		}
		gtx.Execute(op.InvalidateCmd{At: b.since.Add(toolsBannerFor)})
	}
	grid := u.bannerGrid()
	for _, p := range []*press{&b.update, &b.dismiss, &b.stop, &b.retry, &b.close} {
		if gtx.Focused(p) && !slices.Contains(grid, event.Tag(p)) {
			u.home.field.focus(gtx)
		}
	}
}

// bannerLook is what the banner shows in its current state.
type bannerLook struct {
	quiet   bool   // dark gray instead of yellow (failed, checking)
	title   string // bold, first
	text    string // after the title, dimmed
	buttons []layout.Widget
}

func (u *UI) bannerLook(gtx layout.Context) bannerLook {
	b := &u.banner
	switch b.kind {
	case bannerAvailable:
		return bannerLook{title: "Update available", text: "ytBATCH " + b.version + " · restarts when done",
			buttons: []layout.Widget{u.bannerUpdateBox, u.bannerDismiss}}
	case bannerUpdating:
		p := min(float32(gtx.Now.Sub(b.since))/float32(fakeUpdateFor), 1)
		text := fmt.Sprintf("%s · %d%%", b.version, int(p*100))
		if p >= 1 {
			text = b.version + " · restarting"
		}
		lk := bannerLook{title: "Updating ytBATCH…", text: text,
			buttons: []layout.Widget{func(gtx layout.Context) layout.Dimensions { return u.bannerProgress(gtx, p) }}}
		if p < 1 {
			lk.buttons = append(lk.buttons, u.bannerClose(&b.stop, 32, 12, false))
		}
		return lk
	case bannerTools:
		return bannerLook{title: "Tools updated", text: b.tools,
			buttons: []layout.Widget{u.bannerClose(&b.close, 32, 12, false)}}
	case bannerFailed:
		return bannerLook{quiet: true, text: "Update check failed · " + b.err,
			buttons: []layout.Widget{u.bannerRetry, u.bannerClose(&b.close, 28, 11, true)}}
	case bannerChecking:
		return bannerLook{quiet: true, text: "Checking for updates…"}
	}
	return bannerLook{}
}

// layoutBanner draws the banner across the bottom of Home: the text on the
// left, the buttons on the right. If the window is too narrow for the text
// next to the buttons, the buttons go below it.
func (u *UI) layoutBanner(gtx layout.Context) layout.Dimensions {
	lk := u.bannerLook(gtx)
	width := gtx.Constraints.Max.X
	padL, padR, padY, minH := gtx.Dp(20), gtx.Dp(12), gtx.Dp(6), gtx.Dp(46)
	textSize, textCol, subCol := unit.Sp(13), colBackground, colBannerSub
	if lk.quiet {
		padY, minH = gtx.Dp(4), gtx.Dp(40)
		textSize, textCol, subCol = 12, colSecondary, colSecondary
	}
	gap := gtx.Dp(14)
	inner := max(width-padL-padR, 0)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(inner, 1<<20)}

	texts := func(gtx layout.Context) layout.Dimensions {
		var parts []layout.Widget
		if lk.title != "" {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return label(gtx, u.shaper, textStyle{Size: textSize, Weight: font.Bold, Color: textCol}, lk.title)
			})
		}
		if lk.text != "" {
			parts = append(parts, func(gtx layout.Context) layout.Dimensions {
				return label(gtx, u.shaper, textStyle{Size: textSize, Color: subCol}, lk.text)
			})
		}
		return flow(gtx, 8, 2, parts...)
	}

	m := op.Record(gtx.Ops)
	bd := flow(cgtx, 14, 6, lk.buttons...)
	btnCall := m.Stop()
	if len(lk.buttons) == 0 {
		bd.Size = image.Point{}
	}
	m = op.Record(gtx.Ops)
	natural := texts(cgtx)
	m.Stop()

	place := func(call op.CallOp, x, y int) {
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
	}
	var textCall op.CallOp
	var size image.Point
	var td layout.Dimensions
	avail := inner - bd.Size.X - gap
	if bd.Size.X == 0 || avail >= min(natural.Size.X, gtx.Dp(200)) {
		// One line: the text on the left, the buttons on the right.
		tgtx := cgtx
		tgtx.Constraints.Max.X = max(avail, 0)
		if bd.Size.X == 0 {
			tgtx.Constraints.Max.X = inner
		}
		m = op.Record(gtx.Ops)
		td = texts(tgtx)
		textCall = m.Stop()
		size = image.Pt(width, max(minH, max(td.Size.Y, bd.Size.Y)+2*padY))
		u.bannerBackground(gtx, size, lk.quiet)
		place(textCall, padL, (size.Y-td.Size.Y)/2)
		place(btnCall, width-padR-bd.Size.X, (size.Y-bd.Size.Y)/2)
	} else {
		// Narrow: the text, then the buttons below it.
		m = op.Record(gtx.Ops)
		td = texts(cgtx)
		textCall = m.Stop()
		pad := gtx.Dp(10)
		lineGap := gtx.Dp(6)
		size = image.Pt(width, pad+td.Size.Y+lineGap+bd.Size.Y+pad)
		u.bannerBackground(gtx, size, lk.quiet)
		place(textCall, padL, pad)
		place(btnCall, padL, pad+td.Size.Y+lineGap)
	}
	u.banner.height = size.Y
	return layout.Dimensions{Size: size}
}

func (u *UI) bannerBackground(gtx layout.Context, size image.Point, quiet bool) {
	if !quiet {
		paint.FillShape(gtx.Ops, colYellow, clip.Rect{Max: size}.Op())
		return
	}
	paint.FillShape(gtx.Ops, colQuietBar, clip.Rect{Max: size}.Op())
	paint.FillShape(gtx.Ops, colQuietLine, clip.Rect{Max: image.Pt(size.X, max(gtx.Dp(1), 1))}.Op())
}

// bannerCaps draws [Alt] + [k].
func (u *UI) bannerCaps(k string, down bool, plus color.NRGBA) layout.Widget {
	return u.hint(6,
		func(gtx layout.Context) layout.Dimensions {
			return drawKeycap(gtx, u.shaper, capNormal, "Alt", down)
		},
		func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 12, Color: plus}, "+")
		},
		func(gtx layout.Context) layout.Dimensions {
			return drawKeycap(gtx, u.shaper, capNormal, k, down)
		})
}

// bannerUpdateBox is "hold [Alt]+[U] Update" in an outlined box that fills
// while the keys are held. The mouse clicks it once.
func (u *UI) bannerUpdateBox(gtx layout.Context) layout.Dimensions {
	b := &u.banner
	h := u.kb.holding(&b.update)
	hold := u.holdTime()
	fg, plus := bannerInk(b.update.hot(gtx, &u.kb))
	var parts []layout.Widget
	if hold > 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: fg}, "hold")
		})
	}
	parts = append(parts,
		u.bannerCaps("U", b.update.down(&u.kb), plus),
		func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 13, Weight: font.SemiBold, Color: fg}, "Update")
		})
	var p float32
	if h != nil && h.holdFor > 0 {
		p = u.kb.progress(&b.update, gtx.Now)
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: fg},
				fmt.Sprintf("%.1f / %d s", p*float32(hold.Seconds()), int(hold.Seconds())))
		})
		gtx.Execute(op.InvalidateCmd{}) // the box fills
	}
	return u.bannerButton(gtx, &b.update, 36, 14, max(gtx.Dp(1.5), 1), colBackground, colBackground, p, parts)
}

// bannerInk is the text color and the "+" color of a button on the yellow
// banner: black, or yellow when it is inverted (hover, focus).
func bannerInk(hot bool) (fg, plus color.NRGBA) {
	if hot {
		return colYellow, colBannerPlusHot
	}
	return colBackground, colBannerPlus
}

// bannerDismiss is "Dismiss", underlined, without a key (user, 2026-12-16):
// it hides the banner until the next check. Switching it off for good is
// up to Preferences.
func (u *UI) bannerDismiss(gtx layout.Context) layout.Dimensions {
	b := &u.banner
	fg, _ := bannerInk(b.dismiss.hot(gtx, &u.kb))
	parts := []layout.Widget{
		func(gtx layout.Context) layout.Dimensions {
			d := label(gtx, u.shaper, textStyle{Size: 12, Color: fg}, "Dismiss")
			y := d.Size.Y - d.Baseline + gtx.Dp(2)
			paint.FillShape(gtx.Ops, fg, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(d.Size.X, y+max(gtx.Dp(1), 1))}.Op())
			return d
		},
	}
	return u.bannerButton(gtx, &b.dismiss, 36, 12, 0, colBackground, colBackground, 0, parts)
}

// bannerRetry is "[Alt]+[U] Retry" on the quiet bar.
func (u *UI) bannerRetry(gtx layout.Context) layout.Dimensions {
	b := &u.banner
	c := colText
	if b.retry.hot(gtx, &u.kb) {
		c = u.accent
	}
	parts := []layout.Widget{
		u.bannerCaps("U", b.retry.down(&u.kb), colMuted),
		func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 12, Color: c}, "Retry")
		},
	}
	return u.bannerButton(gtx, &b.retry, 30, 12, max(gtx.Dp(1), 1), colQuietButton, colQuietButtonHot, 0, parts)
}

// bannerButton draws parts side by side in a box of height h with an
// outline of width line (0: none), filled to fill (0 to 1) from the left.
// Hover and focus fill it with hot (black on the yellow banner, so the
// button shows inverted).
func (u *UI) bannerButton(gtx layout.Context, p *press, h, padX unit.Dp, line int, lineCol, hot color.NRGBA, fill float32, parts []layout.Widget) layout.Dimensions {
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	cd := u.hint(8, parts...)(cgtx)
	content := m.Stop()

	px := gtx.Dp(padX)
	size := image.Pt(cd.Size.X+2*px, max(gtx.Dp(h), cd.Size.Y))
	r := gtx.Dp(4)
	box := image.Rectangle{Max: size}
	if line > 0 {
		paint.FillShape(gtx.Ops, lineCol, clip.Stroke{Path: clip.UniformRRect(box.Inset(line/2), r).Path(gtx.Ops), Width: float32(line)}.Op())
	}
	if p.hot(gtx, &u.kb) {
		paint.FillShape(gtx.Ops, hot, clip.UniformRRect(box, r).Op(gtx.Ops))
	}
	if fill > 0 {
		fc := colBannerFill
		if p.hot(gtx, &u.kb) && hot == colBackground {
			fc = colBannerFillHot
		}
		paint.FillShape(gtx.Ops, fc, clip.UniformRRect(image.Rect(0, 0, int(float32(size.X)*fill), size.Y), r).Op(gtx.Ops))
	}
	off := op.Offset(image.Pt(px, (size.Y-cd.Size.Y)/2)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	off.Pop()
	p.add(gtx, size)
	return layout.Dimensions{Size: size}
}

// bannerClose is the × that closes the banner.
func (u *UI) bannerClose(p *press, box, icon unit.Dp, quiet bool) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		size := image.Pt(gtx.Dp(box), gtx.Dp(box))
		c, hot, hotC := colBackground, colBackground, colYellow
		if quiet {
			c, hot, hotC = colSecondary, colQuietButtonHot, u.accent
		}
		if p.hot(gtx, &u.kb) {
			paint.FillShape(gtx.Ops, hot, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(4)).Op(gtx.Ops))
			c = hotC
		}
		is := gtx.Dp(icon)
		off := op.Offset(image.Pt((size.X-is)/2, (size.Y-is)/2)).Push(gtx.Ops)
		drawIcon(gtx, iconCross, 12, icon, 1.5, c)
		off.Pop()
		p.add(gtx, size)
		return layout.Dimensions{Size: size}
	}
}

// bannerProgress is the small bar of "Updating ytBATCH…".
func (u *UI) bannerProgress(gtx layout.Context, p float32) layout.Dimensions {
	w := min(gtx.Dp(200), gtx.Constraints.Max.X/3)
	h := gtx.Dp(6)
	r := h / 2
	track := clip.UniformRRect(image.Rect(0, 0, w, h), r).Push(gtx.Ops)
	paint.Fill(gtx.Ops, colBannerTrack)
	paint.FillShape(gtx.Ops, colBackground, clip.Rect{Max: image.Pt(int(float32(w)*p), h)}.Op())
	track.Pop()
	return layout.Dimensions{Size: image.Pt(w, h)}
}
