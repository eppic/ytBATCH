package ui

import (
	"context"
	"os"
	"path/filepath"
	"sync/atomic"

	"image"
	"io"
	"strings"
	"testing"
	"time"

	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/eppic/ytBATCH/internal/ytdlp"
)

// uiHarness runs the whole UI against a real input router.
type uiHarness struct {
	dlEnd   chan error
	t       *testing.T
	r       input.Router
	ops     op.Ops
	now     time.Time
	u       *UI
	actions []system.Action
	opened  []string
	size    image.Point // the window without the title bar's part; 880×600 if zero

	listFetch func(ctx context.Context, link string, cookies bool) (ytdlp.Info, error)
	fetches   atomic.Int32 // runs of yt-dlp

	answer atomic.Pointer[checkResult] // what the update check finds

	updDownload chan error // ends the update's download with this
	updRestart  chan error // ends the update's restart with this
}

func newUIHarness(t *testing.T) *uiHarness {
	h := &uiHarness{t: t, now: time.Unix(1000, 0)}
	h.u = New(func(a system.Action) { h.actions = append(h.actions, a) })
	h.u.isoEnter = false // positions in the tests must not depend on the locale
	oldFolder, oldFile, oldURL := openFolder, openFile, openURL
	openFolder = func(dir string) { h.opened = append(h.opened, dir) }
	openFile = func(path, _ string) { h.opened = append(h.opened, path) }
	openURL = func(url string) { h.opened = append(h.opened, url) }
	t.Cleanup(func() { openFolder, openFile, openURL = oldFolder, oldFile, oldURL })
	h.fakeFormats(t)
	h.fakeDownload(t)
	h.fakeCheck(t)
	h.fakeUpdate(t)
	// A cookies.txt, so Cookies can be switched on.
	cookies := filepath.Join(t.TempDir(), "cookies.txt")
	if err := os.WriteFile(cookies, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	oldCookies := cookiesPath
	cookiesPath = func() string { return cookies }
	t.Cleanup(func() { cookiesPath = oldCookies })
	h.frame()
	h.frame()
	return h
}

func (h *uiHarness) frame() {
	h.ops.Reset()
	gtx := layout.Context{
		Ops:         &h.ops,
		Source:      h.r.Source(),
		Now:         h.now,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(h.windowSize()),
	}
	h.u.Layout(gtx)
	h.r.Frame(&h.ops)
}

func (h *uiHarness) windowSize() image.Point {
	if h.size == (image.Point{}) {
		return image.Pt(880, 600)
	}
	return h.size
}

func (h *uiHarness) queue(e event.Event) {
	h.r.Queue(e)
	h.frame()
}

// tap presses and releases a key.
func (h *uiHarness) tap(name key.Name, mods key.Modifiers) {
	h.queue(key.Event{Name: name, Modifiers: mods, State: key.Press})
	h.queue(key.Event{Name: name, Modifiers: mods, State: key.Release})
}

func (h *uiHarness) setText(s string) {
	h.u.home.field.editor.SetText(s)
	h.frame()
}

func (h *uiHarness) text() string { return h.u.home.field.editor.Text() }

// clipboard answers a clipboard read with s.
func (h *uiHarness) clipboard(s string) {
	h.t.Helper()
	if !h.r.ClipboardRequested() {
		h.t.Fatal("the clipboard was not read")
	}
	h.queue(transfer.DataEvent{Type: "application/text", Open: func() io.ReadCloser {
		return io.NopCloser(strings.NewReader(s))
	}})
}

func (h *uiHarness) focused(tag event.Tag) bool {
	return h.r.Source().Focused(tag)
}

const testLink = "https://www.youtube.com/watch?v=dQw4w9WgXcQ"

func TestHomeStartsWithFocusedField(t *testing.T) {
	h := newUIHarness(t)
	if !h.focused(&h.u.home.field.editor) {
		t.Fatal("the link field does not have the focus")
	}
	if got := h.u.Title(); !strings.HasPrefix(got, "Enter Link - ytBATCH ") {
		t.Fatalf("title %q", got)
	}
}

func TestHomeEnterRunsTheText(t *testing.T) {
	tests := []struct {
		text     string
		want     screenID
		cleared  bool
		opened   bool
		closeWin bool
	}{
		{text: testLink, want: scrAction},
		{text: "p", want: scrPreferences, cleared: true},
		{text: " P ", want: scrPreferences, cleared: true},
		{text: "d", want: scrHome, cleared: true, opened: true},
		{text: "X", want: scrHome, cleared: true, closeWin: true},
		{text: "", want: scrHome},
	}
	for _, tt := range tests {
		h := newUIHarness(t)
		h.setText(tt.text)
		h.queue(key.Event{Name: key.NameReturn, State: key.Press})
		if h.u.cur != scrHome {
			t.Fatalf("%q: Enter down already ran the action", tt.text)
		}
		h.queue(key.Event{Name: key.NameReturn, State: key.Release})
		if h.u.cur != tt.want {
			t.Errorf("%q: on screen %q, want %q", tt.text, h.u.cur.title(), tt.want.title())
		}
		if got := h.text() == ""; got != tt.cleared && tt.text != "" {
			t.Errorf("%q: field cleared = %v, want %v", tt.text, got, tt.cleared)
		}
		if got := len(h.opened) > 0; got != tt.opened {
			t.Errorf("%q: opened folder = %v, want %v", tt.text, got, tt.opened)
		}
		if got := len(h.actions) > 0 && h.actions[0] == system.ActionClose; got != tt.closeWin {
			t.Errorf("%q: closed window = %v, want %v", tt.text, got, tt.closeWin)
		}
	}
}

func TestHomeEscCancelsEnter(t *testing.T) {
	h := newUIHarness(t)
	h.setText(testLink)
	h.queue(key.Event{Name: key.NameReturn, State: key.Press})
	if !h.u.home.action.down(&h.u.kb) {
		t.Fatal("the Action Menu cap is not down while Enter is held")
	}
	h.tap(key.NameEscape, 0)
	h.queue(key.Event{Name: key.NameReturn, State: key.Release})
	if h.u.cur != scrHome {
		t.Fatal("Enter ran after Esc")
	}
}

func TestHomeAltKeys(t *testing.T) {
	h := newUIHarness(t)
	h.tap("A", key.ModAlt)
	if h.u.cur != scrHome {
		t.Fatal("Alt+A ran with an empty field")
	}
	h.tap("P", key.ModAlt)
	if h.u.cur != scrPreferences {
		t.Fatal("Alt+P did not open Preferences")
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrHome || !h.focused(&h.u.home.field.editor) {
		t.Fatal("Esc did not go back to Home with the field focused")
	}

	h.setText(testLink)
	h.tap("A", key.ModAlt|key.ModCtrl) // AltGr
	if h.u.cur != scrHome {
		t.Fatal("AltGr+A ran Audio")
	}
	h.tap("A", 0)
	if h.u.cur != scrHome {
		t.Fatal("a plain A ran Audio")
	}
	h.tap("V", key.ModAlt)
	if h.u.cur != scrDownloadVideo {
		t.Fatal("Alt+V did not start the video download")
	}
	if h.text() != testLink {
		t.Fatal("the link is gone after Alt+V")
	}
	h.endDownload()
	h.tap("B", 0) // any key goes back to Home
	h.tap("D", key.ModAlt)
	if len(h.opened) != 1 || h.text() != testLink {
		t.Fatalf("Alt+D: opened %v, text %q", h.opened, h.text())
	}
}

func TestHomeAutoPaste(t *testing.T) {
	h := newUIHarness(t)
	h.u.SetFocused(true)
	h.frame()
	h.clipboard(testLink + "\r\n")
	f := &h.u.home.field
	if h.text() != testLink {
		t.Fatalf("text %q after auto-paste", h.text())
	}
	if start, end := f.editor.Selection(); min(start, end) != 0 || max(start, end) != f.editor.Len() {
		t.Fatal("the pasted link is not selected")
	}
	if !f.noticeShown() || f.notice != "Link pasted from clipboard" {
		t.Fatalf("notice %q shown=%v", f.notice, f.noticeShown())
	}

	// Editing the text hides the notice, also when the same text comes
	// back later, e.g. by a right click paste.
	f.editor.SetCaret(f.editor.Len(), f.editor.Len())
	f.editor.Insert("x")
	h.frame()
	if f.noticeShown() {
		t.Fatal("the notice is still shown after editing")
	}
	h.setText(testLink)
	if f.noticeShown() {
		t.Fatal("the old notice came back with the same text")
	}
	h.setText(testLink + "x")

	// Never overwrites text, never pastes something that is not a link.
	h.u.SetFocused(false)
	h.u.SetFocused(true)
	h.frame()
	if h.r.ClipboardRequested() {
		t.Fatal("the clipboard was read although the field has text")
	}
	h.setText("")
	h.u.SetFocused(false)
	h.u.SetFocused(true)
	h.frame()
	h.clipboard("just some words")
	if h.text() != "" {
		t.Fatalf("pasted %q, which is not a link", h.text())
	}
}

func TestHomeCtrlVSelectsAll(t *testing.T) {
	h := newUIHarness(t)
	h.setText("abc")
	h.u.home.field.editor.SetCaret(3, 3)
	h.tap("V", key.ModShortcut)
	h.clipboard("def")
	f := &h.u.home.field
	if h.text() != "abcdef" {
		t.Fatalf("text %q", h.text())
	}
	if f.editor.SelectionLen() != 6 {
		t.Fatal("the text is not selected after Ctrl+V")
	}
	if f.noticeShown() {
		t.Fatal("Ctrl+V showed a notice")
	}
}

func TestHomePasteButton(t *testing.T) {
	h := newUIHarness(t)
	h.setText("old")
	h.u.home.field.paste.fire = true // as if clicked
	h.frame()
	h.clipboard(testLink)
	f := &h.u.home.field
	if h.text() != testLink || f.notice != "Link pasted" || !f.noticeShown() {
		t.Fatalf("text %q notice %q", h.text(), f.notice)
	}
}

func TestHomeArrowsAndTyping(t *testing.T) {
	h := newUIHarness(t)
	hm := &h.u.home
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&hm.prefs) {
		t.Fatal("↓ from the empty field did not skip the dimmed rows")
	}
	h.tap(key.NameRightArrow, 0)
	if !h.focused(&hm.dir) {
		t.Fatal("→ did not move to Open Download Directory")
	}
	h.tap(key.NameUpArrow, 0)
	if !h.focused(&hm.field.editor) {
		t.Fatal("↑ did not go back to the field")
	}

	h.setText(testLink)
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&hm.audio) {
		t.Fatal("↓↓ from the field did not reach Audio")
	}
	h.queue(key.EditEvent{Text: "&x=1"})
	if h.text() != testLink+"&x=1" || !h.focused(&hm.field.editor) {
		t.Fatalf("typing on a row: text %q, field focused %v", h.text(), h.focused(&hm.field.editor))
	}
}

