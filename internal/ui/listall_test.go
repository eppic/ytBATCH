package ui

import (
	"context"
	"errors"
	"image"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/io/key"

	"github.com/eppic/ytBATCH/internal/ytdlp"
)

// testInfo is the parsed fixture of the ytdlp package.
func testInfo(t *testing.T) ytdlp.Info {
	t.Helper()
	data, err := os.ReadFile("../ytdlp/testdata/video.json")
	if err != nil {
		t.Fatal(err)
	}
	info, err := ytdlp.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

// fakeFormats replaces yt-dlp: it answers with the fixture and counts the
// runs. Tests set h.listFetch for other answers.
func (h *uiHarness) fakeFormats(t *testing.T) {
	old := fetchFormats
	info := testInfo(t)
	h.listFetch = func(ctx context.Context, link string, cookies bool) (ytdlp.Info, error) {
		return info, nil
	}
	fetchFormats = func(ctx context.Context, link string, cookies bool) (ytdlp.Info, error) {
		h.fetches.Add(1)
		return h.listFetch(ctx, link, cookies)
	}
	t.Cleanup(func() { fetchFormats = old })
}

// waitList runs frames until yt-dlp's answer is there.
func (h *uiHarness) waitList() {
	h.t.Helper()
	for range 1000 {
		h.frame()
		if h.u.listAll.state != listLoading {
			return
		}
		time.Sleep(time.Millisecond)
	}
	h.t.Fatal("List All is still loading")
}

// toList opens List All from the action menu.
func (h *uiHarness) toList() {
	h.t.Helper()
	h.toAction()
	h.tap("L", 0)
	if h.u.cur != scrListAll {
		h.t.Fatalf("L opened %q", h.u.cur.title())
	}
	h.waitList()
}

func (h *uiHarness) code() string { return h.u.listAll.field.Text() }

func TestListAllShowsFormats(t *testing.T) {
	h := newUIHarness(t)
	h.toList()
	l := &h.u.listAll
	info := testInfo(t)
	if l.state != listReady || len(l.rows) != len(info.Audio)+len(info.Video) {
		t.Fatalf("state %v, %d rows", l.state, len(l.rows))
	}
	if !strings.HasPrefix(h.u.Title(), "Choose Format - ") {
		t.Errorf("title %q", h.u.Title())
	}
	if !h.focused(&l.field) || l.sel != -1 || h.code() != "" {
		t.Error("CODE/ID is not focused and empty")
	}
	if got := l.summary(); got != "Pick a row or type an ID" {
		t.Errorf("summary %q", got)
	}
}

func TestListAllArrowsPick(t *testing.T) {
	h := newUIHarness(t)
	h.toList()
	l := &h.u.listAll
	h.tap(key.NameDownArrow, 0)
	first := l.rows[0].f.ID
	if l.sel != 0 || h.code() != first {
		t.Fatalf("↓: sel %d, code %q", l.sel, h.code())
	}
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameUpArrow, 0)
	h.tap(key.NameUpArrow, 0) // stays on the first row
	if l.sel != 0 || h.code() != first {
		t.Fatalf("↑: sel %d, code %q", l.sel, h.code())
	}
	h.tap(key.NamePageDown, 0)
	if l.sel != 10 {
		t.Fatalf("PageDown: sel %d", l.sel)
	}
	// Typing an ID picks its row; another text picks none.
	l.field.SetText("137")
	h.frame()
	if f, ok := l.picked(); !ok || f.ID != "137" {
		t.Fatalf("typed 137: picked %v %v", f.ID, ok)
	}
	if got := l.summary(); got != "137 · 1080p mp4 + best audio" {
		t.Errorf("summary %q", got)
	}
	l.field.SetText("137+140")
	h.frame()
	if l.sel != -1 || l.summary() != "137+140 · as typed" {
		t.Errorf("typed 137+140: sel %d, summary %q", l.sel, l.summary())
	}
}

func TestListAllDownloads(t *testing.T) {
	for _, tt := range []struct {
		code, title, spec string
	}{
		{"137", "Download Video", "137+bestaudio/137"},
		{"18", "Download Video", "18"},
		{"140", "Download Audio", "140"},
		{"bestvideo+bestaudio", "Download Video", "bestvideo+bestaudio"},
		{"999", "Download Video", "999+bestaudio/999"},
	} {
		h := newUIHarness(t)
		h.toList()
		l := &h.u.listAll
		l.field.SetText(tt.code)
		h.frame()
		h.queue(key.Event{Name: key.NameReturn, State: key.Press})
		if h.u.cur != scrListAll {
			t.Fatalf("%s: Enter down already ran", tt.code)
		}
		h.queue(key.Event{Name: key.NameReturn, State: key.Release})
		if h.u.cur != scrPlaceholder || h.u.stub.title != tt.title || l.chosen != tt.spec {
			t.Errorf("%s: on %q, chose %q", tt.code, h.u.screenTitle(), l.chosen)
		}
		// Back on List All, the formats are still there.
		h.tap(key.NameEscape, 0)
		if h.u.cur != scrListAll || l.state != listReady || h.code() != tt.code || h.fetches.Load() != 1 {
			t.Errorf("%s: back on %q, state %v, code %q, %d runs", tt.code, h.u.screenTitle(), l.state, h.code(), h.fetches.Load())
		}
	}
}

