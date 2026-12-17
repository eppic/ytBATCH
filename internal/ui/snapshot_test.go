package ui

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/eppic/ytBATCH/internal/ytdlp"
)

// snapshot draws a component sheet headless. With UI_SNAPSHOT_DIR set it
// saves a PNG there for comparing with the design; otherwise it only checks
// that drawing works.
func snapshot(t *testing.T, name string, w, h int, scale float32, draw func(gtx layout.Context, sh *text.Shaper)) {
	t.Helper()
	sh := newShaper()
	snapshotFrames(t, name, w, h, scale, 1, func(gtx layout.Context, _ int) { draw(gtx, sh) })
}

// snapshotFrames runs frames through an input router before it saves the
// last one, so focus and other state from earlier frames shows.
func snapshotFrames(t *testing.T, name string, w, h int, scale float32, frames int, draw func(gtx layout.Context, frame int)) {
	t.Helper()
	size := image.Pt(int(float32(w)*scale), int(float32(h)*scale))
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		t.Skipf("no headless GPU: %v", err)
	}
	defer win.Release()
	var r input.Router
	var ops op.Ops
	for i := 0; i < frames; i++ {
		ops.Reset()
		gtx := layout.Context{
			Ops:         &ops,
			Source:      r.Source(),
			Metric:      unit.Metric{PxPerDp: scale, PxPerSp: scale},
			Constraints: layout.Exact(size),
			Now:         time.Now(),
		}
		paint.Fill(gtx.Ops, colBackground)
		draw(gtx, i)
		r.Frame(&ops)
	}
	if err := win.Frame(&ops); err != nil {
		t.Fatal(err)
	}
	dir := os.Getenv("UI_SNAPSHOT_DIR")
	if dir == "" {
		return
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// at draws w at (x, y) dp.
func at(gtx layout.Context, x, y unit.Dp, w layout.Widget) {
	defer op.Offset(image.Pt(gtx.Dp(x), gtx.Dp(y))).Push(gtx.Ops).Pop()
	gtx.Constraints.Min = image.Point{}
	w(gtx)
}

func TestKeycapSheet(t *testing.T) {
	snapshot(t, "keycaps", 640, 200, 3, func(gtx layout.Context, sh *text.Shaper) {
		cap := func(name string, cs capSize, down bool) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions { return drawKeycap(gtx, sh, cs, name, down) }
		}
		enter := func(cs capSize, iso, down bool) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions { return drawEnterCap(gtx, sh, cs, iso, down) }
		}
		at(gtx, 20, 20, cap("T", capNormal, false))
		at(gtx, 60, 20, cap("T", capNormal, true))
		at(gtx, 100, 20, cap("Alt", capNormal, false))
		at(gtx, 150, 20, cap("Esc", capNormal, false))
		at(gtx, 200, 20, cap("Space", capNormal, false))
		at(gtx, 270, 20, cap("↑", capNormal, false))
		at(gtx, 300, 20, cap("↓", capNormal, false))
		at(gtx, 340, 20, cap("Enter", capNormal, false))
		at(gtx, 420, 16, enter(capNormal, true, false))
		at(gtx, 470, 16, enter(capNormal, true, true))

		at(gtx, 20, 70, cap("P", capSmall, false))
		at(gtx, 50, 70, cap("Space", capSmall, false))
		at(gtx, 110, 68, enter(capSmall, true, false))

		// On the yellow banner the shadow is visible.
		paint.FillShape(gtx.Ops, rgb(0xF2E600), clip.Rect(image.Rect(0, gtx.Dp(110), gtx.Dp(640), gtx.Dp(170))).Op())
		at(gtx, 20, 125, cap("U", capNormal, false))
		at(gtx, 60, 125, cap("N", capNormal, false))
		at(gtx, 100, 125, cap("U", capNormal, true))
	})
}

