package ui

import (
	"syscall"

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
)

const (
	gwlpWndProc  = ^uintptr(3) // GWLP_WNDPROC = -4
	wmKillFocus  = 0x0008
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
	wmSysChar    = 0x0106
	wmSysCommand = 0x0112
	wmHotKey     = 0x0312
	scKeyMenu    = 0xF100
	vkEscape     = 0x1B
	vkMenu       = 0x12 // Alt
	vkLMenu      = 0xA4
	vkRMenu      = 0xA5
	modAlt       = 0x0001
	modShift     = 0x0004
	modNoRepeat  = 0x4000
)

var (
	prevWndProc uintptr
	altEscHeld  bool // the Alt+Esc hotkeys are registered
)

// platformEvent handles window events that only exist on Windows.
func platformEvent(e event.Event) {
	if v, ok := e.(app.Win32ViewEvent); ok && v.HWND != 0 && prevWndProc == 0 {
		prevWndProc, _, _ = procSetWindowLongPtrW.Call(v.HWND, gwlpWndProc, syscall.NewCallback(altWndProc))
	}
}

// altWndProc keeps the Alt shortcuts (Alt+A, …) from beeping and keeps a
// lone Alt from opening the window menu, which would swallow the next key.
// Alt+Space still opens the window menu and Alt+F4 still closes.
//
// Esc cancels a held key, also while Alt is still down from Alt+A. Windows
// keeps Alt+Esc for itself (it sends the window to the back), so while Alt
// and another key are down, Alt+Esc is taken as a hotkey and passed on as
// Esc. Outside of that, Alt+Esc works as usual.
func altWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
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
	}
	r, _, _ := procCallWindowProcW.Call(prevWndProc, hwnd, msg, wParam, lParam)
	return r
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
