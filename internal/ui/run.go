package ui

import (
	"time"

	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/eppic/ytBATCH/internal/config"
)

// Start is how ytBATCH was started.
type Start struct {
	Setup        SetupMode // the installer or the uninstaller instead of Home
	MigratedFrom string    // a 2.x version whose settings were just taken over; "" if none
	ReadyFile    string    // after a self-update: the file that tells the old version this one runs
}

// Run shows the main window and returns when it is closed.
func Run(w *app.Window, start Start) error {
	mode := start.Setup
	u := New(w.Perform)
	u.wake = w.Invalidate
	u.UseSettings(config.Path())
	minW, minH := u.MinSize()
	w.Option(
		app.Title(u.Title()),
		app.Size(defaultWinWidth, defaultWinHeight),
		app.MinSize(minW, minH),
		app.Decorated(false),
	)
	// Position, size and maximized are restored once the window exists.
	setRestoreWindow(u.RestoreWindow())
	if mode == SetupNone {
		u.StartUpdateCheck()
	}
	u.StartSetup(mode)
	if start.MigratedFrom != "" && mode == SetupNone {
		u.showMigrated(start.MigratedFrom)
	}

	// Index the system fonts in the background, so the first frame only
	// waits for the embedded font.
	sys := make(chan *text.Shaper, 1)
	go func() {
		traceMark("system fonts: start")
		sys <- NewSystemShaper()
		traceMark("system fonts: ready")
		w.Invalidate()
	}()

	var ops op.Ops
	first := true
	title := u.Title()
	for {
		switch e := w.Event().(type) {
		case *app.ClosingEvent:
			// A running download is not ended by one click on ×.
			if !u.AllowClose(time.Now()) {
				e.Abort()
				w.Invalidate()
			}
		case app.DestroyEvent:
			u.Shutdown() // ends a running yt-dlp
			if win, ok := closedWindow(); ok {
				u.SaveWindow(win)
			}
			return e.Err
		case app.ConfigEvent:
			u.SetMaximized(e.Config.Mode == app.Maximized)
			u.SetFocused(e.Config.Focused)
		case app.FrameEvent:
			select {
			case sh := <-sys:
				u.SetShaper(sh)
			default:
			}
			gtx := app.NewContext(&ops, e)
			u.Layout(gtx)
			e.Frame(gtx.Ops)
			// On Windows not through w.Option, which would undo Aero
			// Snap (window_windows.go).
			if t := u.Title(); t != title {
				title = t
				if !setWindowTitle(t) {
					w.Option(app.Title(t))
				}
			}
			// The zoom changes the minimum size. The window grows with
			// it, and shrinks back when the zoom gets smaller again.
			if mw, mh := u.MinSize(); mw != minW || mh != minH {
				minW, minH = mw, mh
				if !setWindowMinSize(mw, mh) {
					w.Option(app.MinSize(mw, mh))
				}
			}
			if first {
				first = false
				traceMark("first frame")
				if start.ReadyFile != "" {
					afterUpdate(start.ReadyFile)
				}
			}
		default:
			platformEvent(e)
		}
	}
}
