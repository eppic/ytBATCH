package ui

import (
	"math"
	"os"
	"time"

	"github.com/eppic/ytBATCH/internal/config"
)

// store holds the settings and writes them to the settings file after
// every change. Without a path (tests, cmd/uisnap) nothing is written.
type store struct {
	path string
	s    config.Settings
	mod  time.Time // the file's time after our last read or write
}

func newStore(path string) store {
	st := store{path: path, s: config.Defaults()}
	if path == "" {
		return st
	}
	if s, err := config.Load(path); err == nil {
		st.s = s
	}
	st.mod = modTime(path)
	return st
}

// save writes the settings. Errors are ignored: the settings stay in
// memory, e.g. when the folder is read-only.
func (st *store) save() {
	if st.path == "" {
		return
	}
	if st.s.Save(st.path) == nil {
		st.mod = modTime(st.path)
	}
}

// reload reads the file again if it changed since our last read or write,
// e.g. after the user edited it with "Open ytBATCH Config...". It reports
// whether it did.
func (st *store) reload() bool {
	if st.path == "" {
		return false
	}
	m := modTime(st.path)
	if m.IsZero() || m.Equal(st.mod) {
		return false
	}
	s, err := config.Load(st.path)
	if err != nil {
		return false
	}
	st.s, st.mod = s, m
	return true
}

func modTime(path string) time.Time {
	fi, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

// zoomLevelOf is the zoom level closest to pct percent.
func zoomLevelOf(pct int) int {
	best := 0
	for i, f := range zoomLevels {
		if math.Abs(float64(f*100)-float64(pct)) < math.Abs(float64(zoomLevels[best]*100)-float64(pct)) {
			best = i
		}
	}
	return best - zoomDefault
}

// zoomPercent is the zoom level in percent, as the settings store it.
func zoomPercent(level int) int {
	return int(math.Round(float64(zoomLevels[zoomDefault+level] * 100)))
}

// UseSettings loads the settings from path and saves every change there.
// Without it the UI runs with the defaults and saves nothing.
func (u *UI) UseSettings(path string) {
	u.st = newStore(path)
	u.applySettings()
}

// applySettings takes over what the settings say about the running UI.
func (u *UI) applySettings() {
	u.zoom.level = zoomLevelOf(u.st.s.Zoom)
}

// Window is the saved window state, for restoring it at start.
func (u *UI) Window() config.Window { return u.st.s.Window }

// SaveWindow saves the window state, e.g. when the window closes.
func (u *UI) SaveWindow(w config.Window) {
	if w == u.st.s.Window {
		return
	}
	u.st.s.Window = w
	u.st.save()
}
