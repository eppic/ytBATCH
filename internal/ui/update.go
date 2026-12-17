package ui

import (
	"context"
	"errors"
	"os"
	"runtime"
	"sync/atomic"
	"time"

	"gioui.org/io/system"

	"github.com/eppic/ytBATCH/internal/selfupdate"
	"github.com/eppic/ytBATCH/internal/version"
)

// The real update check and self-update behind the banner (phase B step
// 2). The tools part of the check comes in step 3.

func updateSource() selfupdate.Source { return selfupdate.GitHub("ytBATCH/" + version.Version) }

// checkUpdates checks for a newer ytBATCH; n counts the checks of this
// session. Replaced in tests.
var checkUpdates = func(n int) checkResult {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	v, err := updateSource().Latest(ctx, version.Version)
	switch {
	case errors.Is(err, selfupdate.ErrOffline):
		return checkResult{err: "no internet connection"}
	case err != nil:
		return checkResult{err: err.Error()}
	case v != "" && selfupdate.Newer(v, version.Version):
		return checkResult{version: v}
	}
	return checkResult{}
}

// downloadUpdate fetches ytBATCH ver next to the running exe and checks
// it. Replaced in tests.
var downloadUpdate = func(ctx context.Context, ver string, progress func(done, total int64)) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	_, err = updateSource().Download(ctx, ver, runtime.GOARCH, exe, progress)
	return err
}

// restartUpdate puts the downloaded exe in place and starts it. It
// returns nil once the new version runs; then this one ends. If the new
// one does not start, the old exe is put back. Replaced in tests.
var restartUpdate = func() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err := selfupdate.Swap(exe, selfupdate.NewPath(exe)); err != nil {
		return err
	}
	// The first start of a new exe can take a while: virus scanners
	// check it first (about 15 s seen in the VM).
	if err := selfupdate.StartNew(context.Background(), exe, 90*time.Second); err != nil {
		if err2 := selfupdate.Undo(exe); err2 != nil {
			return errors.Join(err, err2)
		}
		return err
	}
	return nil
}

// updateRun is a running update: the download, then the restart.
type updateRun struct {
	version    string
	cancel     context.CancelFunc
	done       atomic.Int64
	total      atomic.Int64
	downloaded chan error // the download ended: nil = done and checked
	restarted  chan error // the restart ended: nil = the new version runs
	restarting bool
}

// progress is the download's share, 0 to 1.
func (r *updateRun) progress() float32 {
	if r.restarting {
		return 1
	}
	if t := r.total.Load(); t > 0 {
		return min(float32(r.done.Load())/float32(t), 1)
	}
	return 0
}

// startUpdate downloads ytBATCH b.version in the background.
func (u *UI) startUpdate() {
	b := &u.banner
	ctx, cancel := context.WithCancel(context.Background())
	r := &updateRun{version: b.version, cancel: cancel, downloaded: make(chan error, 1), restarted: make(chan error, 1)}
	b.upd = r
	wake, download := u.wake, downloadUpdate
	go func() {
		r.downloaded <- download(ctx, r.version, func(done, total int64) {
			r.done.Store(done)
			r.total.Store(total)
		})
		if wake != nil {
			wake()
		}
	}()
}

// stopUpdate stops the download; the running version stays.
func (u *UI) stopUpdate() {
	b := &u.banner
	if b.upd != nil && !b.upd.restarting {
		b.upd.cancel()
		b.upd = nil
		b.kind = bannerAvailable
	}
}

// tickUpdate moves a running update on: after the download it saves the
// window and restarts; when the new version runs, this one closes.
func (u *UI) tickUpdate() {
	b := &u.banner
	r := b.upd
	if r == nil {
		return
	}
	select {
	case err := <-r.downloaded:
		if err != nil {
			b.upd = nil
			u.updateFailed("update failed: " + err.Error())
			return
		}
		r.restarting = true
		// The new version opens where this window is now.
		if w, ok := currentWindow(); ok {
			u.SaveWindow(w)
		}
		wake, restart := u.wake, restartUpdate
		go func() {
			r.restarted <- restart()
			if wake != nil {
				wake()
			}
		}()
	case err := <-r.restarted:
		b.upd = nil
		if err != nil {
			u.updateFailed("the new version did not start; " + version.Version + " stays")
			return
		}
		u.perform(system.ActionClose)
	default:
	}
}

func (u *UI) updateFailed(why string) {
	b := &u.banner
	b.kind, b.err = bannerFailed, why
	b.last = why
}

// afterUpdate runs in a freshly updated ytBATCH once its window shows: it
// tells the old version that it runs, and removes the old exe once that
// one has ended.
func afterUpdate(readyFile string) {
	selfupdate.Ready(readyFile)
	if exe, err := os.Executable(); err == nil {
		go selfupdate.RemoveOld(exe)
	}
}

// showMigrated says once, after the update from 2.x, what changed.
func (u *UI) showMigrated(from string) {
	home := func() { u.show(scrHome) }
	text := []string{
		"ytBATCH was updated from " + from + " to " + version.Version + ". It is a new program now, but works as before: paste a link, pick Audio or Video.",
		"Your settings and files from the old version were taken over.",
		"The queue is not part of 3.0 yet. It comes back soon.",
	}
	if from == "" {
		text[0] = "ytBATCH was updated to " + version.Version + ". It is a new program now, but works as before: paste a link, pick Audio or Video."
	}
	u.openMenu(menuScreen{
		title:   "Welcome",
		heading: "Welcome to ytBATCH 3",
		text:    text,
		items: []choice{
			{key: "C", label: "Continue...", do: home},
			{key: "N", label: "What's New...", do: func() {
				openURL("https://github.com/eppic/ytBATCH/releases/tag/" + version.Version)
				home()
			}},
		},
		back: home,
		esc:  "continue",
	}, 0)
}
