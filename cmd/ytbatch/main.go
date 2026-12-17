// Command ytbatch is the ytBATCH app: a downloader for audio and video,
// built on yt-dlp.
package main

import (
	"log"
	"os"
	"strings"

	"gioui.org/app"

	"github.com/eppic/ytBATCH/internal/ui"
)

func main() {
	// --install and --uninstall show the installer screens. Phase A: they
	// are a preview and change nothing.
	mode := ui.SetupNone
	for _, a := range os.Args[1:] {
		switch strings.ToLower(strings.TrimLeft(a, "-/")) {
		case "install":
			mode = ui.SetupInstall
		case "uninstall":
			mode = ui.SetupUninstall
		}
	}
	go func() {
		var w app.Window
		if err := ui.Run(&w, mode); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}
