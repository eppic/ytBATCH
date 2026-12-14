package ui

import (
	"image"
	"image/color"
	"io"
	"strings"
	"time"
	"unicode"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/io/transfer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/widget"
)

// The LINK/COMMAND: field on Home (3dot0-UI-PLAN.md section 4): white, with
// a clear button and a Paste button inside.
var (
	colField       = rgb(0xFFFFFF)
	colFieldText   = rgb(0x000000)
	colFieldHint   = rgb(0x757575)
	colFieldSelect = rgb(0x9CC4FF)
	colClear       = rgb(0x777777)
	colPasteBg     = rgb(0xF6F6F6)
	colPasteHover  = rgb(0xECECEC)
	colPasteBorder = rgb(0xC8C8C8)
	colYellow      = rgb(0xF2E600) // the tape in the icon: banner and paste notice
)

// pasteMode says what a pending clipboard read is for.
type pasteMode int

const (
	pasteNone   pasteMode = iota
	pasteAuto             // the window got the focus: only a link, only into an empty field
	pasteButton           // the Paste button: replaces the text
	pasteInsert           // Ctrl+V or right click: replaces the selection
)

const (
	noticeFlash = 1800 * time.Millisecond // yellow, then fading to gray
	errorFlash  = 400 * time.Millisecond  // white, then red
	maxPaste    = 64 << 10
)

type linkField struct {
	editor widget.Editor
	clear  press
	paste  press
	box    gesture.Click // a click anywhere in the field focuses the text

	menuTag bool // tag for right clicks
	clipTag bool // tag for clipboard reads
	mode    pasteMode

	notice     string // "Link pasted…" or "Invalid link.", shown until the text changes
	noticeErr  bool   // the notice is an error
	noticeText string // the text the notice belongs to
	noticeAt   time.Time
}

func newLinkField() linkField {
	return linkField{editor: widget.Editor{SingleLine: true, Submit: true}}
}

func (f *linkField) text() string  { return strings.TrimSpace(f.editor.Text()) }
func (f *linkField) hasText() bool { return f.text() != "" }

// requestPaste reads the clipboard; the text arrives in a later frame.
func (f *linkField) requestPaste(gtx layout.Context, mode pasteMode) {
	f.mode = mode
	gtx.Execute(clipboard.ReadCmd{Tag: &f.clipTag})
}

func (f *linkField) focus(gtx layout.Context) {
	gtx.Execute(key.FocusCmd{Tag: &f.editor})
}

// update handles the typing, the buttons, the clicks into the field and
// the clipboard. Call it before the field's layout.
func (f *linkField) update(gtx layout.Context, kb *keyboard) {
	defer func() {
		// The notice is gone for good once the text changes, even if the
		// same text comes back later.
		if f.notice != "" && f.editor.Text() != f.noticeText {
			f.notice = ""
		}
	}()
	if f.clear.update(gtx, kb) {
		f.editor.SetText("")
		f.focus(gtx)
	}
	if f.paste.update(gtx, kb) {
		f.requestPaste(gtx, pasteButton)
	}
	for {
		e, ok := f.box.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindPress {
			f.focus(gtx)
		}
	}
	// A right click pastes, like in the old console window.
	for {
		e, ok := gtx.Event(pointer.Filter{Target: &f.menuTag, Kinds: pointer.Press})
		if !ok {
			break
		}
		if pe, ok := e.(pointer.Event); ok && pe.Buttons.Contain(pointer.ButtonSecondary) {
			f.focus(gtx)
			f.requestPaste(gtx, pasteInsert)
		}
	}
	// Ctrl+Backspace and Ctrl+Delete delete a word. Gio's editor skips
	// them on Windows and Linux (it treats Ctrl as the shortcut key first).
	for {
		e, ok := gtx.Event(
			key.Filter{Focus: &f.editor, Name: key.NameDeleteBackward, Required: key.ModShortcutAlt, Optional: key.ModShift},
			key.Filter{Focus: &f.editor, Name: key.NameDeleteForward, Required: key.ModShortcutAlt, Optional: key.ModShift},
		)
		if !ok {
			break
		}
		if ke, ok := e.(key.Event); ok && ke.State == key.Press {
			if ke.Name == key.NameDeleteBackward {
				f.deleteWord(-1)
			} else {
				f.deleteWord(1)
			}
		}
	}
	// Ctrl+V is handled here instead of by the editor, so the text can be
	// selected after the paste.
	for {
		e, ok := gtx.Event(key.Filter{Focus: &f.editor, Name: "V", Required: key.ModShortcut})
		if !ok {
			break
		}
		if ke, ok := e.(key.Event); ok && ke.State == key.Press {
			f.requestPaste(gtx, pasteInsert)
		}
	}
	// The typing, after the keys above that the field handles itself. The
	// frame then draws the new text: the hint and the rows below the field
	// do not lag behind.
	for {
		e, ok := f.editor.Update(gtx)
		if !ok {
			break
		}
		if _, typed := e.(widget.ChangeEvent); typed {
			kb.mouse = false // typing hides the mouse hover, like a key
		}
	}
	for {
		e, ok := gtx.Event(transfer.TargetFilter{Target: &f.clipTag, Type: "application/text"})
		if !ok {
			break
		}
		if de, ok := e.(transfer.DataEvent); ok {
			f.apply(gtx, readData(de))
		}
	}
}

