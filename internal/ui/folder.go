package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// defaultDownloadDir is the download folder of 2.9.3: Downloads\ytBATCH.
func defaultDownloadDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	return filepath.Join(home, "Downloads", "ytBATCH")
}

// downloadDir is the output path from the settings, or the default.
func (u *UI) downloadDir() string {
	if p := u.st.s.OutputPath; p != "" {
		return p
	}
	return defaultDownloadDir()
}

// openFolder shows dir in the file manager and creates it first if
// needed. Like openFile and openURL it is a variable, so tests can replace
// it.
var openFolder = func(dir string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	if runtime.GOOS == "windows" {
		start("explorer.exe", dir)
		return
	}
	start("xdg-open", dir)
}

// openFile opens a text file in an editor, as 2.9.3 did with Notepad. A
// missing file is created first with text as its content.
var openFile = func(path, text string) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		if os.MkdirAll(filepath.Dir(path), 0o755) != nil || os.WriteFile(path, []byte(text), 0o644) != nil {
			return
		}
	}
	if runtime.GOOS == "windows" {
		start("notepad.exe", path)
		return
	}
	start("xdg-open", path)
}

// openURL opens a web page in the default browser.
var openURL = func(url string) {
	if runtime.GOOS == "windows" {
		start("rundll32.exe", "url.dll,FileProtocolHandler", url)
		return
	}
	start("xdg-open", url)
}

func start(name string, args ...string) {
	cmd := exec.Command(name, args...)
	if cmd.Start() == nil {
		go cmd.Wait()
	}
}