func TestHomeEscClearsThenExits(t *testing.T) {
	h := newUIHarness(t)
	h.setText(testLink)
	h.queue(key.Event{Name: key.NameEscape, State: key.Press})
	if h.text() != testLink {
		t.Fatal("Esc acted on key down")
	}
	h.queue(key.Event{Name: key.NameEscape, State: key.Release})
	if h.text() != "" || len(h.actions) != 0 {
		t.Fatalf("first Esc: text %q, actions %v; want an empty field and no exit", h.text(), h.actions)
	}
	if !h.focused(&h.u.home.field.editor) {
		t.Fatal("the field lost the focus")
	}
	h.tap(key.NameEscape, 0)
	if len(h.actions) != 1 || h.actions[0] != system.ActionClose {
		t.Fatalf("Esc on an empty field: actions %v, want close", h.actions)
	}
}

// Esc cancels a held Enter without emptying the field.
func TestHomeEscCancelsEnterKeepsText(t *testing.T) {
	h := newUIHarness(t)
	h.setText(testLink)
	h.queue(key.Event{Name: key.NameReturn, State: key.Press})
	h.queue(key.Event{Name: key.NameEscape, State: key.Press})
	h.queue(key.Event{Name: key.NameEscape, State: key.Release})
	h.queue(key.Event{Name: key.NameReturn, State: key.Release})
	if h.u.cur != scrHome || h.text() != testLink {
		t.Fatalf("screen %q, text %q", h.u.cur.title(), h.text())
	}
}

