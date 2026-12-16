// Package config reads and writes the ytBATCH settings file,
// cfg\settings.ini next to the program. It is plain text that users may
// edit: "Key = Value" lines, TRUE / FALSE for switches, # for comments.
// Unknown keys and bad values are ignored; the defaults stand in for them.
package config

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

// Settings are the user's preferences and the window state.
type Settings struct {
	// ytBATCH
	CheckUpdatesOnStartup bool
	ShowUpdateBanner      bool
	SkipUpdateVersion     string // the ytBATCH update whose banner "Don't show again" hid
	KeepHistory           bool
	Language              string // "English" or "Deutsch"

	// Download
	DefaultAudio            string // "none", "source", "wav", "mp3", "m4a", "flac"
	DefaultVideo            string // "none", "source", "mp4", "mkv"
	OutputPath              string // empty = Downloads\ytBATCH
	OpenFolderAfterDownload bool
	CookiesByDefault        bool
	EmbedThumbnail          bool
	PlaylistSubfolders      bool

	// Advanced
	HoldSeconds            int // hold Esc / Alt+U this long; 0 = a normal key press
	RememberZoom           bool
	RememberWindowSize     bool // also whether it was maximized
	RememberWindowPosition bool

	// Window, saved automatically as far as the Remember switches say
	Zoom   int // percent
	Window Window
}

// Window is the window's normal position and size in pixels, as the
// system reports them, and whether it was maximized. Width 0 = not saved.
type Window struct {
	X, Y, Width, Height int
	Maximized           bool
}

// Languages are the UI languages, in the order Preferences shows them.
var Languages = []string{"English", "Deutsch"}

// AudioFormats and VideoFormats are the valid default formats.
var (
	AudioFormats = []string{"none", "source", "wav", "mp3", "m4a", "flac"}
	VideoFormats = []string{"none", "source", "mp4", "mkv"}
)

// HoldChoices are the hold durations Preferences cycles through.
var HoldChoices = []int{0, 1, 2, 3}

// Defaults are the settings of a fresh install, as in 2.9.3 plus the new
// 3.0 entries.
func Defaults() Settings {
	return Settings{
		CheckUpdatesOnStartup: true,
		ShowUpdateBanner:      true,
		KeepHistory:           false,
		Language:              "English",

		DefaultAudio:            "mp3",
		DefaultVideo:            "mp4",
		OpenFolderAfterDownload: false,
		CookiesByDefault:        false,
		EmbedThumbnail:          true,
		PlaylistSubfolders:      true,

		HoldSeconds:            2,
		RememberZoom:           true,
		RememberWindowSize:     true,
		RememberWindowPosition: true,

		Zoom: 100,
	}
}

// Dir is the folder of the settings and the other configuration files:
// cfg next to the program. The download history is not configuration; it
// stays next to the program, as in 2.9.3 (see HistoryPath).
func Dir() string {
	return filepath.Join(RootDir(), "cfg")
}

// RootDir is the folder of the program.
func RootDir() string {
	exe, err := os.Executable()
	if err != nil {
		return "."
	}
	if p, err := filepath.EvalSymlinks(exe); err == nil {
		exe = p
	}
	return filepath.Dir(exe)
}

// Path is the settings file.
func Path() string { return filepath.Join(Dir(), "settings.ini") }

// HistoryPath is the download history, next to the program as in 2.9.3.
func HistoryPath() string { return filepath.Join(RootDir(), "History.txt") }

// entry connects a key in the file to a field.
type entry struct {
	section string
	key     string
	b       *bool
	s       *string
	i       *int
	comment string
}

