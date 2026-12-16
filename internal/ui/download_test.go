package ui

import (
	"errors"

	"context"
	"gioui.org/io/key"
	"testing"
	"time"

	"github.com/eppic/ytBATCH/internal/ytdlp"
)

// fakeDownload replaces yt-dlp: a download runs until h.endDownload.
func (h *uiHarness) fakeDownload(t *testing.T) {
	old := runDownload
	h.dlEnd = make(chan error, 1)
	runDownload = func(ctx context.Context, r ytdlp.Request, cookies bool, emit func(ytdlp.Event)) error {
		emit(ytdlp.Event{Title: "Me at the zoo", Phase: "Downloading"})
		select {
		case err := <-h.dlEnd:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	h.u.st.s.OutputPath = t.TempDir()
	t.Cleanup(func() {
		runDownload = old
		// A download still running ends with its test.
		if c := h.u.download.cancel; c != nil {
			c()
		}
	})
}

// endDownload lets the running download succeed and waits for its end.
func (h *uiHarness) endDownload() {
	h.dlEnd <- nil
	h.waitDownload()
}

func (h *uiHarness) waitDownload() {
	select {
	case <-h.u.download.shared.done:
	case <-time.After(2 * time.Second):
		h.t.Fatal("the download did not end")
	}
	h.frame()
}

func TestDownloadCancelNeedsHold(t *testing.T) {
	h := newUIHarness(t)
	h.toAction()
	h.tap("A", 0)
	if h.u.cur != scrDownloadAudio || h.u.download.state != dlRunning {
		t.Fatalf("A opened %q", h.u.screenTitle())
	}
	// A short Esc does nothing.
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrDownloadAudio || h.u.download.state != dlRunning {
		t.Fatal("a short Esc cancelled or left")
	}
	// Held for the hold time, it cancels.
	h.queue(key.Event{Name: key.NameEscape, State: key.Press})
	h.now = h.now.Add(2100 * time.Millisecond)
	h.frame()
	h.waitDownload()
	if h.u.download.state != dlCancelled || h.u.download.phase != "Cancelled" || h.u.cur != scrDownloadAudio {
		t.Fatalf("held Esc: state %v on %q", h.u.download.state, h.u.screenTitle())
	}
	// The held key's release does not continue; the next key does.
	h.queue(key.Event{Name: key.NameEscape, State: key.Release})
	if h.u.cur != scrDownloadAudio {
		t.Fatal("releasing the held Esc left the screen")
	}
	h.tap(key.NameSpace, 0)
	if h.u.cur != scrHome {
		t.Fatalf("any key went to %q", h.u.screenTitle())
	}
}

func TestDownloadFailsAndOpensFolder(t *testing.T) {
	h := newUIHarness(t)
	h.u.st.s.OpenFolderAfterDownload = true
	h.toAction()
	h.tap("V", 0)
	h.tap("D", 0)
	if len(h.opened) != 1 {
		t.Fatalf("D opened %v", h.opened)
	}
	h.dlEnd <- errors.New("[youtube] x: Video unavailable")
	h.waitDownload()
	d := &h.u.download
	h.frame()
	if d.state != dlFailed || d.phase != "Failed" || d.err != "[youtube] x: Video unavailable" || len(h.opened) != 1 {
		t.Fatalf("state %v, err %q, opened %v", d.state, d.err, h.opened)
	}
	h2 := newUIHarness(t)
	h2.u.st.s.OpenFolderAfterDownload = true
	h2.toAction()
	h2.tap("V", 0)
	h2.endDownload()
	if h2.u.download.state != dlDone || len(h2.opened) != 1 {
		t.Fatalf("done: state %v, opened %v", h2.u.download.state, h2.opened)
	}
}

func TestDownloadCloseAsksFirst(t *testing.T) {
	h := newUIHarness(t)
	if !h.u.AllowClose(h.now) {
		t.Fatal("Home did not allow closing")
	}
	h.toAction()
	h.tap("A", 0)
	if h.u.AllowClose(h.now) {
		t.Fatal("the first close request during a download closed")
	}
	if !h.u.AllowClose(h.now.Add(time.Second)) {
		t.Fatal("the second close request did not close")
	}
	// After a while the first request is forgotten.
	if h.u.AllowClose(h.now.Add(10 * time.Second)) {
		t.Fatal("a late second request closed")
	}
	h.endDownload()
	if !h.u.AllowClose(h.now.Add(11 * time.Second)) {
		t.Fatal("closing after the download was asked")
	}
}

func TestDownloadArrowsMove(t *testing.T) {
	h := newUIHarness(t)
	h.toAction()
	h.tap("A", 0)
	d := &h.u.download
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&d.output) {
		t.Fatal("↓ did not reach Hide Output")
	}
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameRightArrow, 0)
	if !h.focused(&d.openDir) {
		t.Fatal("↓ → did not reach Open Download Directory")
	}
	h.endDownload()
	// After the end the arrows still move and do not continue.
	h.tap(key.NameUpArrow, 0)
	h.tap(key.NameDownArrow, 0)
	if h.u.cur != scrDownloadAudio {
		t.Fatalf("an arrow key went to %q", h.u.screenTitle())
	}
	if !h.focused(&d.openDir) {
		t.Fatal("the arrows lost Open Download Directory")
	}
	h.tap(key.NameReturn, 0)
	if h.u.cur != scrDownloadAudio || len(h.opened) != 1 {
		t.Fatalf("Enter on Open Download Directory: %q, opened %q", h.u.screenTitle(), h.opened)
	}
	// With a button focused, Esc continues.
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrHome {
		t.Fatalf("Esc went to %q", h.u.screenTitle())
	}
}

func TestDownloadKind(t *testing.T) {
	for _, c := range []struct {
		d    download
		want string
	}{
		{download{req: ytdlp.Request{Audio: true, Format: "mp3"}}, "AUDIO · MP3"},
		{download{req: ytdlp.Request{Audio: true, Format: "mp3"}, count: 12}, "AUDIO · MP3 · PLAYLIST"},
		{download{req: ytdlp.Request{Spec: "137+bestaudio/137", SpecName: "137"}}, "VIDEO · FORMAT 137"},
		{download{req: ytdlp.Request{Spec: "bestaudio+bestaudio/bestaudio", SpecName: "bestaudio", SpecTyped: true}}, "FORMAT bestaudio"},
	} {
		if got := c.d.kind(); got != c.want {
			t.Errorf("kind = %q, want %q", got, c.want)
		}
	}
}
