package ui

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

	"gioui.org/f32"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
	"github.com/eppic/ytBATCH/internal/config"
)

// withSettings makes the harness save its settings to a temporary file.
func (h *uiHarness) withSettings() string {
	path := filepath.Join(h.t.TempDir(), "cfg", "settings.ini")
	h.u.UseSettings(path)
	h.frame()
	return path
}

func (h *uiHarness) toPrefs() {
	h.t.Helper()
	h.setText("p")
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrPreferences {
		h.t.Fatalf("P + Enter opened %q", h.u.screenTitle())
	}
}

func loadFile(t *testing.T, path string) config.Settings {
	t.Helper()
	s, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPrefsTogglesAreSaved(t *testing.T) {
	h := newUIHarness(t)
	path := h.withSettings()
	h.toPrefs()
	for _, k := range []key.Name{"A", "E", "H", "O", "K", "T", "D"} {
		h.tap(k, 0)
	}
	s := loadFile(t, path)
	d := config.Defaults()
	if s.CheckUpdatesOnStartup == d.CheckUpdatesOnStartup || s.ShowUpdateBanner == d.ShowUpdateBanner ||
		s.KeepHistory == d.KeepHistory || s.OpenFolderAfterDownload == d.OpenFolderAfterDownload ||
		s.CookiesByDefault == d.CookiesByDefault || s.EmbedThumbnail == d.EmbedThumbnail ||
		s.PlaylistSubfolders == d.PlaylistSubfolders {
		t.Fatalf("not all switches were saved: %+v", s)
	}
	// W cycles 2 s → 3 s → Off → 1 s.
	for _, want := range []int{3, 0, 1} {
		h.tap("W", 0)
		if got := loadFile(t, path).HoldSeconds; got != want {
			t.Fatalf("hold %d, want %d", got, want)
		}
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrHome {
		t.Fatal("Esc did not go back to Home")
	}
}

func TestPrefsOpen(t *testing.T) {
	h := newUIHarness(t)
	path := h.withSettings()
	h.toPrefs()
	for _, k := range []key.Name{"C", "V", "J", "R", "X", "G"} {
		h.tap(k, 0)
	}
	cfg := filepath.Dir(path)
	if len(h.opened) != 6 || h.opened[0] != path ||
		filepath.Base(h.opened[1]) != "yt-dlp.conf" || filepath.Base(h.opened[2]) != "History.txt" ||
		h.opened[4] != defaultDownloadDir() || h.opened[5] != githubURL {
		t.Fatalf("opened %q (cfg %s)", h.opened, cfg)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("Open ytBATCH Config did not write the file first")
	}
}

func TestPrefsLaterSteps(t *testing.T) {
	for _, k := range []key.Name{"S"} {
		h := newUIHarness(t)
		h.toPrefs()
		h.tap(k, 0)
		if h.u.cur != scrPlaceholder || h.u.stub.note == "" || !strings.HasPrefix(h.u.Title(), h.u.stub.title+" - ") {
			t.Fatalf("%s: screen %q", k, h.u.screenTitle())
		}
		h.tap("B", 0)
		if h.u.cur != scrPreferences {
			t.Fatalf("%s: B went to %q", k, h.u.screenTitle())
		}
	}
}

// The settings act elsewhere: Cookies in the action menu, the default
// formats, the zoom.
func TestSettingsApply(t *testing.T) {
	h := newUIHarness(t)
	path := h.withSettings()
	h.toPrefs()
	h.tap("K", 0)
	h.tap("B", 0)
	h.toAction()
	if !h.u.action.cookiesOn {
		t.Fatal("Use Cookies by default did not switch Cookies on")
	}
	h.tap("B", 0)

	h.queue(key.Event{Name: "+", Modifiers: key.ModShortcut, State: key.Press})
	if got := loadFile(t, path).Zoom; got != 110 {
		t.Fatalf("saved zoom %d", got)
	}

	// An edited file is read again when the window gets the focus.
	s := loadFile(t, path)
	s.DefaultAudio = "none"
	s.Zoom = 150
	time.Sleep(10 * time.Millisecond) // a new modification time
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	h.u.SetFocused(false)
	h.u.SetFocused(true)
	h.frame()
	if zoomPercent(h.u.zoom.level) != 150 {
		t.Fatalf("zoom %d after editing the file", zoomPercent(h.u.zoom.level))
	}
	h.tap("A", key.ModAlt)
	if h.u.cur != scrMenu || h.u.menu.heading != "Select Audio Format" {
		t.Fatalf("Alt+A without a default format opened %q", h.u.screenTitle())
	}
}

func TestPrefsArrows(t *testing.T) {
	h := newUIHarness(t)
	h.toPrefs()
	p := &h.u.prefs
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameRightArrow, 0)
	if !h.focused(&p.formats) {
		t.Fatal("↓ → did not reach Set Default Formats")
	}
	for range 5 {
		h.tap(key.NameDownArrow, 0)
	}
	if !h.focused(&p.subfolders) {
		t.Fatal("↓ did not stay in the Download column")
	}
	for range 3 {
		h.tap(key.NameDownArrow, 0)
	}
	if !h.focused(&p.window) {
		t.Fatal("↓ did not go on into Advanced")
	}
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&p.window) {
		t.Fatal("↓ left the last row of the right column")
	}
}

