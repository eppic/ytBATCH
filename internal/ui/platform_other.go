//go:build !windows

package ui

import (
	"os"
	"strings"

	"gioui.org/io/event"
)

func platformEvent(event.Event) {}

// isoKeyboard guesses the Enter key shape from the locale until the Linux
// version reads the XKB layout.
func isoKeyboard() bool {
	lang := os.Getenv("LANG")
	for _, ansi := range []string{"en_US", "en_CA", "en_AU", "en_NZ", "zh_", "ko_"} {
		if strings.HasPrefix(lang, ansi) {
			return false
		}
	}
	return true
}
