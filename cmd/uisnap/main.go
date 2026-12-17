// Command uisnap draws the ytBATCH window without a screen and saves it as
// a PNG. It is a development tool for comparing the UI with the design.
//
//	go run ./cmd/uisnap -scale 1.5 -o home.png
package main

import (
	"flag"
	"image"
	"image/png"
	"log"
	"os"
	"time"

	"gioui.org/gpu/headless"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/eppic/ytBATCH/internal/ui"
)

func main() {
	width := flag.Int("w", 880, "window width in dp")
	height := flag.Int("h", 600, "window height in dp")
	scale := flag.Float64("scale", 1, "pixels per dp (1 = 100 %, 1.5 = 150 %)")
	sysFonts := flag.Bool("sysfonts", false, "also load the system fonts (fallback for CJK and emoji)")
	maximized := flag.Bool("maximized", false, "draw the window as maximized")
	screen := flag.String("screen", "home", "screen to draw: home or download")
	out := flag.String("o", "uisnap.png", "output PNG file")
	flag.Parse()

	s := float32(*scale)
	size := image.Pt(int(float32(*width)*s), int(float32(*height)*s))
	win, err := headless.NewWindow(size.X, size.Y)
	if err != nil {
		log.Fatal(err)
	}
	defer win.Release()

	u := ui.New(func(system.Action) {})
	u.SetMaximized(*maximized)
	if *sysFonts {
		u.SetShaper(ui.NewSystemShaper())
	}

	if *screen == "download" {
		u.DemoDownload()
	}

	var ops op.Ops
	gtx := layout.Context{
		Ops:         &ops,
		Metric:      unit.Metric{PxPerDp: s, PxPerSp: s},
		Constraints: layout.Exact(size),
		Now:         time.Now(),
	}
	u.Layout(gtx)
	ops.Reset()
	u.Layout(gtx) // a second frame, after the screen switch
	if err := win.Frame(&ops); err != nil {
		log.Fatal(err)
	}
	img := image.NewRGBA(image.Rectangle{Max: size})
	if err := win.Screenshot(img); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(*out)
	if err != nil {
		log.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
}
