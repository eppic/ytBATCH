//go:build !windows

package ui

import "github.com/eppic/ytBATCH/internal/config"

// The Linux version restores the window state later.

func setRestoreWindow(config.Window, bool, bool) {}

func closedWindow() (config.Window, bool) { return config.Window{}, false }
