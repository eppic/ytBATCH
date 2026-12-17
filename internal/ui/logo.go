package ui

import (
	"bytes"
	"image"
	"image/png"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"golang.org/x/image/draw"

	"github.com/eppic/ytBATCH/internal/assets"
)

// logo draws the app icon. The 256 px source is scaled once per pixel size
// with a high-quality filter, so it stays sharp at every DPI.
type logo struct {
	src    image.Image
	scaled map[int]paint.ImageOp
}

func newLogo() *logo {
	src, err := png.Decode(bytes.NewReader(assets.IconPNG))
	if err != nil {
		panic("embedded icon: " + err.Error())
	}
	return &logo{src: src, scaled: map[int]paint.ImageOp{}}
}

func (l *logo) layout(gtx layout.Context, size unit.Dp) layout.Dimensions {
	px := gtx.Dp(size)
	img, ok := l.scaled[px]
	if !ok {
		dst := image.NewRGBA(image.Rect(0, 0, px, px))
		draw.CatmullRom.Scale(dst, dst.Bounds(), l.src, l.src.Bounds(), draw.Src, nil)
		img = paint.NewImageOp(dst)
		l.scaled[px] = img
	}
	defer clip.Rect{Max: image.Pt(px, px)}.Push(gtx.Ops).Pop()
	img.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	return layout.Dimensions{Size: image.Pt(px, px)}
}