func readData(de transfer.DataEvent) string {
	r := de.Open()
	defer r.Close()
	b, _ := io.ReadAll(io.LimitReader(r, maxPaste))
	return string(b)
}

// apply puts clipboard text into the field. After any paste the whole text
// is selected, so the next paste replaces it.
func (f *linkField) apply(gtx layout.Context, s string) {
	mode := f.mode
	f.mode = pasteNone
	s = strings.TrimSpace(strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "\t", " ").Replace(s))
	if s == "" {
		return
	}
	switch mode {
	case pasteAuto:
		// Never overwrite what is already there.
		if f.hasText() || !isPastedLink(s) {
			return
		}
		f.editor.SetText(cleanLink(s))
		f.setNotice("Link pasted from clipboard", false, gtx.Now)
	case pasteButton:
		f.editor.SetText(s)
		f.notice = ""
		if isLink(s) {
			f.setNotice("Link pasted", false, gtx.Now)
		}
		f.focus(gtx)
	case pasteInsert:
		f.editor.Insert(s)
		f.notice = ""
	default:
		return
	}
	f.editor.SetCaret(f.editor.Len(), 0)
}

func (f *linkField) setNotice(s string, isErr bool, now time.Time) {
	f.notice, f.noticeErr, f.noticeText, f.noticeAt = s, isErr, f.editor.Text(), now
}

// deleteWord deletes from the caret to the start (dir < 0) or end of the
// word, like Ctrl+Backspace in Windows text boxes. Letters and digits form
// words; other characters, e.g. the "/" and "?" in a link, form their own.
func (f *linkField) deleteWord(dir int) {
	start, end := f.editor.Selection()
	if start == end {
		r := []rune(f.editor.Text())
		if dir < 0 {
			end = wordStart(r, start)
		} else {
			end = wordEnd(r, start)
		}
		if end == start {
			return
		}
		f.editor.SetCaret(start, end)
	}
	f.editor.Delete(1) // a selection counts as one
}

func isWordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' }

// wordStart skips spaces backwards, then one run of word or other
// characters.
func wordStart(r []rune, i int) int {
	for i > 0 && unicode.IsSpace(r[i-1]) {
		i--
	}
	if i > 0 {
		w := isWordRune(r[i-1])
		for i > 0 && !unicode.IsSpace(r[i-1]) && isWordRune(r[i-1]) == w {
			i--
		}
	}
	return i
}

// wordEnd skips one run of word or other characters, then the spaces after
// it.
func wordEnd(r []rune, i int) int {
	if i < len(r) && !unicode.IsSpace(r[i]) {
		w := isWordRune(r[i])
		for i < len(r) && !unicode.IsSpace(r[i]) && isWordRune(r[i]) == w {
			i++
		}
	}
	for i < len(r) && unicode.IsSpace(r[i]) {
		i++
	}
	return i
}

// noticeShown reports whether the notice is visible: until the text is
// edited. An error also shows on the empty field it cleared.
func (f *linkField) noticeShown() bool {
	return f.notice != "" && f.editor.Text() == f.noticeText
}

// noticeColor is yellow for the first 30 % of the flash, then fades to gray
// (ease-out). An error starts white and turns red, so a new message stands
// out even in the same place. animating is true while it still changes.
func (f *linkField) noticeColor(now time.Time) (c color.NRGBA, animating bool) {
	if f.noticeErr {
		t := float32(now.Sub(f.noticeAt)) / float32(errorFlash)
		if t >= 1 {
			return colError, false
		}
		return mixColor(colHeading, colError, 1-(1-t)*(1-t)), true
	}
	t := float32(now.Sub(f.noticeAt)) / float32(noticeFlash)
	switch {
	case t <= 0.3:
		return colYellow, true
	case t >= 1:
		return colMuted, false
	}
	u := (t - 0.3) / 0.7
	u = 1 - (1-u)*(1-u)
	return mixColor(colYellow, colMuted, u), true
}

func mixColor(a, b color.NRGBA, t float32) color.NRGBA {
	m := func(x, y uint8) uint8 { return uint8(float32(x) + (float32(y)-float32(x))*t + 0.5) }
	return color.NRGBA{R: m(a.R, b.R), G: m(a.G, b.G), B: m(a.B, b.B), A: m(a.A, b.A)}
}

