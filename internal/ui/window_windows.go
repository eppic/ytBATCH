package ui

import (
	"unsafe"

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
	var wp windowPlacement
	wp.length = uint32(unsafe.Sizeof(wp))
	if ok, _, _ := procGetWindowPlacement.Call(hwnd, uintptr(unsafe.Pointer(&wp))); ok == 0 {
		return
	}
	r := wp.normal
	closedWin = config.Window{
		X: int(r.left), Y: int(r.top),
		Width: int(r.right - r.left), Height: int(r.bottom - r.top),
		Maximized: wp.showCmd == swShowMaximized ||
			(wp.showCmd == swShowMinimized && wp.flags&wpfRestoreToMaximized != 0),
	}
	closedOK = true
}