func TestHomeInvalidLink(t *testing.T) {
	old := pickSaying
	pickSaying = func(int) int { return 0 }
	t.Cleanup(func() { pickSaying = old })

	h := newUIHarness(t)
	f := &h.u.home.field
	h.setText("hello there")
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrHome {
		t.Fatal("Enter with text that is no link left Home")
	}
	if !f.noticeShown() || !f.noticeErr || f.notice != msgInvalidLink {
		t.Fatalf("first failure: notice %q err=%v shown=%v", f.notice, f.noticeErr, f.noticeShown())
	}
	// The text is cleared, as in the old console; Ctrl+Z brings it back.
	if h.text() != "" {
		t.Fatalf("text %q after Enter, want it cleared", h.text())
	}
	if !h.focused(&f.editor) {
		t.Fatal("the field lost the focus")
	}
	h.tap("Z", key.ModShortcut)
	if h.text() != "hello there" {
		t.Fatalf("Ctrl+Z gave %q", h.text())
	}
	// Again: the sayings, never the same one twice in a row.
	h.tap(key.NameReturn, 0)
	if f.notice != invalidSayings[0] || h.text() != "" {
		t.Fatalf("second failure: %q, text %q", f.notice, h.text())
	}
	h.setText("hello")
	h.tap("A", key.ModAlt)
	if h.u.cur != scrHome || f.notice != invalidSayings[1] || h.text() != "" {
		t.Fatalf("Alt+A: screen %q, notice %q, text %q", h.u.cur.title(), f.notice, h.text())
	}
	// A command letter is no link for Alt+A either.
	h.setText("p")
	h.tap("A", key.ModAlt)
	if h.u.cur != scrHome || h.text() != "" || !f.noticeShown() {
		t.Fatalf("Alt+A on %q: screen %q, text %q, notice %q", "p", h.u.cur.title(), h.text(), f.notice)
	}
	// Short text: cleared, with the plain message.
	for _, in := range []string{"ad", "l"} {
		h.setText(in)
		h.tap(key.NameReturn, 0)
		if h.text() != "" || f.notice != msgInvalidLink || !f.noticeShown() {
			t.Fatalf("Enter on %q: text %q, notice %q", in, h.text(), f.notice)
		}
	}
	// Typing hides it.
	h.setText("h")
	if f.noticeShown() {
		t.Fatal("the message is still shown after typing")
	}
	h.setText("URL")
	h.tap(key.NameReturn, 0)
	if f.notice != msgNeedLink {
		t.Fatalf("typing URL: %q", f.notice)
	}

	// A link works and ends the series.
	h.setText(testLink)
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrAction {
		t.Fatal("a link did not open the action menu")
	}
	h.tap(key.NameEscape, 0)
	h.setText("nope")
	h.tap(key.NameReturn, 0)
	if f.notice != msgInvalidLink {
		t.Fatalf("after a link worked: %q, want the plain message again", f.notice)
	}
}

