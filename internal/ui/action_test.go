package ui

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// toAction opens the action menu for testLink from Home.
func (h *uiHarness) toAction() {
	h.t.Helper()
	h.setText(testLink)
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrAction {
		h.t.Fatalf("Enter on a link opened %q", h.u.cur.title())
	}
}

func TestActionShowsTheLink(t *testing.T) {
	h := newUIHarness(t)
	h.setText(`"www.youtube.com/watch?v=dQw4w9WgXcQ"`)
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrAction {
		t.Fatalf("on %q", h.u.cur.title())
	}
	if got := h.u.action.link; got != "www.youtube.com/watch?v=dQw4w9WgXcQ" {
		t.Fatalf("link %q", got)
	}
	if got := h.u.Title(); !strings.HasPrefix(got, "Enter Action - ytBATCH ") {
		t.Fatalf("title %q", got)
	}
}

func TestActionToggles(t *testing.T) {
	h := newUIHarness(t)
	h.toAction()
	a := &h.u.action
	for _, tt := range []struct {
		key key.Name
		on  *bool
	}{
		{"F", &a.changeFormat},
		{"P", &a.playlistOn},
		{"S", &a.subsOn},
		{"C", &a.cookiesOn},
	} {
		h.queue(key.Event{Name: tt.key, State: key.Press})
		if *tt.on {
			t.Fatalf("%s acted on key down", tt.key)
		}
		h.queue(key.Event{Name: tt.key, State: key.Release})
		if !*tt.on {
			t.Fatalf("%s did not switch on", tt.key)
		}
		// Esc while the key is down cancels it.
		h.queue(key.Event{Name: tt.key, State: key.Press})
		h.tap(key.NameEscape, 0)
		h.queue(key.Event{Name: tt.key, State: key.Release})
		if !*tt.on || h.u.cur != scrAction {
			t.Fatalf("%s + Esc: on %v, screen %q", tt.key, *tt.on, h.u.cur.title())
		}
		h.tap(tt.key, 0)
		if *tt.on {
			t.Fatalf("%s did not switch off", tt.key)
		}
	}
	h.tap("A", key.ModAlt)
	if h.u.cur != scrAction {
		t.Fatal("Alt+A acted in the action menu")
	}
}

// Every link starts with the options off; coming back from a screen opened
// from the menu keeps them.
func TestActionOptionsPerLink(t *testing.T) {
	h := newUIHarness(t)
	h.toAction()
	h.tap("P", 0)
	h.tap("L", 0)
	if h.u.cur != scrListAll {
		t.Fatalf("L opened %q", h.u.cur.title())
	}
	h.tap(key.NameEscape, 0) // B types into CODE/ID there
	if h.u.cur != scrAction || !h.u.action.playlistOn {
		t.Fatalf("back from List All: screen %q, playlist %v", h.u.cur.title(), h.u.action.playlistOn)
	}
	h.tap("B", 0)
	if h.u.cur != scrHome || h.text() != testLink || !h.focused(&h.u.home.field.editor) {
		t.Fatalf("B: screen %q, text %q", h.u.cur.title(), h.text())
	}
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrAction || h.u.action.playlistOn {
		t.Fatal("the options of the last link are still set")
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrHome || h.text() != testLink {
		t.Fatalf("Esc: screen %q, text %q", h.u.cur.title(), h.text())
	}
}

func TestActionOpensScreens(t *testing.T) {
	for _, tt := range []struct {
		keys []key.Name
		want screenID
	}{
		{[]key.Name{"A"}, scrDownloadAudio},
		{[]key.Name{"V"}, scrDownloadVideo},
		{[]key.Name{"F", "A"}, scrMenu},
		{[]key.Name{"F", "V"}, scrMenu},
		{[]key.Name{"L"}, scrListAll},
		{[]key.Name{"O"}, scrPrompt},
	} {
		h := newUIHarness(t)
		h.toAction()
		for _, k := range tt.keys {
			h.tap(k, 0)
		}
		if h.u.cur != tt.want {
			t.Errorf("%v opened %q, want %q", tt.keys, h.u.cur.title(), tt.want.title())
			continue
		}
		want := scrAction
		if tt.want == scrDownloadAudio || tt.want == scrDownloadVideo {
			h.endDownload()
			want = scrHome // after a download any key goes Home
		}
		h.tap(key.NameEscape, 0)
		if h.u.cur != want {
			t.Errorf("%v: Esc went to %q", tt.keys, h.u.cur.title())
		}
	}
}

func TestActionArrows(t *testing.T) {
	h := newUIHarness(t)
	h.toAction()
	a := &h.u.action
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&a.audio) {
		t.Fatal("↓ did not focus Audio")
	}
	h.tap(key.NameRightArrow, 0)
	if !h.focused(&a.playlist) {
		t.Fatal("→ did not move to Playlist")
	}
	h.tap(key.NameSpace, 0)
	if !a.playlistOn {
		t.Fatal("Space did not switch Playlist on")
	}
	for range 3 {
		h.tap(key.NameDownArrow, 0)
	}
	if !h.focused(&a.custom) {
		t.Fatal("↓↓↓ did not reach Add Custom Options")
	}
	h.tap(key.NameLeftArrow, 0)
	if !h.focused(&a.format) {
		t.Fatal("← did not move to Change Format")
	}
	// Go Back is in the key hints, not a row: ↓ stays on the last row.
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&a.format) {
		t.Fatal("↓ left the last row")
	}
	h.tap(key.NameUpArrow, 0)
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrListAll {
		t.Fatalf("Enter on List All opened %q", h.u.cur.title())
	}
	h.tap(key.NameEscape, 0)
	if !h.focused(&a.list) {
		t.Fatal("coming back did not restore the focus")
	}
}

