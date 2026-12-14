package ui

import (
	"gioui.org/app"
	"gioui.org/op"
	"gioui.org/text"
)

// Run shows the main window and returns when it is closed.
func Run(w *app.Window) error {
	w.Option(
		app.Title(windowTitle(scrHome.title())),
		app.Size(defaultWinWidth, defaultWinHeight),
		app.MinSize(minWinWidth, minWinHeight), // zoom 100 %
		app.Decorated(false),
	)
	u := New(w.Perform)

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
	minW, minH := u.MinSize()
	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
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
