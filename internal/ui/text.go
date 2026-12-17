package ui

import (
	"fmt"
	"image"
	"image/color"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"golang.org/x/image/math/fixed"

	"github.com/eppic/ytBATCH/internal/assets"
)

const typeface = "Cascadia Mono"

// fontCollection parses the embedded Cascadia Mono weights. Regular comes
// first, so it is the default face. Every shaper needs its own parsed faces.
func fontCollection() []font.FontFace {
	files := []struct {
		data   []byte
		weight font.Weight
	}{
		{assets.CascadiaMonoRegular, font.Normal},
		{assets.CascadiaMonoLight, font.Light},
		{assets.CascadiaMonoSemiBold, font.SemiBold},
		{assets.CascadiaMonoBold, font.Bold},
	}
	faces := make([]font.FontFace, 0, len(files))
	for _, f := range files {
		face, err := opentype.Parse(f.data)
		if err != nil {
			// The files are embedded at build time, so this is a build error.
			panic(fmt.Sprintf("embedded font: %v", err))
		}
		faces = append(faces, font.FontFace{
			Font: font.Font{Typeface: typeface, Weight: f.weight},
			Face: face,
		})
	}
	return faces
}

// newShaper returns a shaper with only the embedded fonts. It is fast, so
// the first frame does not wait for the system fonts.
func newShaper() *text.Shaper {
	return text.NewShaper(text.NoSystemFonts(), text.WithCollection(fontCollection()))
}

// NewSystemShaper also indexes the system fonts, which are needed for
// characters Cascadia Mono lacks (CJK, emoji). The first run can take a
// while, so it runs in the background.
func NewSystemShaper() *text.Shaper {
	return text.NewShaper(text.WithCollection(fontCollection()))
}

// textStyle describes one line of text.
type textStyle struct {
	Size     unit.Sp
	Weight   font.Weight
	Color    color.NRGBA
	Tracking unit.Dp // extra space between characters, like CSS letter-spacing
}

// label draws a single line of text, cut with "…" if it does not fit.
func label(gtx layout.Context, sh *text.Shaper, st textStyle, s string) layout.Dimensions {
	sh.LayoutString(text.Parameters{
		Font:      font.Font{Typeface: typeface, Weight: st.Weight},
		PxPerEm:   fixed.I(gtx.Sp(st.Size)),
		MaxLines:  1,
		Truncator: "…",
		MaxWidth:  gtx.Constraints.Max.X,
		Locale:    gtx.Locale,
	}, s)

	track := fixed.Int26_6(gtx.Metric.PxPerDp * float32(st.Tracking) * 64)
	var glyphs []text.Glyph
	var clusters int
	for g, ok := sh.NextGlyph(); ok; g, ok = sh.NextGlyph() {
		g.X += track * fixed.Int26_6(clusters)
		if g.Flags&text.FlagClusterBreak != 0 {
			clusters++
		}
		glyphs = append(glyphs, g)
	}
	if len(glyphs) == 0 {
		return layout.Dimensions{}
	}

	first, last := glyphs[0], glyphs[len(glyphs)-1]
	width := (last.X + last.Advance - first.X).Ceil()
	ascent, descent := first.Ascent.Ceil(), first.Descent.Ceil()
	size := gtx.Constraints.Constrain(image.Pt(width, ascent+descent))

	// Shape returns the outlines relative to the first glyph's pen position.
	t := op.Affine(f32.AffineId().Offset(f32.Pt(0, float32(first.Y)))).Push(gtx.Ops)
	outline := clip.Outline{Path: sh.Shape(glyphs)}.Op().Push(gtx.Ops)
	paint.ColorOp{Color: st.Color}.Add(gtx.Ops)
	paint.PaintOp{}.Add(gtx.Ops)
	outline.Pop()
	if call := sh.Bitmaps(glyphs); call != (op.CallOp{}) {
		call.Add(gtx.Ops)
	}
	t.Pop()

	return layout.Dimensions{Size: size, Baseline: descent}
}

// paragraph draws text that wraps at word boundaries.
func paragraph(gtx layout.Context, sh *text.Shaper, st textStyle, s string) layout.Dimensions {
	m := op.Record(gtx.Ops)
	paint.ColorOp{Color: st.Color}.Add(gtx.Ops)
	material := m.Stop()
	gtx.Constraints.Min = image.Point{}
	return widget.Label{}.Layout(gtx, sh, font.Font{Typeface: typeface, Weight: st.Weight}, st.Size, s, material)
}

func fixedToFloat(i fixed.Int26_6) float32 {
	return float32(i) / 64
}
