//go:build !windows

package ui

import (
	"gioui.org/unit"

	"github.com/eppic/ytBATCH/internal/config"
)

// The Linux version restores the window state later.

func setRestoreWindow(config.Window, bool, bool) {}

func closedWindow() (config.Window, bool) { return config.Window{}, false }

func currentWindow() (config.Window, bool) { return config.Window{}, false }

// Title and minimum size go through Window.Option.

func setWindowTitle(string) bool { return false }

func setWindowMinSize(_, _ unit.Dp) bool { return false }