func TestZoomPercent(t *testing.T) {
	for lvl := -zoomDefault; lvl < len(zoomLevels)-zoomDefault; lvl++ {
		if got := zoomLevelOf(zoomPercent(lvl)); got != lvl {
			t.Errorf("level %d → %d %% → %d", lvl, zoomPercent(lvl), got)
		}
	}
	if zoomLevelOf(104) != 0 || zoomLevelOf(500) != len(zoomLevels)-1-zoomDefault {
		t.Error("percentages between levels")
	}
}

// Remember Window and Zoom: Z opens it, its switches are saved, and the
// zoom and the window are only saved as far as they say.
func TestRemember(t *testing.T) {
	h := newUIHarness(t)
	path := h.withSettings()
	h.toPrefs()
	h.tap("Z", 0)
	if h.u.cur != scrRemember {
		t.Fatalf("Z opened %q", h.u.screenTitle())
	}
	h.tap("Z", 0)
	h.tap("P", 0)
	if s := loadFile(t, path); s.RememberZoom || !s.RememberWindowSize || s.RememberWindowPosition {
		t.Fatalf("saved %+v", s)
	}
	if got := rememberText(&h.u.st.s); got != "Size" {
		t.Fatalf("hint %q", got)
	}

	h.queue(key.Event{Name: "+", Modifiers: key.ModShortcut, State: key.Press})
	if got := loadFile(t, path).Zoom; got != 100 {
		t.Fatalf("the zoom was saved while not remembered: %d", got)
	}
	h.u.SaveWindow(config.Window{X: 50, Y: 60, Width: 900, Height: 700, Maximized: true})
	if w := loadFile(t, path).Window; w != (config.Window{Width: 900, Height: 700, Maximized: true}) {
		t.Fatalf("saved window %+v", w)
	}
	if _, size, pos := h.u.RestoreWindow(); !size || pos {
		t.Fatalf("restore size %v, position %v", size, pos)
	}

	// Switched on again, the zoom is saved right away.
	h.tap("Z", 0)
	h.frame()
	if got := loadFile(t, path).Zoom; got != 110 {
		t.Fatalf("zoom %d after switching Remember Zoom on", got)
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrPreferences {
		t.Fatal("Esc did not go back to Preferences")
	}
}

// The heading and the key hints stay; only the part between them scrolls,
// to the focused row and with the wheel anywhere on the screen.
func TestPrefsScrolls(t *testing.T) {
	h := newUIHarness(t)
	h.size = image.Pt(880, 420)
	h.toPrefs()
	p := &h.u.prefs
	if p.scroll.need <= h.size.Y-int(titleBarHeight) {
		t.Fatalf("Preferences fits into %v (%d px)", h.size, p.scroll.need)
	}
	for range 11 {
		h.tap(key.NameDownArrow, 0)
	}
	// The last row of the left column is below the window.
	if !h.focused(&p.openGitHub) || p.scroll.off == 0 {
		t.Fatalf("last row focused %v, offset %d", h.focused(&p.openGitHub), p.scroll.off)
	}
	h.tap(key.NameUpArrow, 0)
	h.tap(key.NameUpArrow, 0)
	if p.scroll.off == 0 {
		t.Fatal("going up a row scrolled back to the top: it scrolls to the section, not the row")
	}
	// The wheel over the heading scrolls back up.
	at := f32.Pt(400, float32(titleBarHeight)+10)
	h.queue(pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: at})
	h.queue(pointer.Event{Kind: pointer.Scroll, Source: pointer.Mouse, Position: at, Scroll: f32.Pt(0, -2000)})
	if p.scroll.off != 0 {
		t.Fatalf("offset %d after scrolling up", p.scroll.off)
	}
}

