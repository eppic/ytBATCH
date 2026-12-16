package ui

import (
	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/text"

	"github.com/eppic/ytBATCH/internal/config"
)

// Run shows the main window and returns when it is closed.
func Run(w *app.Window) error {
	u := New(w.Perform)
	u.wake = w.Invalidate
	u.UseSettings(config.Path())
	minW, minH := u.MinSize()
	w.Option(
		app.Title(windowTitle(scrHome.title())),
		app.Size(defaultWinWidth, defaultWinHeight),
		app.MinSize(minW, minH),
		app.Decorated(false),
	)
	// Position, size and maximized are restored once the window exists.
	setRestoreWindow(u.RestoreWindow())
	u.StartUpdateCheck()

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
			if t := u.Title(); t != title {
				title = t
				w.Option(app.Title(t))
			}
			// The zoom changes the minimum size. Windows then also makes
			// the window larger if it is too small.
			if mw, mh := u.MinSize(); mw != minW || mh != minH {
				minW, minH = mw, mh
				w.Option(app.MinSize(mw, mh))
			}
			if first {
				first = false
				traceMark("first frame")
			}
		default:
			platformEvent(e)
		}
	}
}
