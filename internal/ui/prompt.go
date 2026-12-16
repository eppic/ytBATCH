package ui

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"

	"gioui.org/font"
	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"

	"github.com/eppic/ytBATCH/internal/config"
	"github.com/eppic/ytBATCH/internal/ytdlp"
)

// A prompt screen asks for a line of text, as the 2.9.3 prompts did: the
// custom options of the action menu and the output path of Preferences
// (screens/inventory.md 4.6, 4.7). The field always has the focus, so
// typing works at once; rows beside it take Alt+letter, as on Home. Enter
// submits, Esc cancels.

type promptScreen struct {
	title   string
	heading string
	text    []string // gray paragraphs below the heading
	listTop string   // small heading of list
	list    []string // e.g. the options not to use
	rows    []choice // Alt+key; their do runs as is
	label   string   // left of the field, e.g. "CODE/PATH:"
	after   string   // gray, right of the field, e.g. "(Link)"
	initial string
	// submit gets the trimmed text. It returns a message shown in red, or
	// "" when it is done (it then switches the screen).
	submit func(text string) string
	back   func()

	field    widget.Editor
	fieldBox gesture.Click
	presses  []press
	goBack   press
	submitP  press // Enter, for the sinking hint cap
	notice   string
	lastText string

	enter     bool
	lastFocus event.Tag
	scroll    scroller
}

// openPrompt shows p with its initial text, selected.
func (u *UI) openPrompt(p promptScreen) {
	p.field = widget.Editor{SingleLine: true}
	p.field.SetText(p.initial)
	p.field.SetCaret(p.field.Len(), 0)
	p.lastText = p.initial
	p.presses = make([]press, len(p.rows))
	u.prompt = p
	u.show(scrPrompt)
}

func (u *UI) updatePrompt(gtx layout.Context) {
	p := &u.prompt
	u.home.autoPaste = false
	if p.enter {
		p.enter = false
		gtx.Execute(key.FocusCmd{Tag: &p.field})
	}
	var bindings []binding
	for i, c := range p.rows {
		bindings = append(bindings, binding{key: c.key, alt: true, p: &p.presses[i]})
	}
	back := u.kb.hotkeys(gtx, bindings)
	// ↑ and ↓ reach the rows; ← and → stay with the caret.
	navigate(gtx, &u.kb, p.grid(), false, &p.field)

	// Enter submits. Read before the editor takes it.
	for {
		e, ok := gtx.Event(
			key.Filter{Focus: &p.field, Name: key.NameReturn, Optional: key.ModShift},
			key.Filter{Focus: &p.field, Name: key.NameEnter, Optional: key.ModShift},
		)
		if !ok {
			break
		}
		if ke, ok := e.(key.Event); ok {
			if ke.State == key.Press {
				u.kb.press(&p.submitP, ke.Name, 0, gtx.Now)
			} else {
				u.kb.release(ke.Name)
			}
		}
	}
	for {
		e, ok := p.fieldBox.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindPress {
			gtx.Execute(key.FocusCmd{Tag: &p.field})
		}
	}
	for {
		if _, ok := p.field.Update(gtx); !ok {
			break
		}
	}
	if t := p.field.Text(); t != p.lastText {
		p.lastText = t
		p.notice = ""
		u.kb.mouse = false
	}

	// Text typed while a row has the focus goes into the field.
	if t := u.kb.typed; t != "" {
		u.kb.typed = ""
		p.field.SetCaret(p.field.Len(), p.field.Len())
		p.field.Insert(t)
		gtx.Execute(key.FocusCmd{Tag: &p.field})
	}

	var run func()
	for i := range p.presses {
		if p.presses[i].update(gtx, &u.kb) && run == nil {
			run = p.rows[i].do
		}
	}
	if p.submitP.update(gtx, &u.kb) && run == nil {
		run = func() {
			if msg := p.submit(strings.TrimSpace(p.field.Text())); msg != "" {
				// Selected, so typing replaces what was refused.
				p.notice = msg
				p.field.SetCaret(p.field.Len(), 0)
				gtx.Execute(key.FocusCmd{Tag: &p.field})
			}
		}
	}
	if (p.goBack.update(gtx, &u.kb) || back) && run == nil {
		run = p.back
	}
	if run != nil {
		run()
	}
}

// grid has the rows only; the field keeps the focus, so ↑ and ↓ are free
// for them, and ← → stay with the caret.
func (p *promptScreen) grid() navGrid {
	g := navGrid{}
	for i := range p.presses {
		g = append(g, []event.Tag{&p.presses[i]})
	}
	return g
}

