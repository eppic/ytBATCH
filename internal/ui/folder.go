package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// downloadDir is the default download folder of 2.9.3. It moves to the
// settings once they exist.
func downloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, "Downloads", "ytBATCH")
}

// openFolder shows dir in the file manager and creates it first if
// needed. It is a variable so tests can replace it.
var openFolder = func(dir string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	name := "xdg-open"
	if runtime.GOOS == "windows" {
		name = "explorer.exe"
	}
	cmd := exec.Command(name, dir)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}
