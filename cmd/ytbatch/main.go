// Command ytbatch is the ytBATCH app: a downloader for audio and video,
// built on yt-dlp.
package main

import (
	"log"
	"os"

	"gioui.org/app"

	"github.com/eppic/ytBATCH/internal/ui"
)

func main() {
	go func() {
		var w app.Window
		if err := ui.Run(&w); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}