func (u *UI) layoutPrompt(gtx layout.Context) layout.Dimensions {
	p := &u.prompt
	var secs []section
	if len(p.text) > 0 {
		secs = append(secs, section{w: func(gtx layout.Context) layout.Dimensions {
			var children []layout.FlexChild
			for i, t := range p.text {
				if i > 0 {
					children = append(children, layout.Rigid(layout.Spacer{Height: 8}.Layout))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return paragraph(gtx, u.shaper, textStyle{Size: 13, Color: colSecondary}, t)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}})
	}
	if len(p.list) > 0 {
		secs = append(secs, section{w: func(gtx layout.Context) layout.Dimensions {
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return label(gtx, u.shaper, textStyle{Size: 11, Color: colMuted, Tracking: 1}, p.listTop)
				}),
				layout.Rigid(layout.Spacer{Height: 6}.Layout),
			}
			for _, l := range p.list {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return paragraph(gtx, u.shaper, textStyle{Size: 13, Color: colText}, l)
				}), layout.Rigid(layout.Spacer{Height: 2}.Layout))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}})
	}
	if len(p.rows) > 0 {
		tags := make([]event.Tag, len(p.rows))
		secs = append(secs, section{w: func(gtx layout.Context) layout.Dimensions {
			return outdent(gtx, func(gtx layout.Context) layout.Dimensions {
				var children []layout.FlexChild
				for i, c := range p.rows {
					children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
						return u.row(gtx, &p.presses[i], rowStyle{keys: []string{"Alt", string(c.key)}, label: c.label, detail: c.detail, labelMin: 80})
					}), layout.Rigid(layout.Spacer{Height: 2}.Layout))
				}
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
			})
		}, tags: tags})
		for i := range p.presses {
			tags[i] = &p.presses[i]
		}
	}
	return u.screenFrame(gtx, &p.scroll, &p.lastFocus, 4, 18, u.screenHeading(p.heading), secs, u.promptFooter, &p.goBack)
}