// TRUE and FALSE take the same width, so the columns do not move.
func TestToggleWidth(t *testing.T) {
	h := newUIHarness(t)
	gtx := layout.Context{Ops: new(op.Ops), Metric: unit.Metric{PxPerDp: 1, PxPerSp: 1}}
	on := h.u.rowWidth(gtx, toggleRow("O", "Open Containing Folder after Download...", true))
	off := h.u.rowWidth(gtx, toggleRow("O", "Open Containing Folder after Download...", false))
	if on != off {
		t.Fatalf("TRUE %d px, FALSE %d px", on, off)
	}
}

// Backspace goes back like B and Esc, on every screen with Go Back.
func TestBackspaceGoesBack(t *testing.T) {
	h := newUIHarness(t)
	h.toPrefs()
	h.tap("Z", 0) // Remember Window and Zoom
	h.tap("Q", 0) // nothing there; stays
	h.tap(key.NameDeleteBackward, 0)
	if h.u.cur != scrPreferences {
		t.Fatalf("Backspace in Remember went to %q", h.u.screenTitle())
	}
	h.tap("L", 0) // a placeholder
	h.tap(key.NameDeleteBackward, 0)
	if h.u.cur != scrPreferences {
		t.Fatalf("Backspace on a placeholder went to %q", h.u.screenTitle())
	}
	h.tap(key.NameDeleteBackward, 0)
	if h.u.cur != scrHome {
		t.Fatalf("Backspace in Preferences went to %q", h.u.screenTitle())
	}
	h.toAction()
	h.tap(key.NameDeleteBackward, 0)
	if h.u.cur != scrHome {
		t.Fatalf("Backspace in the action menu went to %q", h.u.screenTitle())
	}
}

// The Esc hint says what Esc does: exit or cancel on Home, go back elsewhere.
func TestEscLabel(t *testing.T) {
	h := newUIHarness(t)
	if got := h.u.escLabel(); got != "exit" {
		t.Fatalf("empty Home: %q", got)
	}
	h.setText("abc")
	if got := h.u.escLabel(); got != "cancel" {
		t.Fatalf("Home with text: %q", got)
	}
	h.toPrefs()
	if got := h.u.escLabel(); got != "go back" {
		t.Fatalf("Preferences: %q", got)
	}
}

func TestPrefsCookiesNeedTheFile(t *testing.T) {
	h := newUIHarness(t)
	gone := cookiesPath()
	if err := os.Remove(gone); err != nil {
		t.Fatal(err)
	}
	h.toPrefs()
	h.tap("K", 0)
	if h.u.st.s.CookiesByDefault || h.u.cur == scrPreferences {
		t.Fatalf("K without cookies.txt: on %v, screen %q", h.u.st.s.CookiesByDefault, h.u.screenTitle())
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrPreferences {
		t.Fatalf("Esc on the message went to %q", h.u.screenTitle())
	}
	// Switched on while the file was there, a new link still starts
	// without Cookies once it is gone.
	h.u.st.s.CookiesByDefault = true
	if h.u.defaultCookies() {
		t.Fatal("Cookies on without cookies.txt")
	}
	if err := os.WriteFile(gone, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if !h.u.defaultCookies() {
		t.Fatal("Cookies off with cookies.txt")
	}
}

// Two ytBATCH share settings.ini: closing one must not undo what the
// other saved.
func TestSaveWindowKeepsOtherInstance(t *testing.T) {
	h := newUIHarness(t)
	path := h.withSettings()
	h.u.st.s.RememberWindowSize = true
	h.u.st.save()

	var other UI
	other.UseSettings(path)
	other.st.s.ShowUpdateBanner = !other.st.s.ShowUpdateBanner
	time.Sleep(20 * time.Millisecond) // a new file time
	other.st.save()

	h.u.SaveWindow(config.Window{Width: 700, Height: 500})
	s := loadFile(t, path)
	if s.ShowUpdateBanner != other.st.s.ShowUpdateBanner {
		t.Error("closing one ytBATCH undid a setting of the other")
	}
	if s.Window.Width != 700 {
		t.Errorf("window width %d, want 700", s.Window.Width)
	}
}
