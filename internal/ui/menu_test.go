package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
	"gioui.org/io/system"
)

// lastFormat is the format of the download that runs.
func (h *uiHarness) lastFormat() string {
	h.t.Helper()
	if h.u.cur != scrDownloadAudio && h.u.cur != scrDownloadVideo {
		h.t.Fatalf("no download, screen %q", h.u.screenTitle())
	}
	return h.u.download.req.Format
}

func TestFormatMenus(t *testing.T) {
	for _, tt := range []struct {
		audio bool
		key   key.Name
		want  string
	}{
		{true, "S", "source"}, {true, "W", "wav"}, {true, "M", "mp3"},
		{true, "4", "m4a"}, {true, "F", "flac"}, // wrong in 2.9.3
		{false, "S", "source"}, {false, "M", "mp4"}, {false, "V", "mkv"},
	} {
		h := newUIHarness(t)
		h.toAction()
		h.tap("F", 0) // Change Format TRUE
		k := key.Name("V")
		if tt.audio {
			k = "A"
		}
		h.tap(k, 0)
		if h.u.cur != scrMenu {
			t.Fatalf("%s: screen %q", k, h.u.screenTitle())
		}
		h.tap(tt.key, 0)
		if got := h.lastFormat(); got != tt.want {
			t.Errorf("audio %v, %s: format %q, want %q", tt.audio, tt.key, got, tt.want)
		}
		if h.u.download.req.Audio != tt.audio {
			t.Errorf("audio %v, %s: request audio %v", tt.audio, tt.key, h.u.download.req.Audio)
		}
		h.endDownload()
	}
}

