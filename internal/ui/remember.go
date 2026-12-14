package ui

import (
	"strings"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

	"github.com/eppic/ytBATCH/internal/config"
)

// remember is the "Remember Window and Zoom" screen under Preferences →
// Advanced: what ytBATCH restores at start (user, 2026-12-14).
type remember struct {
	zoom press // Z
	size press // S: size and maximized
	pos  press // P
	back press // B

	enter     bool
	focus     event.Tag
	lastFocus event.Tag
	scroll    scroller
}

func (r *remember) grid() navGrid {
	return columnsGrid(true, []*press{&r.zoom, &r.size, &r.pos}, nil, &r.back)
}

func (u *UI) updateRemember(gtx layout.Context) {
	r := &u.remember
	s := &u.st.s
	u.home.autoPaste = false
	g := r.grid()
	if r.enter {
		r.enter = false
		gtx.Execute(key.FocusCmd{Tag: r.focus})
	}
	toggle := func(b *bool) func() {
		return func() {
			*b = !*b
			u.st.save()
		}
	}
	actions := []struct {
		key key.Name
		p   *press
		do  func()
	}{
		// The zoom is saved in the next frame (UI.saveZoom), the window
		// when it closes.
		{"Z", &r.zoom, toggle(&s.RememberZoom)},
		{"S", &r.size, toggle(&s.RememberWindowSize)},
		{"P", &r.pos, toggle(&s.RememberWindowPosition)},
		{"B", &r.back, func() { u.show(scrPreferences) }},
	}
	bindings := make([]binding, len(actions))
	for i, a := range actions {
		bindings[i] = binding{key: a.key, p: a.p}
	}
	back := u.kb.hotkeys(gtx, bindings)
	navigate(gtx, &u.kb, g, true, nil)
	u.kb.typed = ""

	var run []func()
	for _, a := range actions {
		if a.p.update(gtx, &u.kb) {
			run = append(run, a.do)
		}
	}
	if back {
		run = append(run, func() { u.show(scrPreferences) })
	}
	r.focus = focusedIn(gtx, g)
	for _, do := range run {
		do()
		if u.cur != scrRemember {
			break
		}
	}
}

func (u *UI) layoutRemember(gtx layout.Context) layout.Dimensions {
	r := &u.remember
	s := &u.st.s
	col := menuCol{heading: "AT START, RESTORE", dense: true, items: []menuItem{
		{p: &r.zoom, st: toggleRow("Z", "Zoom...", s.RememberZoom)},
		{p: &r.size, st: toggleRow("S", "Window Size...", s.RememberWindowSize)},
		{hint: "Also whether the window was maximized"},
		{p: &r.pos, st: toggleRow("P", "Window Position...", s.RememberWindowPosition)},
	}}
	return u.screenFrame(gtx, &r.scroll, &r.lastFocus, 4, 18, u.screenHeading(scrRemember.title()), []section{
		{w: func(gtx layout.Context) layout.Dimensions {
			// One column: half the width, as in Preferences, but not
			// narrower than 400 dp.
			w := gtx.Constraints.Max.X
			gtx.Constraints.Max.X = min(w, max(w/2, gtx.Dp(400)))
			return u.menuGroups(gtx, []menuCol{col})
		}, tags: []event.Tag{&r.zoom, &r.size, &r.pos}},
		{w: func(gtx layout.Context) layout.Dimensions {
			return u.rowOutdent(gtx, &r.back, rowStyle{keys: []string{"B"}, label: "Go Back..."})
		}, tags: []event.Tag{&r.back}},
	})
}

// rememberText is the hint below "Remember Window and Zoom..." in
// Preferences: what is restored.
func rememberText(s *config.Settings) string {
	var on []string
	if s.RememberZoom {
		on = append(on, "Zoom")
	}
	if s.RememberWindowSize {
		on = append(on, "Size")
	}
	if s.RememberWindowPosition {
		on = append(on, "Position")
	}
	if len(on) == 0 {
		return "Nothing"
	}
	return strings.Join(on, " · ")
}