func TestRowSheet(t *testing.T) {
	u := New(func(system.Action) {})
	u.isoEnter = true
	var enter, audio, video, list, format, playlist, prefs press
	snapshotFrames(t, "rows", 640, 330, 2, 2, func(gtx layout.Context, frame int) {
		if frame == 0 {
			gtx.Execute(key.FocusCmd{Tag: &video})
		}
		for _, p := range []*press{&enter, &audio, &video, &list, &format, &playlist, &prefs} {
			p.update(gtx, &u.kb)
		}
		u.kb.held = []heldKey{{p: &prefs, name: "P"}} // shows the held-down state
		row := func(p *press, st rowStyle) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions { return u.row(gtx, p, st) }
		}
		at(gtx, 30, 20, row(&enter, rowStyle{keys: []string{keyEnter}, label: "Action Menu..."}))
		at(gtx, 30, 70, row(&audio, rowStyle{keys: []string{"Alt", "A"}, label: "Audio", detail: "mp3", labelMin: 76}))
		at(gtx, 30, 106, row(&video, rowStyle{keys: []string{"Alt", "V"}, label: "Video", detail: "mp4", labelMin: 76}))
		at(gtx, 30, 142, row(&list, rowStyle{keys: []string{"Alt", "L"}, label: "List All...", labelMin: 76, dimmed: true}))
		fixed := func(w unit.Dp, wd layout.Widget) layout.Widget {
			return func(gtx layout.Context) layout.Dimensions {
				gtx.Constraints.Max.X = gtx.Dp(w)
				return wd(gtx)
			}
		}
		at(gtx, 30, 190, fixed(320, row(&format, rowStyle{keys: []string{"F"}, label: "Change Format...", value: "FALSE", fill: true})))
		at(gtx, 30, 226, fixed(320, row(&playlist, rowStyle{keys: []string{"P"}, label: "Playlist", value: "TRUE", valueOn: true, fill: true})))
		at(gtx, 30, 270, row(&prefs, rowStyle{keys: []string{"P"}, label: "Preferences..."}))
	})
}

// TestHomeSheet draws Home as in the design's Main artboard: a pasted link
// with the notice, a focused row, and the small window that scrolls.
func TestHomeSheet(t *testing.T) {
	for _, tt := range []struct {
		name  string
		w, h  int
		scale float32
		zoom  int
	}{
		{"home", 880, 600, 1, 0},
		{"home-150", 880, 600, 1.5, 0},
		{"home-small", 560, 575, 1, 0},
		{"home-narrow", 400, 320, 1, 0},
		{"home-tiny", 300, 240, 1, 0},
		{"home-zoom-125", 700, 650, 1, 2},
		{"home-zoom-80", 448, 422, 1, -2},
	} {
		u := New(func(system.Action) {})
		u.isoEnter = true
		u.zoom.level = tt.zoom
		if tt.zoom != 0 {
			u.zoom.shownAt = time.Now() // the box with the zoom level
		}
		snapshotFrames(t, tt.name, tt.w, tt.h, tt.scale, 3, func(gtx layout.Context, frame int) {
			f := &u.home.field
			switch frame {
			case 0:
				f.editor.SetText(testLink + "&list=PL8aB3")
				f.editor.SetCaret(f.editor.Len(), 0)
				f.setNotice("Link pasted from clipboard", false, gtx.Now.Add(-noticeFlash))
				if tt.w < 880 {
					f.editor.SetText("youtube watch dQw4w9WgXcQ")
					f.setNotice(invalidSayings[12], true, gtx.Now.Add(-errorFlash))
				}
			case 1:
				if tt.name == "home" || tt.name == "home-small" {
					gtx.Execute(key.FocusCmd{Tag: &u.home.video})
				}
			}
			u.Layout(gtx)
		})
	}
}

// TestActionSheet draws the action menu as in the design's Action artboard:
// plain, with options set and a focused row, and in small windows.
func TestActionSheet(t *testing.T) {
	for _, tt := range []struct {
		name    string
		w, h    int
		scale   float32
		options bool
	}{
		{"action", 880, 600, 1, false},
		{"action-options", 880, 600, 1, true},
		{"action-150", 880, 600, 1.5, true},
		{"action-small", 560, 575, 1, true},
		{"action-narrow", 400, 320, 1, true},
	} {
		u := New(func(system.Action) {})
		u.openAction(testLink + "&list=PL8aB3")
		if tt.options {
			a := &u.action
			a.changeFormat, a.subsOn, a.cookiesOn = true, true, true
			a.customOpts = "--embed-chapters --sponsorblock-remove all"
		}
		snapshotFrames(t, tt.name, tt.w, tt.h, tt.scale, 3, func(gtx layout.Context, frame int) {
			if frame == 1 && tt.options {
				gtx.Execute(key.FocusCmd{Tag: &u.action.subs})
			}
			u.Layout(gtx)
		})
	}
}