func TestListAllEnterWithoutID(t *testing.T) {
	h := newUIHarness(t)
	h.toList()
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrListAll || h.u.listAll.notice == "" {
		t.Fatal("Enter with an empty CODE/ID did not say why")
	}
	h.u.listAll.field.SetText("1")
	h.frame()
	if h.u.listAll.notice != "" {
		t.Error("the notice stays after typing")
	}
}

func TestListAllGoesBack(t *testing.T) {
	h := newUIHarness(t)
	h.toList()
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrAction {
		t.Fatalf("Esc went to %q", h.u.cur.title())
	}
	// The same link again: no second run of yt-dlp.
	h.tap("L", 0)
	if h.u.cur != scrListAll || h.u.listAll.state != listReady || h.fetches.Load() != 1 {
		t.Fatalf("second L: state %v, %d runs", h.u.listAll.state, h.fetches.Load())
	}
	// B and Backspace type into CODE/ID here.
	h.queue(key.EditEvent{Text: "b"})
	h.tap(key.NameDeleteBackward, 0)
	if h.u.cur != scrListAll {
		t.Fatal("B or Backspace left List All")
	}
	h.tap(key.NameEscape, 0)
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrHome {
		t.Fatalf("on %q", h.u.cur.title())
	}
	// From Home (Alt+L), Esc goes back to Home.
	h.tap("L", key.ModAlt)
	if h.u.cur != scrListAll {
		t.Fatalf("Alt+L opened %q", h.u.cur.title())
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrHome {
		t.Fatalf("Esc went to %q", h.u.cur.title())
	}
}

func TestListAllCancel(t *testing.T) {
	h := newUIHarness(t)
	var stopped atomic.Bool
	h.listFetch = func(ctx context.Context, link string, cookies bool) (ytdlp.Info, error) {
		<-ctx.Done()
		stopped.Store(true)
		return ytdlp.Info{}, ctx.Err()
	}
	h.toAction()
	h.tap("L", 0)
	if h.u.listAll.state != listLoading || h.u.escLabel() != "cancel" {
		t.Fatalf("state %v, Esc %q", h.u.listAll.state, h.u.escLabel())
	}
	// Enter waits for the list, also with an ID typed.
	h.tap(key.NameReturn, 0)
	h.u.listAll.field.SetText("137")
	h.frame()
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrListAll || h.u.listAll.notice != "" {
		t.Fatalf("Enter while loading: on %q, notice %q", h.u.screenTitle(), h.u.listAll.notice)
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrAction {
		t.Fatalf("Esc went to %q", h.u.cur.title())
	}
	for i := 0; i < 1000 && !stopped.Load(); i++ {
		time.Sleep(time.Millisecond)
	}
	if !stopped.Load() {
		t.Fatal("yt-dlp was not stopped")
	}
	// A cancelled run is not kept: L asks again.
	h.tap("L", 0)
	for i := 0; i < 1000 && h.fetches.Load() < 2; i++ {
		time.Sleep(time.Millisecond)
	}
	if h.fetches.Load() != 2 {
		t.Errorf("%d runs", h.fetches.Load())
	}
}

func TestListAllErrors(t *testing.T) {
	for _, err := range []error{ytdlp.ErrNotFound, errors.New("[youtube] x: Video unavailable")} {
		h := newUIHarness(t)
		h.listFetch = func(context.Context, string, bool) (ytdlp.Info, error) { return ytdlp.Info{}, err }
		h.toList()
		l := &h.u.listAll
		if l.state != listFailed || l.missing != errors.Is(err, ytdlp.ErrNotFound) || l.err != err.Error() {
			t.Errorf("%v: state %v, missing %v, err %q", err, l.state, l.missing, l.err)
		}
		if h.u.escLabel() != "go back" {
			t.Errorf("Esc %q", h.u.escLabel())
		}
		// Typing an ID still works.
		l.field.SetText("22")
		h.frame()
		h.tap(key.NameReturn, 0)
		if h.u.cur != scrPlaceholder || l.chosen != "22+bestaudio/22" {
			t.Errorf("%v: on %q, chose %q", err, h.u.screenTitle(), l.chosen)
		}
	}
}

func TestListAllCookies(t *testing.T) {
	h := newUIHarness(t)
	var got atomic.Bool
	h.listFetch = func(_ context.Context, _ string, cookies bool) (ytdlp.Info, error) {
		got.Store(cookies)
		return ytdlp.Info{}, nil
	}
	h.toAction()
	h.tap("C", 0)
	h.tap("L", 0)
	h.waitList()
	if !got.Load() {
		t.Error("Cookies TRUE did not reach yt-dlp")
	}
}

func TestListAllScrollsToPick(t *testing.T) {
	h := newUIHarness(t)
	h.size = image.Pt(880, 420)
	h.toList()
	l := &h.u.listAll
	h.tap(key.NameUpArrow, 0) // from no row: the last one
	h.frame()
	if l.sel != len(l.rows)-1 || l.scroll.off == 0 {
		t.Fatalf("sel %d, scrolled %d", l.sel, l.scroll.off)
	}
	for range len(l.rows) {
		h.tap(key.NameUpArrow, 0)
	}
	h.frame()
	if l.sel != 0 || l.scroll.off != 0 {
		t.Fatalf("sel %d, scrolled %d", l.sel, l.scroll.off)
	}
}

// At the minimum window size the footer and the hints leave room for the
// tables.
func TestListAllMinSize(t *testing.T) {
	h := newUIHarness(t)
	h.size = image.Pt(560, 520-36)
	h.toList()
	l := &h.u.listAll
	if l.scroll.view < 150 {
		t.Errorf("only %d px for the tables", l.scroll.view)
	}
}
