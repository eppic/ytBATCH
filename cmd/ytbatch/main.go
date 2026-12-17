// Command ytbatch is the ytBATCH app: a downloader for audio and video,
// built on yt-dlp.
package main

import (
	"log"
	"os"
	"strings"

	"gioui.org/app"

	"github.com/eppic/ytBATCH/internal/config"
	"github.com/eppic/ytBATCH/internal/migrate"
	"github.com/eppic/ytBATCH/internal/selfupdate"
	"github.com/eppic/ytBATCH/internal/ui"
)

func main() {
	// --install and --uninstall show the installer screens (phase A: a
	// preview that changes nothing). --migrate comes from the bridge that
	// the 2.x updater installs (bin\Launcher.bat). --updated=<file> comes
	// from the self-update.
	var start ui.Start
	migrateNow := false
	for _, a := range os.Args[1:] {
		if f, ok := strings.CutPrefix(a, selfupdate.ReadyFlag); ok {
			start.ReadyFile = f
			continue
		}
		switch strings.ToLower(strings.TrimLeft(a, "-/")) {
		case "install":
			start.Setup = ui.SetupInstall
		case "uninstall":
			start.Setup = ui.SetupUninstall
		case "migrate":
			migrateNow = true
		}
	}
	root := config.RootDir()
	if migrateNow || migrate.Needed(root) {
		if r := migrate.Run(root); r.Converted {
			start.MigratedFrom = r.From
			if start.MigratedFrom == "" {
				start.MigratedFrom = "2.x"
			}
		}
	}
	if exe, err := os.Executable(); err == nil && start.ReadyFile == "" {
		selfupdate.Cleanup(exe) // what an earlier update left
	}
	go func() {
		var w app.Window
		if err := ui.Run(&w, start); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}
