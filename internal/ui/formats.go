package ui

import (
	"strings"

	"gioui.org/io/key"

	"github.com/eppic/ytBATCH/internal/config"
)

// formatChoice is a format of the format menus: its letter, its name in
// the menu, and the value yt-dlp and the settings use.
type formatChoice struct {
	key   key.Name
	label string
	value string
}

// The format menus of 2.9.3 (screens/inventory.md 4.3, 4.4). 3.0 fixes the
// M4A and FLAC rows, which downloaded the wrong format in 2.9.3.
var (
	audioFormats = []formatChoice{
		{"S", "Source", "source"},
		{"W", ".WAV", "wav"},
		{"M", ".MP3", "mp3"},
		{"4", ".M4A", "m4a"},
		{"F", ".FLAC", "flac"},
	}
	videoFormats = []formatChoice{
		{"S", "Source", "source"},
		{"M", ".MP4", "mp4"},
		{"V", ".MKV", "mkv"},
	}
	// The default format menus of Preferences have None and their own
	// letters, as in 2.9.3 (4.7).
	defaultAudioFormats = []formatChoice{
		{"N", "None", "none"},
		{"S", "Source", "source"},
		{"W", ".WAV", "wav"},
		{"3", ".MP3", "mp3"},
		{"4", ".M4A", "m4a"},
		{"F", ".FLAC", "flac"},
	}
	defaultVideoFormats = []formatChoice{
		{"N", "None", "none"},
		{"S", "Source", "source"},
		{"4", ".MP4", "mp4"},
		{"V", ".MKV", "mkv"},
	}
)

// pendingDownload is a download that waits for its format.
type pendingDownload struct {
	link    string
	audio   bool
	opts    linkOptions
	cookies bool
	from    screenID // Go Back returns there
}

// downloadOrPick starts a download of link with the default format, or shows the
// format menu first if asked for (Change Format) or if there is no default
// format, as in 2.9.3.
func (u *UI) downloadOrPick(p pendingDownload, changeFormat bool) {
	def := u.st.s.DefaultVideo
	if p.audio {
		def = u.st.s.DefaultAudio
	}
	if changeFormat || def == "none" {
		u.openFormatMenu(p)
		return
	}
	u.startDownload(u.request(p.link, p.audio, p.opts), p.cookies, p.from)
}

// openFormatMenu shows "Select Audio Format" or "Select Video Format". The
// default format is marked; Go Back returns to the screen before.
func (u *UI) openFormatMenu(p pendingDownload) {
	formats, def, title := videoFormats, u.st.s.DefaultVideo, scrDownloadVideo.title()
	heading := "Select Video Format"
	if p.audio {
		formats, def, title = audioFormats, u.st.s.DefaultAudio, scrDownloadAudio.title()
		heading = "Select Audio Format"
	}
	m := menuScreen{title: title, heading: heading, group: "FORMAT", back: func() { u.show(p.from) }}
	focus := -1
	for i, f := range formats {
		c := choice{key: f.key, label: f.label, do: func() {
			r := u.request(p.link, p.audio, p.opts)
			r.Format = f.value
			u.startDownload(r, p.cookies, p.from)
		}}
		if f.value == "source" {
			c.detail = "best, not converted"
		}
		if f.value == def {
			c.value, c.valueOn = "default", true
			focus = i
		}
		m.items = append(m.items, c)
	}
	u.openMenu(m, focus)
}

// openDefaultFormats is Preferences → "Set Default Audio and Video
// Formats...": first audio or video, then the format. focus is the row to
// focus (0 audio, 1 video, -1 none).
func (u *UI) openDefaultFormats(focus int) {
	s := &u.st.s
	u.openMenu(menuScreen{
		title:   "Set Default Formats",
		heading: "Set Default Format for Audio or Video",
		text:    []string{"Audio and Video on Home and in the action menu use these formats. None asks every time."},
		group:   "DEFAULT FORMAT",
		items: []choice{
			{key: "A", label: "Audio...", value: s.DefaultAudio, valueOn: true, do: func() { u.openDefaultFormat(true) }},
			{key: "V", label: "Video...", value: s.DefaultVideo, valueOn: true, do: func() { u.openDefaultFormat(false) }},
		},
		back: func() { u.show(scrPreferences) },
	}, focus)
}

// openDefaultFormat picks the default audio or video format.
func (u *UI) openDefaultFormat(audio bool) {
	formats, cur, kind, row := defaultVideoFormats, &u.st.s.DefaultVideo, "Video", 1
	if audio {
		formats, cur, kind, row = defaultAudioFormats, &u.st.s.DefaultAudio, "Audio", 0
	}
	m := menuScreen{
		title:   "Set Default Formats",
		heading: "Set Default Format for " + kind,
		group:   strings.ToUpper(kind) + " FORMAT",
		back:    func() { u.openDefaultFormats(row) },
	}
	focus := -1
	for i, f := range formats {
		c := choice{key: f.key, label: f.label, do: func() {
			*cur = f.value
			u.st.save()
			u.openDefaultFormats(row)
		}}
		switch f.value {
		case "none":
			c.detail = "ask every time"
		case "source":
			c.detail = "best, not converted"
		}
		if f.value == *cur {
			c.value, c.valueOn = "current", true
			focus = i
		}
		m.items = append(m.items, c)
	}
	u.openMenu(m, focus)
}

// openLanguage is Preferences → "Language...".
func (u *UI) openLanguage() {
	letters := map[string]key.Name{"English": "E", "Deutsch": "D"} // the first letter of each
	m := menuScreen{
		title:   "Language",
		heading: "Language",
		text:    []string{"German texts come in a later version; until then ytBATCH shows English."},
		group:   "LANGUAGE",
		back:    func() { u.show(scrPreferences) },
	}
	focus := -1
	for i, l := range config.Languages {
		c := choice{key: letters[l], label: l, do: func() {
			u.st.s.Language = l
			u.st.save()
			u.show(scrPreferences)
		}}
		if l == u.st.s.Language {
			c.value, c.valueOn = "current", true
			focus = i
		}
		m.items = append(m.items, c)
	}
	u.openMenu(m, focus)
}
