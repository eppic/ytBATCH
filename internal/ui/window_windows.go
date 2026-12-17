package ui

import (
	"math"
	"sync"
	"unsafe"

	"gioui.org/unit"
	"golang.org/x/sys/windows"

	"github.com/eppic/ytBATCH/internal/config"
)

var (
	procGetWindowPlacement = user32.NewProc("GetWindowPlacement")
	procSetWindowPlacement = user32.NewProc("SetWindowPlacement")
	procPostMessageW       = user32.NewProc("PostMessageW")
)

const (
	wmDestroy             = 0x0002
	wmRestorePlacement    = 0x8000 + 1 // WM_APP + 1
	swShowNormal          = 1
	swShowMinimized       = 2
	swShowMaximized       = 3
	wpfRestoreToMaximized = 0x0002
	monitorDefaultToNull  = 0
)

// windowPlacement is WINDOWPLACEMENT (44 bytes; SetWindowPlacement fails
// with any other length).
type windowPlacement struct {
	length, flags, showCmd uint32
	minPos, maxPos         winPoint
	normal                 winRect
}

var (
	restoreWin  config.Window // set before the window opens
	restoreSize bool          // restore the size and maximized
	restorePos  bool          // restore the position
	closedWin   config.Window // the window state when it closed
	closedOK    bool
)

// setRestoreWindow sets the window state to restore once the window
// exists, and which parts of it.
func setRestoreWindow(w config.Window, size, pos bool) {
	restoreWin, restoreSize, restorePos = w, size, pos
}

// closedWindow is the window state at the moment it closed.
func closedWindow() (config.Window, bool) { return closedWin, closedOK }

// restoreWindow puts the window where it was last time: position, size and
// maximized, as GetWindowPlacement saved them, or only the parts that are
// remembered; the rest stays where Windows put the window. A place that is
// on no screen any more (e.g. a monitor was removed) is left alone. It runs
// on the window's thread.
func restoreWindow(hwnd uintptr) {
	w := restoreWin
	if !restoreSize && !restorePos {
		return
	}
	var wp windowPlacement
	wp.length = uint32(unsafe.Sizeof(wp))
	if ok, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp))); ok == 0 {
		return
	}
	r := wp.normal
	if restoreSize {
		r.right, r.bottom = r.left+int32(w.Width), r.top+int32(w.Height)
	}
	if restorePos {
		r = winRect{int32(w.X), int32(w.Y), int32(w.X) + r.right - r.left, int32(w.Y) + r.bottom - r.top}
	}
	if mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&r)), monitorDefaultToNull); mon == 0 {
		return
	}
	wp = windowPlacement{showCmd: swShowNormal, normal: r}
	wp.length = uint32(unsafe.Sizeof(wp))
	if restoreSize && w.Maximized {
		wp.showCmd = swShowMaximized
	}
	procSetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp)))
}

// saveClosedWindow notes the window state while the window is destroyed.
func saveClosedWindow(hwnd uintptr) {
	closedWin, closedOK = placement(hwnd)
}

// currentWindow is the window state now, e.g. before an update restarts
// ytBATCH.
func currentWindow() (config.Window, bool) {
	winMu.Lock()
	hwnd := winHWND
	winMu.Unlock()
	if hwnd == 0 {
		return config.Window{}, false
	}
	return placement(hwnd)
}

func placement(hwnd uintptr) (config.Window, bool) {
	var wp windowPlacement
	wp.length = uint32(unsafe.Sizeof(wp))
	if ok, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp))); ok == 0 {
		return config.Window{}, false
	}
	r := wp.normal
	return config.Window{
		X: int(r.left), Y: int(r.top),
		Width: int(r.right - r.left), Height: int(r.bottom - r.top),
		Maximized: wp.showCmd == swShowMaximized ||
			(wp.showCmd == swShowMinimized && wp.flags&wpfRestoreToMaximized != 0),
	}, true
}

// Title and minimum size go to the window directly, not through Gio's
// Window.Option: every Option makes Gio call SetWindowPos with its stored
// size and ShowWindow(SW_SHOWNORMAL), which undoes Aero Snap (a window
// docked to half the screen jumped back on the next screen switch, because
// each screen has its own title).

var (
	procSetWindowTextW  = user32.NewProc("SetWindowTextW")
	procSetWindowPos    = user32.NewProc("SetWindowPos")
	procGetDpiForWindow = user32.NewProc("GetDpiForWindow")
	procIsZoomed        = user32.NewProc("IsZoomed")
	procIsIconic        = user32.NewProc("IsIconic")
)