// TestPrefsSheet draws Preferences as in the design's artboard, which is
// 720 high, and in the default and the smallest window.
func TestPrefsSheet(t *testing.T) {
	for _, tt := range []struct {
		name  string
		w, h  int
		scale float32
	}{
		{"prefs", 880, 720, 1},
		{"prefs-600", 880, 600, 1},
		{"prefs-150", 880, 720, 1.5},
		{"prefs-small", 560, 575, 1},
	} {
		u := New(func(system.Action) {})
		u.show(scrPreferences)
		snapshotFrames(t, tt.name, tt.w, tt.h, tt.scale, 3, func(gtx layout.Context, frame int) {
			if frame == 1 {
				gtx.Execute(key.FocusCmd{Tag: &u.prefs.openAfter})
			}
			u.Layout(gtx)
		})
	}
	// Scrolled to the end of the left column, with the scroll bar showing.
	u := New(func(system.Action) {})
	u.show(scrPreferences)
	snapshotFrames(t, "prefs-scrolled", 560, 575, 1, 4, func(gtx layout.Context, frame int) {
		if frame == 1 {
			gtx.Execute(key.FocusCmd{Tag: &u.prefs.openGitHub})
		}
		u.Layout(gtx)
	})
	u = New(func(system.Action) {})
	u.st.s.RememberWindowPosition = false
	u.show(scrRemember)
	snapshotFrames(t, "remember", 880, 600, 1, 3, func(gtx layout.Context, frame int) {
		if frame == 1 {
			gtx.Execute(key.FocusCmd{Tag: &u.remember.size})
		}
		u.Layout(gtx)
	})
}

func TestSnapshotListAll(t *testing.T) {
	info := testInfo(t)
	list := func(state listState, pick string) *UI {
		u := New(func(system.Action) {})
		u.listAll = listAll{link: testLink, sel: -1, from: scrAction, field: widget.Editor{SingleLine: true}}
		switch state {
		case listReady:
			u.listAll.setInfo(info)
			for i, r := range u.listAll.rows {
				if r.f.ID == pick {
					u.listAll.pick(i)
				}
			}
		case listFailed:
			u.listAll.state, u.listAll.err = listFailed, "[youtube] dQw4w9WgXcQ: Video unavailable. This video is not available"
		}
		u.show(scrListAll)
		return u
	}
	for _, c := range []struct {
		name string
		u    *UI
		w, h int
	}{
		{"list-all", list(listReady, "137"), 880, 600},
		{"list-all-small", list(listReady, "251"), 560, 575},
		{"list-all-loading", list(listLoading, ""), 880, 600},
		{"list-all-failed", list(listFailed, ""), 560, 575},
	} {
		snapshotFrames(t, c.name, c.w, c.h, 1, 3, func(gtx layout.Context, frame int) {
			c.u.Layout(gtx)
		})
	}
}

// TestBannerSheet draws Home with each state of the update banner, as in
// the design's Banners artboard, and in small windows.
func TestBannerSheet(t *testing.T) {
	for _, tt := range []struct {
		name  string
		w, h  int
		scale float32
		kind  bannerKind
		held  bool
		focus func(b *banner) *press
	}{
		{"banner-available", 880, 600, 1, bannerAvailable, false, nil},
		{"banner-held", 880, 600, 1, bannerAvailable, true, nil},
		{"banner-focus-update", 880, 600, 1, bannerAvailable, false, func(b *banner) *press { return &b.update }},
		{"banner-focus-dismiss", 880, 600, 1, bannerAvailable, false, func(b *banner) *press { return &b.dismiss }},
		{"banner-focus-stop", 880, 600, 1, bannerUpdating, false, func(b *banner) *press { return &b.stop }},
		{"banner-focus-retry", 880, 600, 1, bannerFailed, false, func(b *banner) *press { return &b.retry }},
		{"banner-updating", 880, 600, 1, bannerUpdating, false, nil},
		{"banner-tools", 880, 600, 1, bannerTools, false, nil},
		{"banner-failed", 880, 600, 1, bannerFailed, false, nil},
		{"banner-checking", 880, 600, 1, bannerChecking, false, nil},
		{"banner-150", 880, 600, 1.5, bannerAvailable, false, nil},
		{"banner-small", 560, 575, 1, bannerAvailable, false, nil},
		{"banner-small-failed", 560, 575, 1, bannerFailed, false, nil},
		{"banner-narrow", 400, 320, 1, bannerAvailable, false, nil},
	} {
		u := New(func(system.Action) {})
		u.isoEnter = true
		b := &u.banner
		b.kind, b.version = tt.kind, "3.0.1"
		b.tools, b.err = "yt-dlp 2026.12.10 · ffmpeg · deno", "no internet connection"
		now := time.Now()
		b.since = now.Add(-3100 * time.Millisecond) // updating: 62 %
		if tt.held {
			u.kb.press(&b.update, "U", 2*time.Second, now.Add(-1200*time.Millisecond))
		}
		snapshotFrames(t, tt.name, tt.w, tt.h, tt.scale, 3, func(gtx layout.Context, frame int) {
			if frame == 0 {
				u.home.field.editor.SetText(testLink)
				u.home.field.editor.SetCaret(u.home.field.editor.Len(), 0)
			}
			if frame == 1 && tt.focus != nil {
				gtx.Execute(key.FocusCmd{Tag: tt.focus(b)})
			}
			u.Layout(gtx)
		})
	}
}

