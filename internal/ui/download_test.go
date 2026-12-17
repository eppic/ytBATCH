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

// A playlist link with Playlist off is not downloaded: a message says so,
// P downloads it with Playlist on, Esc goes back to where it started.
func TestDownloadPlaylistOff(t *testing.T) {
	h := newUIHarness(t)
	h.toAction()
	h.tap("S", 0) // an option that must survive the way back
	h.tap("A", 0)
	if h.u.download.req.Playlist {
		t.Fatal("Playlist is on without P")
	}
	h.dlEnd <- ytdlp.ErrPlaylist
	h.waitDownload()
	if h.u.cur != scrMenu || h.u.menu.heading != "Playlist" || h.u.screenTitle() != "Download Audio" {
		t.Fatalf("after the stop: %q (%q)", h.u.screenTitle(), h.u.menu.heading)
	}
	h.tap("P", 0)
	d := &h.u.download
	if h.u.cur != scrDownloadAudio || d.state != dlRunning || !d.req.Playlist || !d.req.Subs {
		t.Fatalf("P: %q, state %v, request %+v", h.u.screenTitle(), d.state, d.req)
	}
	h.endDownload()

	// Esc returns to the action menu with its options.
	h2 := newUIHarness(t)
	h2.toAction()
	h2.tap("S", 0)
	h2.tap("V", 0)
	h2.dlEnd <- ytdlp.ErrPlaylist
	h2.waitDownload()
	h2.tap(key.NameEscape, 0)
	if h2.u.cur != scrAction || !h2.u.action.subsOn || h2.u.action.playlistOn {
		t.Fatalf("Esc: %q, subs %v", h2.u.screenTitle(), h2.u.action.subsOn)
	}

	// From List All, Esc returns to the list.
	h3 := newUIHarness(t)
	h3.fakeFormats(t)
	h3.toList()
	h3.tap(key.NameDownArrow, 0)
	h3.tap(key.NameReturn, 0)
	if h3.u.cur != scrDownloadAudio && h3.u.cur != scrDownloadVideo {
		t.Fatalf("Enter opened %q", h3.u.screenTitle())
	}
	h3.dlEnd <- ytdlp.ErrPlaylist
	h3.waitDownload()
	h3.tap(key.NameEscape, 0)
	if h3.u.cur != scrListAll {
		t.Fatalf("Esc from List All's download: %q", h3.u.screenTitle())
	}
}

// While yt-dlp pauses, the status line says so; the next progress ends it.
func TestDownloadWaitText(t *testing.T) {
	sh := &dlShared{}
	for _, l := range []string{
		"[ytbatch-title] Me at the zoo",
		"[download] Sleeping 4.37 seconds as required by the site...",
	} {
		sh.add(ytdlp.ParseLine(l))
	}
	if sh.wait != "Waiting 5 s (the site asks for it)..." || sh.hasProg {
		t.Fatalf("wait %q, hasProg %v", sh.wait, sh.hasProg)
	}
	sh.add(ytdlp.ParseLine("[ytbatch] downloading|100|1000|NA|NA|NA|NA|10.0%|1KiB|1KiB/s|00:01"))
	if sh.wait != "" || !sh.hasProg {
		t.Fatalf("after progress: wait %q, hasProg %v", sh.wait, sh.hasProg)
	}
	sh.add(ytdlp.ParseLine("[download] Sleeping 3.00 seconds ..."))
	if sh.wait != "Waiting 3 s..." || sh.hasProg {
		t.Fatalf("own sleep: wait %q, hasProg %v", sh.wait, sh.hasProg)
	}
	sh.add(ytdlp.ParseLine("[Merger] Merging formats into x.mp4"))
	if sh.wait != "" {
		t.Fatalf("after merging: wait %q", sh.wait)
	}
}
