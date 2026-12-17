package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	s := Defaults()
	s.KeepHistory = true
	s.Language = "Deutsch"
	s.HoldSeconds = 0
	s.DefaultAudio = "flac"
	s.OutputPath = `C:\Users\Me\Music\yt = dl`
	s.Zoom = 125
	s.RememberWindowPosition = false
	s.Window = Window{X: -10, Y: 20, Width: 1000, Height: 700, Maximized: true}
	path := filepath.Join(t.TempDir(), "cfg", "settings.ini")
	if err := s.Save(path); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != s {
		t.Fatalf("got %+v\nwant %+v", got, s)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Fatal("the temporary file is left over")
	}
}

func TestMissingFileGivesDefaults(t *testing.T) {
	s, err := Load(filepath.Join(t.TempDir(), "settings.ini"))
	if err != nil || s != Defaults() {
		t.Fatalf("%+v, %v", s, err)
	}
}

// Hand-edited files: other spelling, comments, quotes, bad values.
func TestParseTolerant(t *testing.T) {
	s := Parse([]byte(strings.Join([]string{
		"# comment",
		"; old style comment",
		"[Download]",
		"  defaultaudioformat=M4A ",
		`OutputPath = "D:\Videos"`,
		"KeepDownloadHistory = yes",
		"ShowUpdateBanner = maybe",
		"HoldKeySeconds = 9",
		"DefaultVideoFormat = ogg",
		"Language = deutsch",
		"Zoom = 30",
		"WindowWidth = 800",
		"no equals sign",
		"Unknown = 1",
	}, "\n")))
	d := Defaults()
	switch {
	case s.DefaultAudio != "m4a":
		t.Errorf("audio %q", s.DefaultAudio)
	case s.OutputPath != `D:\Videos`:
		t.Errorf("path %q", s.OutputPath)
	case !s.KeepHistory:
		t.Error("history not on")
	case s.ShowUpdateBanner != d.ShowUpdateBanner:
		t.Error("a bad switch value changed the setting")
	case s.HoldSeconds != d.HoldSeconds:
		t.Errorf("hold %d", s.HoldSeconds)
	case s.DefaultVideo != d.DefaultVideo:
		t.Errorf("video %q", s.DefaultVideo)
	case s.Language != "Deutsch":
		t.Errorf("language %q", s.Language)
	case s.Zoom != 100:
		t.Errorf("zoom %d", s.Zoom)
	case s.Window != (Window{}):
		t.Errorf("a window without height was kept: %+v", s.Window)
	}
}

// The hold time is 1 s by default; 3 s is no longer offered, so a saved
// 3 becomes the default.
func TestHoldSeconds(t *testing.T) {
	if d := Defaults().HoldSeconds; d != 1 {
		t.Fatalf("default hold %d", d)
	}
	for v, want := range map[string]int{"0": 0, "1": 1, "2": 2, "3": 1, "-1": 1} {
		if got := Parse([]byte("HoldKeySeconds = " + v)).HoldSeconds; got != want {
			t.Errorf("HoldKeySeconds = %s gave %d, want %d", v, got, want)
		}
	}
}
