package ui

import (
	"image"
	"math"
	"testing"
	"time"

	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// homeHeight is the height Home needs at a window width of w px, without
// stretching to the window.
func homeHeight(u *UI, w int, metric unit.Metric) int {
	var r input.Router
	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Source:      r.Source(),
		Metric:      metric,
		Constraints: layout.Constraints{Max: image.Pt(w, 1<<20)},
		Now:         time.Now(),
	}
	u.layoutHome(gtx)
	return u.home.scroll.need
}

// The minimum window size shows all of Home, at every zoom level and
// display scale, also with the longest message next to LINK/COMMAND:.
func TestMinSizeFitsHome(t *testing.T) {
	for _, iso := range []bool{false, true} {
		u := New(func(system.Action) {})
		u.isoEnter = iso // the ISO Enter key cap is taller
		u.home.field.editor.SetText("url")
		u.home.field.setNotice(msgNeedLink, true, time.Now())
		for _, scale := range []float32{1, 1.25, 1.5, 1.75, 2} {
			for lvl := -zoomDefault; lvl < len(zoomLevels)-zoomDefault; lvl++ {
				u.zoom.level = lvl
				mw, mh := u.MinSize()
				px := func(dp unit.Dp) int { return int(math.Round(float64(float32(dp) * scale))) }
				w, h := px(mw), px(mh)-px(titleBarHeight)
				f := u.zoom.factor()
				need := homeHeight(u, w, unit.Metric{PxPerDp: scale * f, PxPerSp: scale * f})
				if need > h {
					t.Errorf("ISO %v, scale %.2f, zoom %.0f %%: Home needs %d px, the minimum window has %d", iso, scale, f*100, need, h)
				}
				if lvl == 0 && scale == 1 {
					t.Logf("ISO %v: Home needs %d of %d dp", iso, need, h)
				}
			}
		}
	}
}

func TestZoomSteps(t *testing.T) {
	var z zoom
	for range 20 {
		z.step(1)
	}
	if z.factor() != 2 {
		t.Errorf("largest zoom = %v, want 2", z.factor())
	}
	for range 20 {
		z.step(-1)
	}
	if z.factor() != 0.5 {
		t.Errorf("smallest zoom = %v, want 0.5", z.factor())
	}
}

func TestZoomKeys(t *testing.T) {
	h := newUIHarness(t)
	w0, h0 := h.u.MinSize()
	for _, s := range []struct {
		name key.Name
		mods key.Modifiers
		want float32
	}{
		{"+", key.ModShortcut, 1.1},
		{"=", key.ModShortcut, 1.25}, // Ctrl+= on US layouts outside Windows
		{"+", key.ModShortcut | key.ModShift, 1.5},
		{"-", key.ModShortcut, 1.25},
		{"0", key.ModShortcut, 1},
		{"-", key.ModShortcut, 0.9},
		{"+", 0, 0.9}, // without Ctrl it is typing
	} {
		h.tap(s.name, s.mods)
		if got := h.u.zoom.factor(); got != s.want {
			t.Fatalf("after %v %q: zoom %v, want %v", s.mods, s.name, got, s.want)
		}
	}
	if w, hh := h.u.MinSize(); w >= w0 || hh >= h0 {
		t.Errorf("min size at 90 %% = %vx%v, not smaller than %vx%v", w, hh, w0, h0)
	}
	if got := h.text(); got != "" {
		t.Errorf("the zoom keys typed %q into the field", got)
	}
}

// Every zoom key shows the level for a second, also when it cannot go further.
func TestZoomBox(t *testing.T) {
	h := newUIHarness(t)
	if !h.u.zoom.shownAt.IsZero() {
		t.Fatal("the box shows without a zoom key")
	}
	for range 7 {
		h.tap("+", key.ModShortcut)
	}
	if h.u.zoom.shownAt != h.now {
		t.Fatal("Ctrl+Plus at 200 % did not show the box")
	}
	shown := func(after time.Duration) bool { return h.u.zoom.boxShown(h.now.Add(after)) }
	if !shown(0) || !shown(zoomShow-time.Millisecond) {
		t.Error("the box is not shown during the second")
	}
	if shown(zoomShow) {
		t.Error("the box is still shown after a second")
	}
}

// Typing is handled before the frame is drawn, so the hint "Paste a link…"
// and the dimmed rows never lag behind the text.
func TestTypingIsHandledBeforeDrawing(t *testing.T) {
	h := newUIHarness(t)
	h.r.Queue(key.EditEvent{Text: "x"})
	h.ops.Reset()
	gtx := layout.Context{
		Ops:         &h.ops,
		Source:      h.r.Source(),
		Now:         h.now,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(880, 600)),
	}
	h.u.update(gtx)
	if got := h.text(); got != "x" {
		t.Fatalf("after the input step the text is %q, want %q", got, "x")
	}
}