// layout draws the field: 48 high, the text on the left, the clear and
// Paste buttons on the right.
func (f *linkField) layout(gtx layout.Context, sh *text.Shaper, kb *keyboard) layout.Dimensions {
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(48))
	paint.FillShape(gtx.Ops, colField, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(6)).Op(gtx.Ops))

	// The field's area is the parent of everything inside, so clicks and
	// right clicks anywhere in it reach the field.
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	pointer.CursorText.Add(gtx.Ops)
	f.box.Add(gtx.Ops)
	event.Op(gtx.Ops, &f.menuTag)

	inner := image.Rect(gtx.Dp(14), gtx.Dp(6), size.X-gtx.Dp(6), size.Y-gtx.Dp(6))
	igtx := gtx
	igtx.Constraints = layout.Exact(inner.Size())
	off := op.Offset(inner.Min).Push(gtx.Ops)
	children := []layout.FlexChild{
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return f.layoutText(gtx, sh)
		}),
	}
	if f.editor.Len() > 0 {
		children = append(children,
			layout.Rigid(layout.Spacer{Width: 8}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions { return f.layoutClear(gtx, kb) }))
	}
	children = append(children,
		layout.Rigid(layout.Spacer{Width: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return f.layoutPaste(gtx, sh, kb)
		}))
	layout.Flex{Alignment: layout.Middle}.Layout(igtx, children...)
	off.Pop()

	area.Pop()
	return layout.Dimensions{Size: size}
}

func (f *linkField) layoutText(gtx layout.Context, sh *text.Shaper) layout.Dimensions {
	gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
	const size = 15
	if f.editor.Len() == 0 {
		m := op.Record(gtx.Ops)
		label(gtx, sh, textStyle{Size: size, Color: colFieldHint}, "Paste a link…")
		hint := m.Stop()
		defer hint.Add(gtx.Ops)
	}
	textMat := op.Record(gtx.Ops)
	paint.ColorOp{Color: colFieldText}.Add(gtx.Ops)
	tm := textMat.Stop()
	selMat := op.Record(gtx.Ops)
	paint.ColorOp{Color: colFieldSelect}.Add(gtx.Ops)
	sm := selMat.Stop()
	return f.editor.Layout(gtx, sh, font.Font{Typeface: typeface}, size, tm, sm)
}

// layoutClear draws the × that empties the field.
func (f *linkField) layoutClear(gtx layout.Context, kb *keyboard) layout.Dimensions {
	size := image.Pt(gtx.Dp(30), gtx.Dp(30))
	c := colClear
	if f.clear.hot(gtx, kb) {
		c = colFieldText
	}
	ic := gtx.Dp(12)
	off := op.Offset(image.Pt((size.X-ic)/2, (size.Y-ic)/2)).Push(gtx.Ops)
	drawIcon(gtx, iconCross, 12, 12, 1.5, c)
	off.Pop()
	f.clear.add(gtx, size)
	return layout.Dimensions{Size: size}
}

// layoutPaste draws the Paste button: clipboard icon and "Paste".
func (f *linkField) layoutPaste(gtx layout.Context, sh *text.Shaper, kb *keyboard) layout.Dimensions {
	cgtx := gtx
	cgtx.Constraints.Min = image.Point{}
	m := op.Record(gtx.Ops)
	cd := layout.Flex{Alignment: layout.Middle}.Layout(cgtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return drawIcon(gtx, iconClipboard, 16, 14, 1.4, colFieldText)
		}),
		layout.Rigid(layout.Spacer{Width: 8}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			return label(gtx, sh, textStyle{Size: 13, Color: colFieldText}, "Paste")
		}),
	)
	content := m.Stop()

	size := image.Pt(cd.Size.X+2*gtx.Dp(12), gtx.Dp(36))
	r := gtx.Dp(4)
	border, bg := colPasteBorder, colPasteBg
	if (kb.mouse && f.paste.click.Hovered()) || f.paste.down(kb) {
		bg = colPasteHover
	}
	if gtx.Focused(&f.paste) {
		border, bg = colFieldText, colPasteHover
	}
	paint.FillShape(gtx.Ops, border, clip.UniformRRect(image.Rectangle{Max: size}, r).Op(gtx.Ops))
	in := gtx.Dp(1)
	paint.FillShape(gtx.Ops, bg, clip.UniformRRect(image.Rect(in, in, size.X-in, size.Y-in), r-in).Op(gtx.Ops))
	off := op.Offset(image.Pt((size.X-cd.Size.X)/2, (size.Y-cd.Size.Y)/2)).Push(gtx.Ops)
	content.Add(gtx.Ops)
	off.Pop()
	f.paste.add(gtx, size)
	return layout.Dimensions{Size: size}
}
