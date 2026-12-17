package shortcut

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
)

// The COM objects behind .lnk files: ShellLink with its IShellLinkW and
// IPersistFile interfaces.
var (
	clsidShellLink  = windows.GUID{Data1: 0x00021401, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIShellLinkW  = windows.GUID{Data1: 0x000214F9, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}
	iidIPersistFile = windows.GUID{Data1: 0x0000010B, Data4: [8]byte{0xC0, 0, 0, 0, 0, 0, 0, 0x46}}

	ole32                = windows.NewLazySystemDLL("ole32.dll")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")
)

const (
	clsctxInprocServer = 1
	stgmRead           = 0
	maxPath            = 32768
)

// Method numbers in the interfaces' tables (IUnknown takes 0–2).
const (
	mRelease = 2

	slGetPath             = 3
	slGetWorkingDirectory = 8
	slSetWorkingDirectory = 9
	slGetIconLocation     = 16
	slSetIconLocation     = 17
	slSetPath             = 20

	pfLoad = 5
	pfSave = 6
)

// comObj is a COM interface pointer: an object whose first word points
// to its method table.
type comObj struct{ p *comIface }

type comIface struct{ vtbl *[32]uintptr }

func (o comObj) call(method int, args ...uintptr) error {
	fn := o.p.vtbl[method]
	hr, _, _ := syscall.SyscallN(fn, append([]uintptr{uintptr(unsafe.Pointer(o.p))}, args...)...)
	if int32(hr) < 0 {
		return fmt.Errorf("COM error 0x%08X", uint32(hr))
	}
	return nil
}

func (o comObj) release() { o.call(mRelease) }

// withLink runs fn with a new ShellLink object and its IPersistFile.
func withLink(fn func(sl, pf comObj) error) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	// S_FALSE: COM was already on for this thread; it still needs the
	// CoUninitialize. RPC_E_CHANGED_MODE: on in another mode; ShellLink
	// works there too, but that CoInitialize is not ours to undo.
	switch err := windows.CoInitializeEx(0, windows.COINIT_APARTMENTTHREADED); err {
	case nil, syscall.Errno(windows.S_FALSE):
		defer windows.CoUninitialize()
	case syscall.Errno(windows.RPC_E_CHANGED_MODE):
	default:
		return err
	}
	var sl comObj
	hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsidShellLink)), 0, clsctxInprocServer,
		uintptr(unsafe.Pointer(&iidIShellLinkW)), uintptr(unsafe.Pointer(&sl.p)))
	if int32(hr) < 0 {
		return fmt.Errorf("ShellLink: COM error 0x%08X", uint32(hr))
	}
	defer sl.release()
	var pf comObj
	// QueryInterface is method 0.
	if err := sl.call(0, uintptr(unsafe.Pointer(&iidIPersistFile)), uintptr(unsafe.Pointer(&pf.p))); err != nil {
		return err
	}
	defer pf.release()
	return fn(sl, pf)
}

func utf16(s string) *uint16 {
	p, _ := windows.UTF16PtrFromString(s)
	return p
}

// Read returns what the shortcut at path points to.
func Read(path string) (Link, error) {
	var l Link
	err := withLink(func(sl, pf comObj) error {
		if err := pf.call(pfLoad, uintptr(unsafe.Pointer(utf16(path))), stgmRead); err != nil {
			return err
		}
		buf := make([]uint16, maxPath)
		if err := sl.call(slGetPath, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0); err != nil {
			return err
		}
		l.Target = windows.UTF16ToString(buf)
		clear(buf)
		if sl.call(slGetWorkingDirectory, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf))) == nil {
			l.Dir = windows.UTF16ToString(buf)
		}
		clear(buf)
		var idx int32
		if sl.call(slGetIconLocation, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), uintptr(unsafe.Pointer(&idx))) == nil {
			l.Icon, l.IconIdx = windows.UTF16ToString(buf), int(idx)
		}
		return nil
	})
	return l, err
}

// Write creates or replaces the shortcut at path.
func Write(path string, l Link) error {
	return withLink(func(sl, pf comObj) error {
		if err := sl.call(slSetPath, uintptr(unsafe.Pointer(utf16(l.Target)))); err != nil {
			return err
		}
		if err := sl.call(slSetWorkingDirectory, uintptr(unsafe.Pointer(utf16(l.Dir)))); err != nil {
			return err
		}
		icon := l.Icon
		if icon == "" {
			icon = l.Target
		}
		if err := sl.call(slSetIconLocation, uintptr(unsafe.Pointer(utf16(icon))), uintptr(l.IconIdx)); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return pf.call(pfSave, uintptr(unsafe.Pointer(utf16(path))), 1)
	})
}

// Places are the folders where ytBATCH's shortcuts live: the Desktop
// (also the old %USERPROFILE%\Desktop that 2.x used, if the Desktop moved,
// e.g. into OneDrive) and the Start menu's Programs.
func Places() []string {
	var out []string
	add := func(p string) {
		if p != "" && !slices.ContainsFunc(out, func(q string) bool { return strings.EqualFold(p, q) }) {
			out = append(out, p)
		}
	}
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Desktop, 0); err == nil {
		add(p)
	}
	if home, err := os.UserHomeDir(); err == nil {
		add(filepath.Join(home, "Desktop"))
	}
	if p, err := windows.KnownFolderPath(windows.FOLDERID_Programs, 0); err == nil {
		add(p)
	}
	return out
}