// actionHeight is the height the action menu needs at a window width of
// w px, without stretching to the window.
func actionHeight(u *UI, w int, metric unit.Metric) int {
	var r input.Router
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Source:      r.Source(),
		Metric:      metric,
		Constraints: layout.Constraints{Max: image.Pt(w, 1<<20)},
		Now:         time.Now(),
	}
	u.layoutAction(gtx)
	return u.action.scroll.need
}

// The minimum window size shows the whole action menu, with all lines that
// can appear, at every zoom level and display scale.
func TestMinSizeFitsAction(t *testing.T) {
	for _, iso := range []bool{false, true} {
		u := New(func(system.Action) {})
		u.isoEnter = iso
		u.openAction(testLink)
		u.action.subsOn = true
		u.action.customOpts = "--embed-chapters --sponsorblock-remove all"
		for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
			for lvl := -zoomDefault; lvl < len(zoomLevels)-zoomDefault; lvl++ {
				u.zoom.level = lvl
				mw, mh := u.MinSize()
				px := func(dp unit.Dp) int { return int(math.Round(float64(float32(dp) * scale))) }
				w, h := px(mw), px(mh)-px(titleBarHeight)
				f := u.zoom.factor()
				need := actionHeight(u, w, unit.Metric{PxPerDp: scale * f, PxPerSp: scale * f})
				if need > h {
					t.Errorf("ISO %v, scale %.2f, zoom %.0f %%: the action menu needs %d px, the minimum window has %d", iso, scale, f*100, need, h)
				}
				if lvl == 0 && scale == 1 {
					t.Logf("ISO %v: the action menu needs %d of %d dp", iso, need, h)
				}
			}
		}
	}
}

// Keys pressed together, or rolled one into the next, all act.
func TestActionKeysTogether(t *testing.T) {
	h := newUIHarness(t)
	h.toAction()
	a := &h.u.action
	h.queue(key.Event{Name: "F", State: key.Press})
	h.queue(key.Event{Name: "S", State: key.Press})
	if !a.format.down(&h.u.kb) || !a.subs.down(&h.u.kb) {
		t.Fatal("both caps should be down")
	}
	h.queue(key.Event{Name: "F", State: key.Release})
	h.queue(key.Event{Name: "S", State: key.Release})
	if !a.changeFormat || !a.subsOn {
		t.Fatalf("F then S: format %v, subtitles %v", a.changeFormat, a.subsOn)
	}

	// Released in the same frame.
	h.r.Queue(key.Event{Name: "P", State: key.Press}, key.Event{Name: "C", State: key.Press})
	h.frame()
	h.r.Queue(key.Event{Name: "C", State: key.Release}, key.Event{Name: "P", State: key.Release})
	h.frame()
	if !a.playlistOn || !a.cookiesOn {
		t.Fatalf("P and C together: playlist %v, cookies %v", a.playlistOn, a.cookiesOn)
	}

	// Esc cancels every key that is down.
	h.queue(key.Event{Name: "P", State: key.Press})
	h.queue(key.Event{Name: "C", State: key.Press})
	h.tap(key.NameEscape, 0)
	h.queue(key.Event{Name: "P", State: key.Release})
	h.queue(key.Event{Name: "C", State: key.Release})
	if !a.playlistOn || !a.cookiesOn || h.u.cur != scrAction {
		t.Fatal("Esc did not cancel both keys")
	}
}

