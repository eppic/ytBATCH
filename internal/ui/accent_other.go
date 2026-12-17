//go:build !windows

package ui

import "image/color"

// systemAccent is not read on other systems yet. Linux will use the XDG
// desktop portal (org.freedesktop.appearance accent-color).
func systemAccent() (color.NRGBA, bool) {
	return color.NRGBA{}, false
}
