package ui

import (
	"image/color"

	"gioui.org/unit"
)

// Colors from the 3.0 design (3dot0-UI-PLAN.md, section 1).
var (
	colBackground = rgb(0x000000)
	colText       = rgb(0xF2F2F2)
	colHeading    = rgb(0xFFFFFF)
	colMuted      = rgb(0x8A8A8A)
	colSecondary  = rgb(0xA8A8A8)
	colError      = rgb(0xFF6B63) // e.g. "Invalid link.", the cancel confirmation

	colWinIcon        = rgb(0xBDBDBD)
	colWinIconHover   = rgb(0xFFFFFF)
	colWinButtonHover = rgb(0x1C1C1C)
	colCloseHover     = rgb(0xC42B1C)
)

// Sizes from the design, in dp (1 CSS px of the design = 1 dp).
const (
	titleBarHeight   unit.Dp = 36
	winButtonWidth   unit.Dp = 46
	winIconSize      unit.Dp = 10
	contentPaddingX  unit.Dp = 40
	narrowPaddingX   unit.Dp = 20  // below narrowWidth, e.g. on tiling window managers
	narrowWidth      unit.Dp = 480 // window width below the minimum size
	screenPadBottom  unit.Dp = 16  // below the key hints, the same on every screen
	logoSizeHome     unit.Dp = 56
	logoSizeSmall    unit.Dp = 28 // next to the link in the action menu
	defaultWinWidth  unit.Dp = 880
	defaultWinHeight unit.Dp = 600
	minWinWidth      unit.Dp = 560
	minWinHeight     unit.Dp = 575 // Home with the update banner and the longest message, see TestMinSizeFitsHome…
)

func rgb(c uint32) color.NRGBA {
	return color.NRGBA{R: uint8(c >> 16), G: uint8(c >> 8), B: uint8(c), A: 0xFF}
}