func TestHomeLinkWithoutScheme(t *testing.T) {
	for _, in := range []string{"www.youtube.com/watch?v=dQw4w9WgXcQ", `"https://youtu.be/dQw4w9WgXcQ"`} {
		h := newUIHarness(t)
		h.setText(in)
		h.tap(key.NameReturn, 0)
		if h.u.cur != scrAction {
			t.Fatalf("%s: not accepted", in)
		}
		if strings.ContainsAny(h.text(), `"`) {
			t.Fatalf("%s: quotes not removed: %q", in, h.text())
		}
	}

	// The clipboard: links without a scheme too, but not any word with a
	// dot in it.
	for _, tt := range []struct {
		clip string
		want bool
	}{
		{"www.youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"youtube.com/watch?v=dQw4w9WgXcQ", true},
		{"notes.txt", false},
		{"ftp://example.com/file", false},
	} {
		h := newUIHarness(t)
		h.u.SetFocused(true)
		h.frame()
		h.clipboard(tt.clip)
		if got := h.text() != ""; got != tt.want {
			t.Errorf("auto-paste %q = %v, want %v", tt.clip, got, tt.want)
		}
	}
}

func TestHomeCtrlBackspace(t *testing.T) {
	h := newUIHarness(t)
	f := &h.u.home.field
	steps := []struct {
		name key.Name
		want string
	}{
		{key.NameDeleteBackward, "https://youtu.be/watch?v="},
		{key.NameDeleteBackward, "https://youtu.be/watch?v"},
		{key.NameDeleteBackward, "https://youtu.be/watch?"},
		{key.NameDeleteBackward, "https://youtu.be/watch"},
	}
	h.setText("https://youtu.be/watch?v=abc")
	f.editor.SetCaret(f.editor.Len(), f.editor.Len())
	for _, s := range steps {
		h.tap(s.name, key.ModCtrl)
		if h.text() != s.want {
			t.Fatalf("got %q, want %q", h.text(), s.want)
		}
	}

	h.setText("hello  world foo")
	f.editor.SetCaret(f.editor.Len(), f.editor.Len())
	h.tap(key.NameDeleteBackward, key.ModCtrl)
	h.tap(key.NameDeleteBackward, key.ModCtrl)
	if h.text() != "hello  " {
		t.Fatalf("Ctrl+Backspace over spaces: %q", h.text())
	}
	f.editor.SetCaret(0, 0)
	h.tap(key.NameDeleteForward, key.ModCtrl)
	if h.text() != "" {
		t.Fatalf("Ctrl+Delete: %q", h.text())
	}

	// A selection is deleted as a whole; Ctrl+Z brings it back.
	h.setText(testLink)
	f.editor.SetCaret(f.editor.Len(), 0)
	h.tap(key.NameDeleteBackward, key.ModCtrl)
	if h.text() != "" {
		t.Fatalf("Ctrl+Backspace on a selection: %q", h.text())
	}
	h.tap("Z", key.ModCtrl)
	if h.text() != testLink {
		t.Fatalf("Ctrl+Z after Ctrl+Backspace: %q", h.text())
	}
}

func TestHomeFocusLossDropsHeldKey(t *testing.T) {
	h := newUIHarness(t)
	h.setText(testLink)
	h.queue(key.Event{Name: "V", Modifiers: key.ModAlt, State: key.Press})
	h.u.SetFocused(false)
	h.queue(key.Event{Name: "V", Modifiers: key.ModAlt, State: key.Release})
	if h.u.cur != scrHome {
		t.Fatal("a key released while the window was not focused ran its action")
	}
}

// Back from the action menu, the link is selected, as after a paste, also
// when it was typed.
func TestLinkSelectedAfterBack(t *testing.T) {
	h := newUIHarness(t)
	h.setText("youtube.com/watch?v=dQw4w9WgXcQ")
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrAction {
		t.Fatalf("Enter opened %q", h.u.screenTitle())
	}
	h.tap("B", 0)
	start, end := h.u.home.field.editor.Selection()
	if n := h.u.home.field.editor.Len(); h.u.cur != scrHome || min(start, end) != 0 || max(start, end) != n {
		t.Fatalf("selection %d..%d of %d", start, end, n)
	}
}