// A mouse that rests where the new screen puts a row does not highlight
// it; it counts once it moves. Arrow keys hide its highlight again, and a
// move over a row takes the highlight from the keyboard.
func TestActionMouseHover(t *testing.T) {
	h := newUIHarness(t)
	a := &h.u.action
	kb := &h.u.kb
	hot := func(p *press) bool { return p.hot(layout.Context{Source: h.r.Source()}, kb) }
	at := f32.Pt(600, 131) // Playlist in the action menu
	h.queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
	h.toAction()
	h.frame()
	if !a.playlist.click.Hovered() {
		t.Fatal("test setup: the mouse is not over Playlist")
	}
	if hot(&a.playlist) {
		t.Fatal("the resting mouse highlights Playlist")
	}
	h.queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
	if hot(&a.playlist) {
		t.Fatal("a move to the same place counts as a move")
	}
	h.queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at.Add(f32.Pt(1, 0))})
	if !hot(&a.playlist) {
		t.Fatal("the moved mouse does not highlight Playlist")
	}
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&a.subs) || hot(&a.playlist) {
		t.Fatalf("↓ from the hovered row: subtitles focused %v, playlist highlighted %v", h.focused(&a.subs), hot(&a.playlist))
	}
	h.queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
	if h.focused(&a.subs) || !hot(&a.playlist) {
		t.Fatal("moving the mouse over a row did not take the highlight from the keyboard")
	}
}

// On Home the link field keeps the focus, but the arrows still start from
// the row under the mouse once it moved there.
func TestHomeArrowsFromHoveredRow(t *testing.T) {
	h := newUIHarness(t)
	hm := &h.u.home
	h.setText(testLink)
	at := f32.Pt(100, 353) // Alt+L List All...
	h.queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
	h.queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at.Add(f32.Pt(1, 0))})
	if !hm.list.click.Hovered() || !h.focused(&hm.field.editor) {
		t.Fatal("test setup: the mouse is not over List All, or the field lost the focus")
	}
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&hm.prefs) {
		t.Fatal("↓ did not start from the row under the mouse")
	}
	h.tap(key.NameRightArrow, 0)
	if !h.focused(&hm.dir) {
		t.Fatal("→ did not move to Open Download Directory")
	}

	// ← and → from the hovered row, while the field has the focus.
	h.tap(key.NameUpArrow, 0)
	h.tap(key.NameUpArrow, 0)
	h.tap(key.NameUpArrow, 0)
	h.tap(key.NameUpArrow, 0)
	h.tap(key.NameUpArrow, 0)
	if !h.focused(&hm.field.editor) {
		t.Fatal("↑ did not reach the field")
	}
	h.queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(100, 425)}) // Preferences
	if !hm.prefs.click.Hovered() {
		t.Fatal("test setup: the mouse is not over Preferences")
	}
	h.tap(key.NameRightArrow, 0)
	if !h.focused(&hm.dir) {
		t.Fatal("→ from the hovered Preferences did not move to Open Download Directory")
	}

	// Typing hides the hover again: ← then moves the caret.
	h.queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(101, 425)})
	h.u.home.field.focus(layout.Context{Source: h.r.Source()})
	h.frame()
	h.queue(key.EditEvent{Text: "x"})
	h.tap(key.NameLeftArrow, 0)
	if !h.focused(&hm.field.editor) {
		t.Fatal("← after typing left the field")
	}
}

func TestFormatAsk(t *testing.T) {
	if homeFormat("none") != "ask" || formatDetail("none") != "(ask)" || formatDetail("mp3") != "(mp3)" || homeFormat("mp4") != "mp4" {
		t.Error("a missing default format does not read ask")
	}
}
