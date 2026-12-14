package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"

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
	for _, k := range []key.Name{"U", "S", "L", "F", "P"} {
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
	if h.u.cur != scrAudioFormat {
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
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&p.back) {
		t.Fatal("↓ from the end of the Download column did not reach Go Back")
	}
	h.tap(key.NameUpArrow, 0)
	if !h.focused(&p.openGitHub) {
		t.Fatal("↑ from Go Back did not reach the end of the left column")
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
