package ui

import (
	"image/color"
	"math"
)

// fallbackAccent is the Windows system blue, used when the system has no
// accent color.
var fallbackAccent = rgb(0x0078D4)

// readableAccent mixes c toward white in 10 % steps until its contrast on
// black is at least 6:1 (WCAG). #0078D4 becomes #3192DC.
func readableAccent(c color.NRGBA) color.NRGBA {
	c.A = 0xFF
	for i := 0; i < 30 && (luminance(c)+0.05)/0.05 < 6; i++ {
		c.R = mixToWhite(c.R)
		c.G = mixToWhite(c.G)
		c.B = mixToWhite(c.B)
	}
	return c
}

func mixToWhite(v uint8) uint8 {
	return uint8(math.Round(float64(v) + float64(255-v)*0.1))
}

// luminance is the WCAG relative luminance of c.
func luminance(c color.NRGBA) float64 {
	lin := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
}
