package ui

import (
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
)

// A menu screen is the simple screen of 2.9.3: a heading, some text, and
// one column of rows with letter keys. The screens without an artboard are
// built from it (screens/inventory.md 4.9): the format menus, the default
// format menus, the language picker, messages such as the cookies one, and
// the uninstall confirmation.

// choice is a row of a menu screen.
type choice struct {
	key     key.Name // its letter
	label   string
	detail  string // gray, after the label
	value   string // on the right, e.g. "current"
	valueOn bool   // value in white
	hint    string // gray line below the row
	do      func()
}

// menuScreen is the content of the menu screen.
type menuScreen struct {
	title   string   // title bar and taskbar
	heading string   // at the top of the screen
	alert   string   // a red line below the heading, e.g. "cookies.txt not found."
	text    []string // paragraphs below the heading
	group   string   // small heading above the rows
	items   []choice
	back    func() // Esc, B and Backspace; nil: they do nothing
	esc     string // what the Esc hint says; "go back" if empty

	presses []press
	goBack  press

	enter     bool
	focus     event.Tag
	lastFocus event.Tag
	scroll    scroller
}

// openMenu shows m. focus is the row that gets the keyboard focus, or -1.
func (u *UI) openMenu(m menuScreen, focus int) {
	m.presses = make([]press, len(m.items))
	if focus >= 0 && focus < len(m.presses) {
		m.focus = &m.presses[focus]
	}
	u.menu = m
	u.show(scrMenu)
}

func (m *menuScreen) grid() navGrid {
	ps := make([]*press, len(m.presses))
	for i := range m.presses {
		ps[i] = &m.presses[i]
	}
	return columnsGrid(true, ps, nil)
}

// backPress is the Go Back of the key hints, if the menu has one.
func (m *menuScreen) backPress() *press {
	if m.back == nil {
		return nil
	}
	return &m.goBack
}

func (u *UI) updateMenu(gtx layout.Context) {
	m := &u.menu
	u.home.autoPaste = false
	g := m.grid()
	if m.enter {
		m.enter = false
		gtx.Execute(key.FocusCmd{Tag: m.focus})
	}
	var bindings []binding
	for i, c := range m.items {
		if c.key != "" {
			bindings = append(bindings, binding{key: c.key, p: &m.presses[i]})
		}
	}
	if m.back != nil {
		bindings = append(bindings,
			binding{key: "B", p: &m.goBack},
			binding{key: key.NameDeleteBackward, p: &m.goBack})
	}
	back := u.kb.hotkeys(gtx, bindings)
	navigate(gtx, &u.kb, g, true, nil)
	u.kb.typed = ""

	// The first row that acted wins: every row leaves the screen or
	// changes it.
	var run func()
	for i := range m.presses {
		if m.presses[i].update(gtx, &u.kb) && run == nil {
			run = m.items[i].do
		}
	}
	if (m.goBack.update(gtx, &u.kb) || back) && m.back != nil && run == nil {
		run = m.back
	}
	m.focus = focusedIn(gtx, g)
	if run != nil {
		run()
	}
}

func (u *UI) layoutMenu(gtx layout.Context) layout.Dimensions {
	m := &u.menu
	var secs []section
	if m.alert != "" || len(m.text) > 0 {
		secs = append(secs, section{w: func(gtx layout.Context) layout.Dimensions {
			var children []layout.FlexChild
			if m.alert != "" {
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return paragraph(gtx, u.shaper, textStyle{Size: 14, Color: colError}, m.alert)
				}))
			}
			for _, t := range m.text {
				if len(children) > 0 {
					children = append(children, layout.Rigid(layout.Spacer{Height: 8}.Layout))
				}
				children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return paragraph(gtx, u.shaper, textStyle{Size: 13, Color: colSecondary}, t)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
		}})
	}
	if len(m.items) > 0 {
		col := menuCol{heading: m.group}
		tags := make([]event.Tag, len(m.items))
		for i, c := range m.items {
			st := rowStyle{keys: []string{string(c.key)}, label: c.label, detail: c.detail, value: c.value, valueOn: c.valueOn}
			col.items = append(col.items, menuItem{p: &m.presses[i], st: st})
			if c.hint != "" {
				col.items = append(col.items, menuItem{hint: c.hint})
			}
			tags[i] = &m.presses[i]
		}
		secs = append(secs, section{w: func(gtx layout.Context) layout.Dimensions {
			// One column: half the width, as in Preferences, but not
			// narrower than 400 dp.
			w := gtx.Constraints.Max.X
			gtx.Constraints.Max.X = min(w, max(w/2, gtx.Dp(400)))
			return u.menuGroups(gtx, []menuCol{col})
		}, tags: tags})
	}
	return u.screenFrame(gtx, &m.scroll, &m.lastFocus, 4, 18, u.screenHeading(m.heading), secs, nil, m.backPress())
}