func (s *Settings) entries() []entry {
	return []entry{
		{section: "ytBATCH", key: "CheckForUpdatesOnStartup", b: &s.CheckUpdatesOnStartup},
		{section: "ytBATCH", key: "ShowUpdateBanner", b: &s.ShowUpdateBanner},
		{section: "ytBATCH", key: "SkipUpdateVersion", s: &s.SkipUpdateVersion, comment: "set by \"Don't show again\" on the update banner"},
		{section: "ytBATCH", key: "KeepDownloadHistory", b: &s.KeepHistory},
		{section: "ytBATCH", key: "Language", s: &s.Language, comment: "English or Deutsch"},
		{section: "Download", key: "DefaultAudioFormat", s: &s.DefaultAudio, comment: "none, source, wav, mp3, m4a or flac"},
		{section: "Download", key: "DefaultVideoFormat", s: &s.DefaultVideo, comment: "none, source, mp4 or mkv"},
		{section: "Download", key: "OutputPath", s: &s.OutputPath, comment: "empty = Downloads\\ytBATCH"},
		{section: "Download", key: "OpenContainingFolderAfterDownload", b: &s.OpenFolderAfterDownload},
		{section: "Download", key: "UseCookiesByDefault", b: &s.CookiesByDefault},
		{section: "Download", key: "DownloadVideoThumbnailForAudio", b: &s.EmbedThumbnail},
		{section: "Download", key: "PlaylistsInSubfolders", b: &s.PlaylistSubfolders},
		{section: "Advanced", key: "HoldKeySeconds", i: &s.HoldSeconds, comment: "0 (off) to 3"},
		{section: "Advanced", key: "RememberZoom", b: &s.RememberZoom},
		{section: "Advanced", key: "RememberWindowSize", b: &s.RememberWindowSize, comment: "also whether it was maximized"},
		{section: "Advanced", key: "RememberWindowPosition", b: &s.RememberWindowPosition},
		{section: "Window", key: "Zoom", i: &s.Zoom, comment: "percent, 50 to 200"},
		{section: "Window", key: "WindowX", i: &s.Window.X},
		{section: "Window", key: "WindowY", i: &s.Window.Y},
		{section: "Window", key: "WindowWidth", i: &s.Window.Width},
		{section: "Window", key: "WindowHeight", i: &s.Window.Height},
		{section: "Window", key: "WindowMaximized", b: &s.Window.Maximized},
	}
}

// Load reads the settings file. A missing file gives the defaults without
// an error.
func Load(path string) (Settings, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return Defaults(), nil
	}
	if err != nil {
		return Defaults(), err
	}
	return Parse(data), nil
}

// Parse reads settings from the text of a settings file.
func Parse(data []byte) Settings {
	s := Defaults()
	byKey := map[string]entry{}
	for _, e := range s.entries() {
		byKey[strings.ToLower(e.key)] = e
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' || line[0] == ';' || line[0] == '[' {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		e, ok := byKey[strings.ToLower(strings.TrimSpace(k))]
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"`)
		switch {
		case e.b != nil:
			if b, ok := parseBool(v); ok {
				*e.b = b
			}
		case e.i != nil:
			if n, err := strconv.Atoi(v); err == nil {
				*e.i = n
			}
		case e.s != nil:
			*e.s = v
		}
	}
	s.normalize()
	return s
}

func parseBool(v string) (bool, bool) {
	switch strings.ToLower(v) {
	case "true", "t", "yes", "1", "on":
		return true, true
	case "false", "f", "no", "0", "off":
		return false, true
	}
	return false, false
}

// normalize replaces values that are out of range with the defaults.
func (s *Settings) normalize() {
	d := Defaults()
	s.Language = pick(s.Language, Languages, d.Language)
	s.DefaultAudio = strings.ToLower(pick(s.DefaultAudio, AudioFormats, d.DefaultAudio))
	s.DefaultVideo = strings.ToLower(pick(s.DefaultVideo, VideoFormats, d.DefaultVideo))
	if s.HoldSeconds < 0 || s.HoldSeconds > 3 {
		s.HoldSeconds = d.HoldSeconds
	}
	if s.Zoom < 50 || s.Zoom > 200 {
		s.Zoom = d.Zoom
	}
	if s.Window.Width <= 0 || s.Window.Height <= 0 {
		s.Window = Window{}
	}
}

// pick returns the choice that equals v (case ignored), or def.
func pick(v string, choices []string, def string) string {
	for _, c := range choices {
		if strings.EqualFold(v, c) {
			return c
		}
	}
	return def
}

// Format writes the settings as the text of a settings file.
func (s Settings) Format() []byte {
	var b bytes.Buffer
	b.WriteString("# ytBATCH settings. Preferences changes them; you may edit them here too.\n")
	b.WriteString("# Switches are TRUE or FALSE. The window values are saved automatically.\n")
	section := ""
	for _, e := range s.entries() {
		if e.section != section {
			section = e.section
			fmt.Fprintf(&b, "\n[%s]\n", section)
		}
		var v string
		switch {
		case e.b != nil:
			v = "FALSE"
			if *e.b {
				v = "TRUE"
			}
		case e.i != nil:
			v = strconv.Itoa(*e.i)
		case e.s != nil:
			v = *e.s
		}
		if e.comment != "" {
			fmt.Fprintf(&b, "# %s\n", e.comment)
		}
		fmt.Fprintf(&b, "%s = %s\n", e.key, v)
	}
	return b.Bytes()
}

// Save writes the settings file. It writes a new file and renames it, so
// a crash never leaves half a file.
func (s Settings) Save(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	data := s.Format()
	if runtime.GOOS == "windows" {
		data = bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n")) // for Notepad and friends
	}
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}
