package ui

import (
	"fmt"
	"image"
	"time"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
)

// The installer and the uninstaller run in the ytBATCH window
// (release/distribution.md 7.2, screens/inventory.md 4.9): no questions
// when installing, a progress list, then Home; uninstalling asks once.
//
// Phase A: the steps are made up and change nothing (they only take
// time). Start them with --install or --uninstall. Phase B does the work.

// setupStep is a line of the progress list.
type setupStep struct {
	name string
	mb   float64       // > 0: a download of this size, with a bar
	take time.Duration // how long the made-up step takes
}

var (
	installSteps = []setupStep{
		{name: "Copying", take: 600 * time.Millisecond},
		{name: "Shortcuts", take: 400 * time.Millisecond},
		{name: "yt-dlp", mb: 18, take: 2500 * time.Millisecond},
		{name: "ffmpeg", mb: 96, take: 4 * time.Second},
		{name: "deno", mb: 42, take: 2500 * time.Millisecond},
	}
	uninstallSteps = []setupStep{
		{name: "Program files", take: 800 * time.Millisecond},
		{name: "Shortcuts", take: 400 * time.Millisecond},
		{name: "Settings entry", take: 400 * time.Millisecond},
	}
)

// installDoneFor is how long the finished list stays before Home shows.
const installDoneFor = 1200 * time.Millisecond

// SetupMode says what ytBATCH does at start.
type SetupMode int

const (
	SetupNone      SetupMode = iota
	SetupInstall             // install, then Home
	SetupUninstall           // ask, uninstall, close
)

// setup is the install or uninstall progress screen.
type setup struct {
	uninstall bool
	steps     []setupStep
	start     time.Time // zero until the first frame
	done      bool
	keysDown  map[key.Name]bool
	scroll    scroller
	lastFocus event.Tag
}

// StartSetup shows the installer or the uninstall question at start.
func (u *UI) StartSetup(m SetupMode) {
	switch m {
	case SetupInstall:
		u.setup = setup{steps: installSteps}
		u.show(scrSetup)
	case SetupUninstall:
		u.askUninstall()
	}
}

// askUninstall is the uninstall confirmation; No and Esc close ytBATCH.
func (u *UI) askUninstall() {
	quit := func() { u.perform(system.ActionClose) }
	u.openMenu(menuScreen{
		title:   "Uninstall ytBATCH",
		heading: "Uninstall ytBATCH?",
		text: []string{
			"This removes the program folder, the shortcuts and the entry in Windows Settings.",
			`Your downloads stay in "` + u.downloadDir() + `".`,
		},
		items: []choice{
			{key: "Y", label: "Yes...", do: func() {
				u.setup = setup{uninstall: true, steps: uninstallSteps}
				u.show(scrSetup)
			}},
			{key: "N", label: "No...", do: quit},
		},
		back: quit,
		esc:  "cancel",
	}, -1)
}

// stepAt is the running step and how far it is (0 to 1), from the time
// since the start. All done: len(steps), 1.
func (s *setup) stepAt(since time.Duration) (int, float32) {
	for i, st := range s.steps {
		if since < st.take {
			return i, float32(since) / float32(st.take)
		}
		since -= st.take
	}
	return len(s.steps), 1
}

func (s *setup) total() time.Duration {
	var t time.Duration
	for _, st := range s.steps {
		t += st.take
	}
	return t
}

func (u *UI) updateSetup(gtx layout.Context) {
	s := &u.setup
	u.home.autoPaste = false
	if s.start.IsZero() {
		s.start = gtx.Now
		s.keysDown = map[key.Name]bool{}
	}
	since := gtx.Now.Sub(s.start)
	s.done = since >= s.total()
	switch {
	case !s.done:
		gtx.Execute(op.InvalidateCmd{})
	case !s.uninstall:
		// Installed: Home follows by itself.
		if since >= s.total()+installDoneFor {
			u.show(scrHome)
			return
		}
		gtx.Execute(op.InvalidateCmd{At: s.start.Add(s.total() + installDoneFor)})
	}
	// Keys do nothing while it runs. After uninstalling, any key closes,
	// on its release, as "Press any key" in 2.9.3.
	for {
		e, ok := gtx.Event(key.Filter{Name: "", Optional: key.ModShift | key.ModAlt | key.ModCtrl})
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if !ok || !s.done || !s.uninstall {
			continue
		}
		if ke.State == key.Press {
			s.keysDown[ke.Name] = true
		} else if s.keysDown[ke.Name] {
			u.perform(system.ActionClose)
		}
	}
}

func (u *UI) layoutSetup(gtx layout.Context) layout.Dimensions {
	s := &u.setup
	heading := "Installing ytBATCH..."
	switch {
	case s.uninstall && s.done:
		heading = "ytBATCH was removed."
	case s.uninstall:
		heading = "Removing ytBATCH..."
	case s.done:
		heading = "ytBATCH is installed."
	}
	secs := []section{{w: u.setupSteps}}
	note := "Preview: the steps are made up, nothing is installed or removed yet."
	if s.uninstall && s.done {
		note = `Your downloads stay in "` + u.downloadDir() + `". Press any key to close.`
	}
	secs = append(secs, section{w: func(gtx layout.Context) layout.Dimensions {
		return paragraph(gtx, u.shaper, textStyle{Size: 12, Color: colMuted}, note)
	}})
	return u.screenFrame(gtx, &s.scroll, &s.lastFocus, 4, 20, u.screenHeading(heading), secs, nil, nil)
}

// setupSteps is the list: done steps say "done", the running one has a
// bar for downloads, the others wait.
func (u *UI) setupSteps(gtx layout.Context) layout.Dimensions {
	s := &u.setup
	cur, frac := s.stepAt(gtx.Now.Sub(s.start))
	gtx.Constraints.Min = image.Point{}
	nameW := 0
	for _, st := range s.steps {
		nameW = max(nameW, u.textWidth(gtx, textStyle{Size: 14}, st.name))
	}
	barW := min(gtx.Dp(220), gtx.Constraints.Max.X/3)
	var children []layout.FlexChild
	for i, st := range s.steps {
		if i > 0 {
			children = append(children, layout.Rigid(layout.Spacer{Height: 8}.Layout))
		}
		children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			name, status := colText, colMuted
			text := "..."
			var bar layout.Widget
			switch {
			case i < cur:
				status, text = colText, "done"
			case i == cur:
				name, text = colHeading, "working"
				if st.mb > 0 {
					text = fmt.Sprintf("%.0f/%.0f MB", st.mb*float64(frac), st.mb)
					bar = func(gtx layout.Context) layout.Dimensions {
						return progressBar(gtx, barW, 6, frac, colHeading)
					}
				}
				status = colSecondary
			default:
				name = colMuted
			}
			children := []layout.FlexChild{
				layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					gtx.Constraints.Min.X = nameW + gtx.Dp(24)
					return label(gtx, u.shaper, textStyle{Size: 14, Weight: font.Normal, Color: name}, st.name)
				}),
			}
			if bar != nil {
				children = append(children, layout.Rigid(bar), layout.Rigid(layout.Spacer{Width: 14}.Layout))
			}
			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return label(gtx, u.shaper, textStyle{Size: 13, Color: status}, text)
			}))
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx, children...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}