const (
	wmSetTitle    = 0x8000 + 2 // WM_APP + 2
	wmFitMinSize  = 0x8000 + 3 // WM_APP + 3
	swpNoZOrder   = 0x0004
	swpNoActivate = 0x0010
	defaultDPI    = 96
)

var (
	winMu    sync.Mutex
	winHWND  uintptr // the window, once Gio reported it
	winTitle string
	winMin   [2]unit.Dp // the minimum size; 0 = Gio's own

	// The zoom made the window larger: its size before (grownFrom) and
	// after (grownTo). A smaller zoom brings it back, unless the user
	// resized it in between. Used on the window's thread only.
	grownFrom, grownTo winPoint
)

// setWindowHWND notes the window once it exists, or 0 when it is gone.
func setWindowHWND(hwnd uintptr) {
	winMu.Lock()
	winHWND = hwnd
	winMu.Unlock()
}

// setWindowTitle sets the window's title on its own thread. It reports
// false before the window exists; then Window.Option has to do it.
func setWindowTitle(t string) bool {
	winMu.Lock()
	h := winHWND
	winTitle = t
	winMu.Unlock()
	if h == 0 {
		return false
	}
	procPostMessageW.Call(h, wmSetTitle, 0, 0)
	return true
}

// setWindowMinSize sets the minimum window size and makes the window fit
// it (larger, or back to its size before a larger zoom). It reports false
// before the window exists.
func setWindowMinSize(w, h unit.Dp) bool {
	winMu.Lock()
	hwnd := winHWND
	winMin = [2]unit.Dp{w, h}
	winMu.Unlock()
	if hwnd == 0 {
		return false
	}
	procPostMessageW.Call(hwnd, wmFitMinSize, 0, 0)
	return true
}

// applyTitle runs on the window's thread.
func applyTitle(hwnd uintptr) {
	winMu.Lock()
	t := winTitle
	winMu.Unlock()
	p, err := windows.UTF16PtrFromString(t)
	if err != nil {
		return
	}
	procSetWindowTextW.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

// minSizePx is the minimum window size in pixels at the window's DPI,
// within the screen's work area (a large zoom can ask for more; then Home
// scrolls). ok is false while Gio's own minimum applies.
func minSizePx(hwnd uintptr) (w, h int32, ok bool) {
	winMu.Lock()
	m := winMin
	winMu.Unlock()
	if m[0] <= 0 || m[1] <= 0 {
		return 0, 0, false
	}
	dpi, _, _ := procGetDpiForWindow.Call(hwnd)
	if dpi == 0 {
		dpi = defaultDPI
	}
	w = int32(math.Ceil(float64(m[0]) * float64(dpi) / defaultDPI))
	h = int32(math.Ceil(float64(m[1]) * float64(dpi) / defaultDPI))
	if work, ok := workArea(hwnd); ok {
		w, h = min(w, work.right-work.left), min(h, work.bottom-work.top)
	}
	return w, h, true
}

// fitToMinSize makes the window as large as the minimum size, and when the
// minimum shrinks again, back to the size it had before. A maximized or
// minimized window is left alone: Windows applies the minimum when it is
// restored. It runs on the window's thread.
func fitToMinSize(hwnd uintptr) {
	mw, mh, ok := minSizePx(hwnd)
	if !ok {
		return
	}
	if z, _, _ := procIsZoomed.Call(hwnd); z != 0 {
		return
	}
	if i, _, _ := procIsIconic.Call(hwnd); i != 0 {
		return
	}
	var r winRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return
	}
	cur := winPoint{r.right - r.left, r.bottom - r.top}
	if grownTo != (winPoint{}) && cur != grownTo {
		grownFrom, grownTo = winPoint{}, winPoint{} // the user resized it
	}
	to := cur
	switch {
	case cur.x < mw || cur.y < mh:
		if grownFrom == (winPoint{}) {
			grownFrom = cur
		}
		to = winPoint{max(cur.x, mw), max(cur.y, mh)}
	case grownFrom != (winPoint{}):
		to = winPoint{max(grownFrom.x, mw), max(grownFrom.y, mh)}
	}
	if to == cur {
		return
	}
	grownTo = to
	if to == grownFrom {
		grownFrom, grownTo = winPoint{}, winPoint{}
	}
	// keepOnScreen moves it back onto the screen if it grows over the edge.
	procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(to.x), uintptr(to.y), swpNoMove|swpNoZOrder|swpNoActivate)
}
