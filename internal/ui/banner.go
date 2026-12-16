package ui

import (
	"fmt"
	"image"
	"image/color"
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
// ytBATCH (hold Alt+U to update, Alt+N hides it for this version), the
// update in progress, tools that were updated, or a failed check. It never
// shows on other screens; a finding waits there until Home comes back.
//
// Phase A: the check and the update are made up (fakeCheck, fakeUpdateFor).
// Phase B puts the background check process and the self-updater behind
// the same states.

type bannerKind int

const (
	bannerNone      bannerKind = iota
	bannerAvailable            // a new ytBATCH: hold Alt+U Update, Alt+N Don't show again
	bannerUpdating             // ytBATCH updates itself, then restarts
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
	colBannerSub      = color.NRGBA{A: 0xBF} // black at 75 %
	colBannerHot      = color.NRGBA{A: 0x14} // hover and focus on yellow
	colBannerFill     = color.NRGBA{A: 0x38} // the Update box while U is held
	colBannerTrack    = color.NRGBA{A: 0x2E} // the update progress bar's track
	colBannerPlus     = color.NRGBA{A: 0x99}
	colQuietBar       = rgb(0x141414)
	colQuietLine      = rgb(0x2A2A2A)
	colQuietButton    = rgb(0x555555)
	colQuietButtonHot = rgb(0x1C1C1C)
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
	manual    bool // the running check was asked for (Preferences, Retry)
	checks    int
	results   chan checkResult
	lastCheck time.Time // zero: never
	last      string    // what the last check found, for Preferences

	height int // drawn height in the last frame, for the tests

	update  press // hold Alt+U; the mouse clicks once
	dismiss press // Alt+N: don't show again for this version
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
// for (manual) shows "Checking…" on the banner and shows a version even if
// its banner was hidden with Don't show again.
func (u *UI) checkForUpdates(manual bool) {
	b := &u.banner
	if b.checking || b.kind == bannerUpdating {
		return
	}
	b.checking, b.manual = true, manual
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
		b.last = "ytBATCH " + r.version + " available"
		if b.manual || r.version != u.st.s.SkipUpdateVersion {
			b.kind, b.version = bannerAvailable, r.version
		}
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

// bannerBindings are the banner's keys on Home: Alt+U (held to update, or
// Retry) and Alt+N.
func (u *UI) bannerBindings() []binding {
	if !u.bannerShown() {
		return nil
	}
	b := &u.banner
	switch b.kind {
	case bannerAvailable:
		return []binding{
			{key: "U", alt: true, hold: u.holdTime(), p: &b.update},
			{key: "N", alt: true, p: &b.dismiss},
		}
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
	case bannerTools:
		return []event.Tag{&b.close}
	case bannerFailed:
		return []event.Tag{&b.retry, &b.close}
	}
	return nil
}

// updateBanner runs the banner's buttons. It reports whether one acted.
func (u *UI) updateBanner(gtx layout.Context) bool {
	b := &u.banner
	// Enter and Space on the focused Update button need holding too.
	b.update.hold = u.holdTime()
	acted := false
	for _, a := range []struct {
		p    *press
		kind bannerKind
		do   func()
	}{
		{&b.update, bannerAvailable, func() { b.kind, b.since = bannerUpdating, gtx.Now }},
		{&b.dismiss, bannerAvailable, func() {
			b.kind = bannerNone
			u.st.s.SkipUpdateVersion = b.version
			u.st.save()
		}},
		{&b.retry, bannerFailed, func() { u.checkForUpdates(true) }},
		{&b.close, bannerNone, func() { b.kind = bannerNone }},
	} {
		if a.p.update(gtx, &u.kb) && u.bannerShown() && (a.kind == bannerNone || a.kind == b.kind) {
			a.do()
			acted = true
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
	return acted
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
		return bannerLook{title: "Updating ytBATCH…", text: text,
			buttons: []layout.Widget{func(gtx layout.Context) layout.Dimensions { return u.bannerProgress(gtx, p) }}}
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
	if u.banner.kind == bannerUpdating {
		padR = padL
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
	var parts []layout.Widget
	if hold > 0 {
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colBackground}, "hold")
		})
	}
	parts = append(parts,
		u.bannerCaps("U", b.update.down(&u.kb), colBannerPlus),
		func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 13, Weight: font.SemiBold, Color: colBackground}, "Update")
		})
	var p float32
	if h != nil && h.holdFor > 0 {
		p = u.kb.progress(&b.update, gtx.Now)
		parts = append(parts, func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 11, Color: colBackground},
				fmt.Sprintf("%.1f / %d s", p*float32(hold.Seconds()), int(hold.Seconds())))
		})
		gtx.Execute(op.InvalidateCmd{}) // the box fills
	}
	return u.bannerButton(gtx, &b.update, 36, 14, max(gtx.Dp(1.5), 1), colBackground, colBannerHot, p, parts)
}

// bannerDismiss is "[Alt]+[N] Don't show again", underlined.
func (u *UI) bannerDismiss(gtx layout.Context) layout.Dimensions {
	b := &u.banner
	parts := []layout.Widget{
		u.bannerCaps("N", b.dismiss.down(&u.kb), colBannerPlus),
		func(gtx layout.Context) layout.Dimensions {
			d := label(gtx, u.shaper, textStyle{Size: 12, Color: colBackground}, "Don't show again")
			y := d.Size.Y - d.Baseline + gtx.Dp(2)
			paint.FillShape(gtx.Ops, colBackground, clip.Rect{Min: image.Pt(0, y), Max: image.Pt(d.Size.X, y+max(gtx.Dp(1), 1))}.Op())
			return d
		},
	}
	return u.bannerButton(gtx, &b.dismiss, 36, 8, 0, colBackground, colBannerHot, 0, parts)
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
// Hover and focus tint it with hot.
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
		paint.FillShape(gtx.Ops, colBannerFill, clip.UniformRRect(image.Rect(0, 0, int(float32(size.X)*fill), size.Y), r).Op(gtx.Ops))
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
		c, hot := colBackground, colBannerHot
		if quiet {
			c, hot = colSecondary, colQuietButtonHot
		}
		if p.hot(gtx, &u.kb) {
			paint.FillShape(gtx.Ops, hot, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(4)).Op(gtx.Ops))
			if quiet {
				c = u.accent
			}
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