// TestA9Sheet draws the screens without an artboard: menus, messages,
// prompts and the installer.
func TestA9Sheet(t *testing.T) {
	for _, tt := range []struct {
		name string
		w, h int
		open func(u *UI)
	}{
		{"a9-audio-format", 880, 600, func(u *UI) {
			u.openFormatMenu(pendingDownload{link: testLink, audio: true, from: scrAction})
		}},
		{"a9-video-format-small", 560, 575, func(u *UI) {
			u.openFormatMenu(pendingDownload{link: testLink, from: scrAction})
		}},
		{"a9-default-formats", 880, 600, func(u *UI) { u.openDefaultFormats(0) }},
		{"a9-default-audio", 880, 600, func(u *UI) { u.openDefaultFormat(true) }},
		{"a9-language", 880, 600, func(u *UI) { u.openLanguage() }},
		{"a9-cookies", 880, 600, func(u *UI) { u.cookiesMissing(scrAction) }},
		{"playlist-off", 880, 600, func(u *UI) {
			u.download = download{req: ytdlp.Request{Link: testLink, Audio: true}, from: scrAction}
			u.playlistOff()
		}},
		{"a9-custom-options", 880, 600, func(u *UI) {
			u.action = action{link: testLink, customOpts: "--embed-chapters"}
			u.openCustomOptions()
			u.prompt.notice = `"-f" is set by the menu: use Change Format or List All.`
		}},
		{"a9-custom-options-small", 560, 575, func(u *UI) {
			u.action = action{link: testLink}
			u.openCustomOptions()
		}},
		{"a9-output-path", 880, 600, func(u *UI) { u.openOutputPath() }},
		{"b2-migrated", 880, 600, func(u *UI) { u.showMigrated("2.9.3") }},
		{"b2-migrated-small", 560, 575, func(u *UI) { u.showMigrated("2.9.3") }},
		{"a9-install", 880, 600, func(u *UI) {
			u.StartSetup(SetupInstall)
			u.setup.start = time.Now().Add(-2200 * time.Millisecond) // yt-dlp at about half
		}},
		{"a9-uninstall", 880, 600, func(u *UI) { u.StartSetup(SetupUninstall) }},
		{"a9-uninstalled", 880, 600, func(u *UI) {
			u.setup = setup{uninstall: true, steps: uninstallSteps, start: time.Now().Add(-time.Minute)}
			u.show(scrSetup)
		}},
		{"a9-download-failed", 880, 600, func(u *UI) {
			u.DemoDownload()
			u.download.state, u.download.phase = dlFailed, "Failed"
			u.download.err = "[youtube] dQw4w9WgXcQ: Unable to download webpage: <urlopen error [Errno 11001] getaddrinfo failed> (caused by URLError(gaierror(11001, 'getaddrinfo failed')))"
		}},
	} {
		u := New(func(system.Action) {})
		u.isoEnter = true
		snapshotFrames(t, tt.name, tt.w, tt.h, 1, 3, func(gtx layout.Context, frame int) {
			if frame == 0 {
				tt.open(u)
			}
			u.Layout(gtx)
		})
	}
}
