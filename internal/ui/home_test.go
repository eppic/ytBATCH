package ui

import (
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
)

// uiHarness runs the whole UI against a real input router.
type uiHarness struct {
	t       *testing.T
	r       input.Router
	ops     op.Ops
	now     time.Time
	u       *UI
	actions []system.Action
	opened  []string
}

func newUIHarness(t *testing.T) *uiHarness {
	h := &uiHarness{t: t, now: time.Unix(1000, 0)}
	h.u = New(func(a system.Action) { h.actions = append(h.actions, a) })
	old := openFolder
	openFolder = func(dir string) { h.opened = append(h.opened, dir) }
	t.Cleanup(func() { openFolder = old })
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
		Constraints: layout.Exact(image.Pt(880, 600)),
	}
	h.u.Layout(gtx)
	h.r.Frame(&h.ops)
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
	h.tap("B", 0)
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