// promptFooter is the label, the field and what Enter does, or the red
// message.
func (u *UI) promptFooter(gtx layout.Context) layout.Dimensions {
	p := &u.prompt
	gtx.Constraints.Min = image.Point{}
	width := gtx.Constraints.Max.X
	m := op.Record(gtx.Ops)
	ld := label(gtx, u.shaper, textStyle{Size: 13, Color: colSecondary, Tracking: 1}, p.label)
	lcall := m.Stop()
	var acall op.CallOp
	var ad layout.Dimensions
	if p.after != "" {
		m = op.Record(gtx.Ops)
		ad = label(gtx, u.shaper, textStyle{Size: 13, Color: colMuted}, p.after)
		acall = m.Stop()
	}
	gap := gtx.Dp(12)
	fieldH := gtx.Dp(36)
	fw := width - ld.Size.X - gap
	if ad.Size.X > 0 {
		fw -= ad.Size.X + gap
	}
	fw = max(fw, gtx.Dp(120))
	place := func(call op.CallOp, x, y int) {
		off := op.Offset(image.Pt(x, y)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
	}
	place(lcall, 0, (fieldH-ld.Size.Y)/2)
	off := op.Offset(image.Pt(ld.Size.X+gap, 0)).Push(gtx.Ops)
	u.promptField(gtx, image.Pt(fw, fieldH))
	off.Pop()
	if ad.Size.X > 0 {
		place(acall, ld.Size.X+gap+fw+gap, (fieldH-ad.Size.Y)/2)
	}
	y := fieldH + gtx.Dp(8)
	m = op.Record(gtx.Ops)
	var nd layout.Dimensions
	if p.notice != "" {
		nd = paragraph(gtx, u.shaper, textStyle{Size: 12, Color: colError}, p.notice)
	} else {
		nd = u.hint(0,
			func(gtx layout.Context) layout.Dimensions {
				return drawKeycap(gtx, u.shaper, capSmall, "Enter", p.submitP.down(&u.kb))
			},
			func(gtx layout.Context) layout.Dimensions {
				return label(gtx, u.shaper, textStyle{Size: 12, Color: colSecondary}, " confirms")
			})(gtx)
	}
	place(m.Stop(), 0, y)
	return layout.Dimensions{Size: image.Pt(width, y+nd.Size.Y)}
}

// promptField is the white text field.
func (u *UI) promptField(gtx layout.Context, size image.Point) {
	p := &u.prompt
	paint.FillShape(gtx.Ops, colField, clip.UniformRRect(image.Rectangle{Max: size}, gtx.Dp(4)).Op(gtx.Ops))
	area := clip.Rect{Max: size}.Push(gtx.Ops)
	defer area.Pop()
	pointer.CursorText.Add(gtx.Ops)
	p.fieldBox.Add(gtx.Ops)
	pad := gtx.Dp(10)
	egtx := gtx
	egtx.Constraints = layout.Exact(image.Pt(max(size.X-2*pad, 0), u.textHeight(gtx, textStyle{Size: 14})))
	off := op.Offset(image.Pt(pad, (size.Y-egtx.Constraints.Max.Y)/2)).Push(gtx.Ops)
	tm := op.Record(gtx.Ops)
	paint.ColorOp{Color: colFieldText}.Add(gtx.Ops)
	textMat := tm.Stop()
	sm := op.Record(gtx.Ops)
	paint.ColorOp{Color: colFieldSelect}.Add(gtx.Ops)
	selMat := sm.Stop()
	p.field.Layout(egtx, u.shaper, font.Font{Typeface: typeface}, 14, textMat, selMat)
	off.Pop()
}

// managedOptions are the yt-dlp options the action menu sets itself, and
// the menu entry that does (screens/inventory.md 4.6).
var managedOptions = []struct{ opts, menu string }{
	{"-x --extract-audio --audio-format", "Audio"},
	{"-f --format --merge-output-format", "Change Format or List All"},
	{"--no-playlist --yes-playlist", "Playlist"},
	{"--no-write-subs --write-subs", "Subtitles"},
	{"--cookies --no-cookies", "Cookies"},
}

// shortWithValue are yt-dlp's short options that take a value: in a
// cluster like -of, the rest is that value, not more options.
const shortWithValue = "aoPrRNIup2tSf"

// checkCustomOptions returns a message if opts holds an option the menu
// sets, or "". Options are split as for yt-dlp, so a quoted value (e.g.
// --exec "ffmpeg -f mp3") is not read as options. It also finds a short
// option in a cluster or with its value attached (-xk, -f22) and an
// abbreviated long option (--audio-form), which yt-dlp accepts too.
func checkCustomOptions(opts string) string {
	msg := func(o, menu string) string {
		return `"` + o + `" is set by the menu: use ` + menu + "."
	}
	for _, t := range ytdlp.SplitArgs(opts) {
		name, _, _ := strings.Cut(t, "=")
		for _, m := range managedOptions {
			for _, o := range strings.Fields(m.opts) {
				switch {
				case name == o:
					return msg(o, m.menu)
				case strings.HasPrefix(o, "--") && len(name) > 5 && strings.HasPrefix(o, name):
					return msg(o, m.menu)
				case !strings.HasPrefix(o, "--") && len(t) > 2 && t[0] == '-' && t[1] != '-':
					// A cluster of short options.
					for _, c := range t[1:] {
						if "-"+string(c) == o {
							return msg(o, m.menu)
						}
						if strings.ContainsRune(shortWithValue, c) {
							break
						}
					}
				}
			}
		}
	}
	return ""
}

// openCustomOptions is the action menu's "Add Custom Options..." prompt.
func (u *UI) openCustomOptions() {
	a := &u.action
	u.openPrompt(promptScreen{
		title:   scrAction.title(),
		heading: "Add Custom Options",
		text: []string{
			"yt-dlp options for this link, e.g. --embed-chapters. Enter with an empty field removes them.",
		},
		listTop: "DO NOT USE (THE MENU SETS THEM)",
		list: []string{
			"-x / -f / --audio-format / --merge-output-format",
			"--no-playlist / --yes-playlist / --no-write-subs / --write-subs",
			"--cookies / --no-cookies",
		},
		label:   "yt-dlp",
		after:   "(Link)",
		initial: a.customOpts,
		submit: func(t string) string {
			if msg := checkCustomOptions(t); msg != "" {
				return msg
			}
			a.customOpts = t
			u.show(scrAction)
			return ""
		},
		back: func() { u.show(scrAction) },
	})
}

// rootDownloadDir is the "Root" output path of 2.9.3: dl next to the program.
func rootDownloadDir() string { return filepath.Join(config.RootDir(), "dl") }

// openOutputPath is Preferences → "Change Output Path...".
func (u *UI) openOutputPath() {
	set := func(path string) {
		u.st.s.OutputPath = path
		u.st.save()
		u.show(scrPreferences)
	}
	u.openPrompt(promptScreen{
		title:   "Change Output Path",
		heading: "Change Output Path",
		text: []string{
			`Type in your desired output path (for example "C:\Your\Own\Path").`,
			`Current: "` + u.downloadDir() + `"`,
		},
		rows: []choice{
			{key: "D", label: "Default", detail: defaultDownloadDir(), do: func() { set("") }},
			{key: "R", label: "Root", detail: rootDownloadDir(), do: func() { set(rootDownloadDir()) }},
		},
		label: "CODE/PATH:",
		submit: func(t string) string {
			t = strings.Trim(t, `"`)
			switch strings.ToUpper(t) {
			case "":
				return `Type a path, or D for the default or R for the root folder.`
			case "D":
				set("")
				return ""
			case "R":
				set(rootDownloadDir())
				return ""
			}
			if !filepath.IsAbs(t) {
				return `Type a full path, e.g. "C:\Your\Own\Path".`
			}
			if err := os.MkdirAll(t, 0o755); err != nil {
				// Without Go's "mkdir C:\x: " in front.
				var pe *os.PathError
				if errors.As(err, &pe) {
					err = pe.Err
				}
				return "Could not create the folder: " + err.Error()
			}
			set(filepath.Clean(t))
			return ""
		},
		back: func() { u.show(scrPreferences) },
	})
}
