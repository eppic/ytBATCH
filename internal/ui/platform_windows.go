package ui

import (
	"syscall"
	"unsafe"

	"gioui.org/app"
	"gioui.org/io/event"
	"golang.org/x/sys/windows"
)

var (
	user32                = windows.NewLazySystemDLL("user32.dll")
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
	procCallWindowProcW   = user32.NewProc("CallWindowProcW")
	procGetKeyboardLayout = user32.NewProc("GetKeyboardLayout")
	procRegisterHotKey    = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey  = user32.NewProc("UnregisterHotKey")
	procMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	procMonitorFromRect   = user32.NewProc("MonitorFromRect")
	procGetMonitorInfoW   = user32.NewProc("GetMonitorInfoW")
	procGetWindowRect     = user32.NewProc("GetWindowRect")
	procGetForeground     = user32.NewProc("GetForegroundWindow")
)

const (
	gwlpWndProc     = ^uintptr(3) // GWLP_WNDPROC = -4
	wmKillFocus     = 0x0008
	wmGetMinMax     = 0x0024
	wmPosChanging   = 0x0046
	wmEnterSizeMove = 0x0231
	wmExitSizeMove  = 0x0232
	wmKeyDown       = 0x0100
	wmKeyUp         = 0x0101
	wmSysKeyDown    = 0x0104
	wmSysKeyUp      = 0x0105
	wmSysChar       = 0x0106
	wmSysCommand    = 0x0112
	wmHotKey        = 0x0312
	wmPointerUpdate = 0x0245
	wmPointerLeave  = 0x024A
	scKeyMenu       = 0xF100
	vkEscape        = 0x1B
	vkMenu          = 0x12 // Alt
	vkLMenu         = 0xA4
	vkRMenu         = 0xA5
	modAlt          = 0x0001
	modShift        = 0x0004
	modNoRepeat     = 0x4000

	monitorDefaultToNearest = 2
	swpNoSize               = 0x0001
	swpNoMove               = 0x0002
)

var (
	prevWndProc uintptr
	altEscHeld  bool // the Alt+Esc hotkeys are registered
	sizeMove    bool // the user moves or resizes the window
)

// platformEvent handles window events that only exist on Windows.
func platformEvent(e event.Event) {
	if v, ok := e.(app.Win32ViewEvent); ok && v.HWND != 0 && prevWndProc == 0 {
		prevWndProc, _, _ = procSetWindowLongPtrW.Call(v.HWND, gwlpWndProc, syscall.NewCallback(altWndProc))
		setWindowHWND(v.HWND)
		// The window's thread waits for this event to be handled, so a
		// call that sends it a message would deadlock: post instead.
		procPostMessageW.Call(v.HWND, wmRestorePlacement, 0, 0)
	}
}

// altWndProc keeps the Alt shortcuts (Alt+A, …) from beeping and keeps a
// lone Alt from opening the window menu, which would swallow the next key.
// Alt+Space still opens the window menu and Alt+F4 still closes.
//
// It also keeps the minimum size within the screen (fitMinSize) and the
// window on the screen when the zoom makes it grow (keepOnScreen).
//
// Esc cancels a held key, also while Alt is still down from Alt+A. Windows
// keeps Alt+Esc for itself (it sends the window to the back), so while Alt
// and another key are down, Alt+Esc is taken as a hotkey and passed on as
// Esc. Outside of that, Alt+Esc works as usual.
func altWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmRestorePlacement:
		restoreWindow(hwnd)
		return 0
	case wmDestroy:
		saveClosedWindow(hwnd)
		setWindowHWND(0)
	case wmSetTitle:
		applyTitle(hwnd)
		return 0
	case wmFitMinSize:
		fitToMinSize(hwnd)
		return 0
	case wmPointerLeave:
		// Gio ignores the mouse leaving the window, so rows and the scroll
		// bar under it stayed highlighted. Pass it on as a move to where
		// the mouse is now, outside: Gio then ends the hover. Gio focuses
		// its window on every move, so only while it has the focus.
		if fg, _, _ := procGetForeground.Call(); fg == hwnd {
			procCallWindowProcW.Call(prevWndProc, hwnd, wmPointerUpdate, wParam, lParam)
		}
	case wmSysKeyDown:
		if wParam != vkMenu && wParam != vkLMenu && wParam != vkRMenu && wParam != vkEscape {
			grabAltEsc(hwnd, true)
		}
	case wmSysKeyUp, wmKeyUp:
		if wParam == vkMenu || wParam == vkLMenu || wParam == vkRMenu {
			grabAltEsc(hwnd, false)
		}
	case wmKillFocus:
		grabAltEsc(hwnd, false)
	case wmHotKey:
		// Scan code 1 is Esc. The key up arrives as usual.
		procCallWindowProcW.Call(prevWndProc, hwnd, wmKeyDown, vkEscape, 0x00010001)
		return 0
	case wmSysChar:
		if wParam != ' ' {
			return 0
		}
	case wmSysCommand:
		if wParam&0xFFF0 == scKeyMenu && lParam == 0 {
			return 0
		}
	case wmGetMinMax:
		r, _, _ := procCallWindowProcW.Call(prevWndProc, hwnd, msg, wParam, lParam)
		fitMinSize(hwnd, lParam)
		return r
	case wmEnterSizeMove, wmExitSizeMove:
		sizeMove = msg == wmEnterSizeMove
	case wmPosChanging:
		r, _, _ := procCallWindowProcW.Call(prevWndProc, hwnd, msg, wParam, lParam)
		if !sizeMove {
			keepOnScreen(hwnd, lParam)
		}
		return r
	}
	r, _, _ := procCallWindowProcW.Call(prevWndProc, hwnd, msg, wParam, lParam)
	return r
}