func TestFormatMenuGoesBack(t *testing.T) {
	h := newUIHarness(t)
	h.toAction()
	h.tap("F", 0)
	h.tap("A", 0)
	if !strings.HasPrefix(h.u.Title(), "Download Audio - ") || h.u.menu.heading != "Select Audio Format" {
		t.Fatalf("title %q, heading %q", h.u.Title(), h.u.menu.heading)
	}
	// The default format has the focus, so Enter takes it.
	if !h.focused(&h.u.menu.presses[2]) {
		t.Fatal("the default format mp3 does not have the focus")
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrAction || !h.u.action.changeFormat {
		t.Fatalf("Esc went to %q", h.u.screenTitle())
	}
	// From Home (no default format) Go Back returns Home.
	h.tap("B", 0)
	h.u.st.s.DefaultVideo = "none"
	h.tap("V", key.ModAlt)
	if h.u.cur != scrMenu || h.u.menu.heading != "Select Video Format" {
		t.Fatalf("Alt+V without a default: %q", h.u.screenTitle())
	}
	h.tap(key.NameDeleteBackward, 0)
	if h.u.cur != scrHome {
		t.Fatalf("Backspace went to %q", h.u.screenTitle())
	}
}

func TestDefaultFormats(t *testing.T) {
	h := newUIHarness(t)
	path := h.withSettings()
	h.toPrefs()
	h.tap("F", 0)
	if h.u.cur != scrMenu {
		t.Fatalf("F: %q", h.u.screenTitle())
	}
	h.tap("A", 0)
	h.tap("F", 0) // .FLAC
	if got := loadFile(t, path).DefaultAudio; got != "flac" {
		t.Fatalf("default audio %q", got)
	}
	if h.u.cur != scrMenu || h.u.menu.items[0].value != "flac" {
		t.Fatalf("back to the chooser: %q, %+v", h.u.screenTitle(), h.u.menu.items)
	}
	h.tap("V", 0)
	h.tap("N", 0) // None
	if got := loadFile(t, path).DefaultVideo; got != "none" {
		t.Fatalf("default video %q", got)
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrPreferences {
		t.Fatalf("Esc: %q", h.u.screenTitle())
	}
}

func TestLanguagePicker(t *testing.T) {
	h := newUIHarness(t)
	path := h.withSettings()
	h.toPrefs()
	h.tap("L", 0)
	h.tap("D", 0)
	if got := loadFile(t, path).Language; got != "Deutsch" || h.u.cur != scrPreferences {
		t.Fatalf("language %q, screen %q", got, h.u.screenTitle())
	}
}

func TestCookiesMissing(t *testing.T) {
	h := newUIHarness(t)
	cookiesPath = func() string { return filepath.Join(t.TempDir(), "cookies.txt") }
	h.toAction()
	h.tap("C", 0)
	if h.u.cur != scrMenu || h.u.menu.alert != "cookies.txt not found." {
		t.Fatalf("C without cookies.txt: %q", h.u.screenTitle())
	}
	h.tap("O", 0)
	if h.u.cur != scrAction || h.u.action.cookiesOn || len(h.opened) != 1 {
		t.Fatalf("O: screen %q, cookies %v, opened %v", h.u.screenTitle(), h.u.action.cookiesOn, h.opened)
	}
}

func TestCustomOptions(t *testing.T) {
	h := newUIHarness(t)
	h.toAction()
	h.tap("O", 0)
	if h.u.cur != scrPrompt || !h.focused(&h.u.prompt.field) {
		t.Fatalf("O: %q", h.u.screenTitle())
	}
	// Options the menu sets are refused.
	h.u.prompt.field.SetText("--embed-chapters -f 22")
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrPrompt || !strings.Contains(h.u.prompt.notice, `"-f"`) {
		t.Fatalf("-f: screen %q, notice %q", h.u.screenTitle(), h.u.prompt.notice)
	}
	h.u.prompt.field.SetText("  --embed-chapters ")
	h.frame()
	if h.u.prompt.notice != "" {
		t.Fatal("the notice stayed after typing")
	}
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrAction || h.u.action.customOpts != "--embed-chapters" {
		t.Fatalf("Enter: screen %q, options %q", h.u.screenTitle(), h.u.action.customOpts)
	}
	// Esc keeps them; an empty field removes them.
	h.tap("O", 0)
	if h.u.prompt.field.Text() != "--embed-chapters" {
		t.Fatalf("the prompt shows %q", h.u.prompt.field.Text())
	}
	h.u.prompt.field.SetText("")
	h.tap(key.NameEscape, 0)
	if h.u.action.customOpts != "--embed-chapters" {
		t.Fatal("Esc changed the options")
	}
	h.tap("O", 0)
	h.u.prompt.field.SetText("")
	h.tap(key.NameReturn, 0)
	if h.u.action.customOpts != "" {
		t.Fatal("an empty field did not remove the options")
	}
}

func TestOutputPath(t *testing.T) {
	h := newUIHarness(t)
	path := h.withSettings()
	h.toPrefs()
	h.tap("P", 0)
	if h.u.cur != scrPrompt {
		t.Fatalf("P: %q", h.u.screenTitle())
	}
	h.u.prompt.field.SetText("relative\\dir")
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrPrompt || h.u.prompt.notice == "" {
		t.Fatal("a relative path was taken")
	}
	if a, b := h.u.prompt.field.Selection(); min(a, b) != 0 || max(a, b) != h.u.prompt.field.Len() {
		t.Fatalf("the refused path is not selected: %d-%d", a, b)
	}
	// A file in the way gives the reason without Go's "mkdir …".
	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h.u.prompt.field.SetText(filepath.Join(file, "sub"))
	h.tap(key.NameReturn, 0)
	if n := h.u.prompt.notice; !strings.HasPrefix(n, "Could not create the folder: ") || strings.Contains(n, "mkdir") {
		t.Fatalf("notice %q", n)
	}
	dir := filepath.Join(t.TempDir(), "new", "folder")
	h.u.prompt.field.SetText(`"` + dir + `"`)
	h.tap(key.NameReturn, 0)
	if got := loadFile(t, path).OutputPath; got != dir || h.u.cur != scrPreferences {
		t.Fatalf("output path %q, screen %q", got, h.u.screenTitle())
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		t.Fatal("the folder was not created")
	}
	// Typing D + Enter, and Alt+D, set the default again.
	h.tap("P", 0)
	h.u.prompt.field.SetText("d")
	h.tap(key.NameReturn, 0)
	if got := loadFile(t, path).OutputPath; got != "" {
		t.Fatalf("D: output path %q", got)
	}
	h.tap("P", 0)
	h.tap("R", key.ModAlt)
	if got := loadFile(t, path).OutputPath; got != rootDownloadDir() {
		t.Fatalf("Alt+R: output path %q", got)
	}
}

func TestInstallPreview(t *testing.T) {
	h := newUIHarness(t)
	h.u.StartSetup(SetupInstall)
	h.frame()
	if h.u.cur != scrSetup || !strings.HasPrefix(h.u.Title(), "Install ytBATCH - ") {
		t.Fatalf("screen %q", h.u.Title())
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrSetup || len(h.actions) != 0 {
		t.Fatal("Esc stopped the installer")
	}
	h.now = h.now.Add(h.u.setup.total())
	h.frame()
	if h.u.cur != scrSetup || !h.u.setup.done {
		t.Fatal("not done")
	}
	h.now = h.now.Add(installDoneFor)
	h.frame()
	if h.u.cur != scrHome {
		t.Fatalf("after installing: %q", h.u.screenTitle())
	}
}

func TestUninstallPreview(t *testing.T) {
	h := newUIHarness(t)
	h.u.StartSetup(SetupUninstall)
	h.frame()
	if h.u.cur != scrMenu || h.u.menu.heading != "Uninstall ytBATCH?" {
		t.Fatalf("screen %q", h.u.screenTitle())
	}
	h.tap("N", 0)
	if len(h.actions) != 1 || h.actions[0] != system.ActionClose {
		t.Fatalf("N: actions %v", h.actions)
	}
	h.actions = nil
	h.u.StartSetup(SetupUninstall)
	h.frame()
	h.tap("Y", 0)
	if h.u.cur != scrSetup || !h.u.setup.uninstall {
		t.Fatalf("Y: %q", h.u.screenTitle())
	}
	h.tap(key.NameSpace, 0)
	if len(h.actions) != 0 {
		t.Fatal("a key closed while uninstalling")
	}
	h.now = h.now.Add(h.u.setup.total() + time.Second)
	h.frame()
	h.tap(key.NameSpace, 0)
	if len(h.actions) != 1 || h.actions[0] != system.ActionClose {
		t.Fatalf("any key after uninstalling: actions %v", h.actions)
	}
}

func TestCheckCustomOptions(t *testing.T) {
	for _, c := range []struct {
		opts string
		bad  string // the option named, "" if fine
	}{
		{"--embed-chapters", ""},
		{"-f 22", "-f"},
		{"-f22", "-f"},
		{"-fbest", "-f"},
		{"-xk", "-x"},
		{"-kx", "-x"},
		{"-ox", ""}, // x is the value of -o
		{"--audio-form mp3", "--audio-format"},
		{"--format=22", "--format"},
		{"--cook", "--cookies"},
		{`--exec "ffmpeg -f mp3"`, ""},
		{"--cookies-from-browser firefox", ""},
		{"--no-", ""}, // too short to name one
		{"-i -w", ""},
	} {
		got := checkCustomOptions(c.opts)
		if c.bad == "" && got != "" || c.bad != "" && !strings.Contains(got, `"`+c.bad+`"`) {
			t.Errorf("%q: %q, want %q named", c.opts, got, c.bad)
		}
	}
}
