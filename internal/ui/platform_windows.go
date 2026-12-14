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
)

const (
	gwlpWndProc  = ^uintptr(3) // GWLP_WNDPROC = -4
	wmSysChar    = 0x0106
	wmSysCommand = 0x0112
	scKeyMenu    = 0xF100
)

var prevWndProc uintptr

// platformEvent handles window events that only exist on Windows.
func platformEvent(e event.Event) {
	if v, ok := e.(app.Win32ViewEvent); ok && v.HWND != 0 && prevWndProc == 0 {
		prevWndProc, _, _ = procSetWindowLongPtrW.Call(v.HWND, gwlpWndProc, syscall.NewCallback(altWndProc))
	}
}

// altWndProc keeps the Alt shortcuts (Alt+A, …) from beeping and keeps a
// lone Alt from opening the window menu, which would swallow the next key.
// Alt+Space still opens the window menu and Alt+F4 still closes.
func altWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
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