type winPoint struct{ x, y int32 }

type winRect struct{ left, top, right, bottom int32 }

type minMaxInfo struct {
	reserved, maxSize, maxPosition, minTrackSize, maxTrackSize winPoint
}

type monitorInfo struct {
	size          uint32
	monitor, work winRect
	flags         uint32
}

type windowPos struct {
	hwnd, insertAfter uintptr
	x, y, cx, cy      int32
	flags             uint32
}

// workArea is the part of the window's screen that the taskbar leaves.
func workArea(hwnd uintptr) (winRect, bool) {
	mon, _, _ := procMonitorFromWindow.Call(hwnd, monitorDefaultToNearest)
	return monitorWork(mon)
}

func monitorWork(mon uintptr) (winRect, bool) {
	mi := monitorInfo{size: uint32(unsafe.Sizeof(monitorInfo{}))}
	if ok, _, _ := procGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); ok == 0 {
		return winRect{}, false
	}
	return mi.work, true
}

// keepOnScreen moves the window back onto the screen when it grows by
// itself, because a larger zoom raised the minimum size (fitToMinSize). When the user
// resizes it, it stays where it is.
func keepOnScreen(hwnd, lParam uintptr) {
	// lParam points to memory of Windows, not of Go.
	wp := *(**windowPos)(unsafe.Pointer(&lParam))
	if wp.flags&swpNoSize != 0 {
		return
	}
	var cur winRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&cur))); ok == 0 {
		return
	}
	if wp.cx <= cur.right-cur.left && wp.cy <= cur.bottom-cur.top {
		return // not larger
	}
	x, y := wp.x, wp.y
	if wp.flags&swpNoMove != 0 {
		x, y = cur.left, cur.top
	}
	// The screen the window goes to, e.g. after Win+Shift+Arrow.
	to := winRect{x, y, x + wp.cx, y + wp.cy}
	mon, _, _ := procMonitorFromRect.Call(uintptr(unsafe.Pointer(&to)), monitorDefaultToNearest)
	work, ok := monitorWork(mon)
	if !ok {
		return
	}
	nx := max(min(x, work.right-wp.cx), work.left)
	ny := max(min(y, work.bottom-wp.cy), work.top)
	if nx != x || ny != y {
		wp.x, wp.y = nx, ny
		wp.flags &^= swpNoMove
	}
}

// fitMinSize sets the minimum window size (ours, once set; see
// setWindowMinSize) and keeps it within the screen's work area. A large
// zoom can ask for more than the screen has; then Home scrolls.
func fitMinSize(hwnd, lParam uintptr) {
	// lParam points to memory of Windows, not of Go.
	mm := *(**minMaxInfo)(unsafe.Pointer(&lParam))
	if w, h, ok := minSizePx(hwnd); ok {
		mm.minTrackSize = winPoint{w, h}
	}
	work, ok := workArea(hwnd)
	if !ok {
		return
	}
	mm.minTrackSize.x = min(mm.minTrackSize.x, work.right-work.left)
	mm.minTrackSize.y = min(mm.minTrackSize.y, work.bottom-work.top)
}

// grabAltEsc registers Alt+Esc and Alt+Shift+Esc as hotkeys of the window,
// or gives them back to Windows. It runs on the window's thread, as
// RegisterHotKey requires.
func grabAltEsc(hwnd uintptr, on bool) {
	if on == altEscHeld {
		return
	}
	altEscHeld = on
	if on {
		procRegisterHotKey.Call(hwnd, 1, modAlt|modNoRepeat, vkEscape)
		procRegisterHotKey.Call(hwnd, 2, modAlt|modShift|modNoRepeat, vkEscape)
		return
	}
	procUnregisterHotKey.Call(hwnd, 1)
	procUnregisterHotKey.Call(hwnd, 2)
}

// isoKeyboard guesses from the keyboard layout whether the Enter key has
// the tall ISO shape. Windows only knows the layout, not the physical
// keyboard: US English, Chinese and Korean layouts usually sit on ANSI
// keyboards, almost all others on ISO keyboards.
func isoKeyboard() bool {
	hkl, _, _ := procGetKeyboardLayout.Call(0)
	lang := uint16(hkl)
	switch lang {
	case 0x0409, 0x1009, 0x0C09, 0x1409: // English: US, Canada, Australia, New Zealand
		return false
	}
	switch lang & 0x3FF { // primary language
	case 0x04, 0x12: // Chinese, Korean
		return false
	}
	return true
}
