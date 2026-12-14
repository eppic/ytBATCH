package ui

import (
	"image/color"

	"golang.org/x/sys/windows/registry"
)

// systemAccent returns the user's Windows accent color. Windows keeps it
// in the registry as 0xAABBGGRR.
func systemAccent() (color.NRGBA, bool) {
	k, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\DWM`, registry.QUERY_VALUE)
	if err != nil {
		return color.NRGBA{}, false
	}
	defer k.Close()
	v, _, err := k.GetIntegerValue("AccentColor")
	if err != nil {
		return color.NRGBA{}, false
	}
	return color.NRGBA{R: uint8(v), G: uint8(v >> 8), B: uint8(v >> 16), A: 0xFF}, true
}
