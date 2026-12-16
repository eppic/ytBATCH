package ui

import (
	"image"
	"slices"
	"time"

	"gioui.org/gesture"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
)

// press is something the user can activate: a menu row or a button
// (3dot0-UI-PLAN.md sections 2 and 6).
//
//   - Mouse: pressing it sinks its key cap, releasing on it runs the
//     action, releasing elsewhere does nothing.
//   - Keyboard: its hotkey, or Enter/Space while it has the focus. The cap
//     sinks on key down and the action runs on key up. Esc while the key
//     is down cancels.
type press struct {
	click gesture.Click
	fire  bool          // set by the keyboard, reported by the next update
	hold  time.Duration // > 0: Enter and Space must be held this long (Update)
}

// update reports whether the element was activated since the last frame.
// Call it before add, once per frame.
func (p *press) update(gtx layout.Context, kb *keyboard) bool {
	fired := false
	for {
		e, ok := p.click.Update(gtx.Source)
		if !ok {
			break
		}
		if e.Kind == gesture.KindClick {
			fired = true
		}
	}
	for {
		e, ok := gtx.Event(
			key.FocusFilter{Target: p},
			key.Filter{Focus: p, Name: key.NameReturn},
			key.Filter{Focus: p, Name: key.NameEnter},
			key.Filter{Focus: p, Name: key.NameSpace},
		)
		if !ok {
			break
		}
		switch e := e.(type) {
		case key.Event:
			switch e.State {
			case key.Press:
				kb.press(p, e.Name, p.hold, gtx.Now)
			case key.Release:
				kb.release(e.Name)
			}
		case key.EditEvent:
			// Text typed while a row has the focus; Home moves it into
			// the link field.
			kb.typed += e.Text
		}
	}
	if p.fire {
		p.fire = false
		fired = true
	}
	return fired
}

// add registers the element's area for the mouse and the keyboard focus.
func (p *press) add(gtx layout.Context, size image.Point) {
	defer clip.Rect{Max: size}.Push(gtx.Ops).Pop()
	pointer.CursorPointer.Add(gtx.Ops)
	p.click.Add(gtx.Ops)
	event.Op(gtx.Ops, p)
}

// down reports whether the element's cap is pressed down right now.
func (p *press) down(kb *keyboard) bool {
	return (p.click.Pressed() && p.click.Hovered()) || kb.holding(p) != nil
}

// hot reports whether the element is focused, or hovered by a mouse that
// moved since the last key or screen switch. Both look the same. A mouse
// that only rests where a new screen puts a row does not count.
func (p *press) hot(gtx layout.Context, kb *keyboard) bool {
	return (kb.mouse && p.click.Hovered()) || gtx.Focused(p)
}

// heldKey is a key that is down for an element.
type heldKey struct {
	p       *press
	name    key.Name
	holdFor time.Duration // > 0: a hold key, the action runs once held this long
	since   time.Time
	done    bool // the hold action already ran
}

// keyboard tracks the keys that are held down for elements. Several can
// be down at once (e.g. F and S pressed together): each acts on its own
// release.
type keyboard struct {
	held    []heldKey
	typed   string // text typed while an element had the focus
	esc     bool   // Esc went down while no key was held: its release means "Go Back"
	escDown bool   // Esc is down; further presses are key repeats
	mouse   bool   // the mouse moved since the last key or screen switch
}

// press starts holding p. Key repeats, and a second key for an element
// that is already down, are ignored.
func (k *keyboard) press(p *press, name key.Name, hold time.Duration, now time.Time) {
	k.mouse = false
	for _, h := range k.held {
		if h.name == name || h.p == p {
			return
		}
	}
	k.esc = false
	k.held = append(k.held, heldKey{p: p, name: name, holdFor: hold, since: now})
}

// release ends holding a key. A normal key runs its action now; a hold key
// only if it was held long enough (see tick).
func (k *keyboard) release(name key.Name) {
	for i, h := range k.held {
		if h.name == name {
			if h.holdFor == 0 {
				h.p.fire = true
			}
			k.held = append(k.held[:i:i], k.held[i+1:]...)
			return
		}
	}
}

// cancel drops all held keys without running anything. It reports whether
// a key was held.
func (k *keyboard) cancel() bool {
	if len(k.held) == 0 {
		return false
	}
	k.held = nil
	return true
}

// forget drops the held keys of p, e.g. a hold key whose action changed
// the screen so much that its release no longer reaches us.
func (k *keyboard) forget(p *press) {
	k.held = slices.DeleteFunc(k.held, func(h heldKey) bool { return h.p == p })
}

// reset forgets all keys, e.g. when the window loses the focus: their
// release would go to another window. The mouse counts again once it moves.
func (k *keyboard) reset() { *k = keyboard{} }

// holding returns the held key for p, or nil.
func (k *keyboard) holding(p *press) *heldKey {
	for i := range k.held {
		if k.held[i].p == p {
			return &k.held[i]
		}
	}
	return nil
}

// tick runs hold actions once their time is up, and keeps frames coming
// while a hold is in progress.
func (k *keyboard) tick(gtx layout.Context) {
	for i := range k.held {
		h := &k.held[i]
		if h.holdFor == 0 || h.done {
			continue
		}
		if gtx.Now.Sub(h.since) >= h.holdFor {
			h.p.fire = true
			h.done = true
			continue
		}
		gtx.Execute(op.InvalidateCmd{})
	}
}

// progress is how far the hold key for p is (0 to 1).
func (k *keyboard) progress(p *press, now time.Time) float32 {
	h := k.holding(p)
	if h == nil || h.holdFor == 0 {
		return 0
	}
	if h.done {
		return 1
	}
	return min(float32(now.Sub(h.since))/float32(h.holdFor), 1)
}

// binding connects a hotkey to an element.
type binding struct {
	key  key.Name // "A", "B", …
	alt  bool     // only with Alt (Home), never with AltGr
	hold time.Duration
	p    *press
}

// hotkeys reads the screen's hotkeys and Esc. It reports whether Esc was
// pressed and released while no key was held, which means "Go Back". Like
// every key it acts on release, so holding it down does not repeat.
func (k *keyboard) hotkeys(gtx layout.Context, bindings []binding) (back bool) {
	// Esc also cancels while Alt is still down from Alt+A.
	filters := []event.Filter{key.Filter{Name: key.NameEscape, Optional: key.ModShift | key.ModAlt | key.ModCtrl}}
	for _, b := range bindings {
		// Ctrl is not optional, so AltGr (Ctrl+Alt) never matches: it types
		// characters on many layouts.
		filters = append(filters, key.Filter{Name: b.key, Optional: key.ModAlt | key.ModShift})
	}
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if !ok {
			continue
		}
		switch {
		case ke.Name == key.NameEscape:
			switch {
			case ke.State == key.Release:
				back = back || k.esc
				k.esc, k.escDown = false, false
			case k.escDown: // key repeat
			case k.cancel():
				k.escDown = true
			default:
				k.esc, k.escDown = true, true
			}
		case ke.State == key.Press:
			alt := ke.Modifiers.Contain(key.ModAlt)
			for _, b := range bindings {
				if b.key == ke.Name && b.alt == alt {
					k.press(b.p, ke.Name, b.hold, gtx.Now)
					break
				}
			}
		case ke.State == key.Release:
			k.release(ke.Name)
		}
	}
	k.tick(gtx)
	return back
}

// navGrid is the arrow-key layout of a screen: lines of elements side by
// side, usually presses and text fields. nil marks an empty place; navSkip
// marks a place ↑ and ↓ pass over, so they stay in that column.
type navGrid [][]event.Tag

// navSkip is a place in a navGrid that ↑ and ↓ pass over.
var navSkip event.Tag = new(struct{ skip byte })

// usable reports whether t is an element, not an empty place.
func usable(t event.Tag) bool { return t != nil && t != navSkip }

// navigate moves the focus with the arrow keys within the grid. Without
// horizontal, ← and → are left alone, e.g. for the caret in a text field.
// While the mouse counts and is over a row, the arrows start from that row,
// even when field (a text field, or nil) has the focus; then ← and → move
// between rows too. Arrow keys hide the mouse hover until the mouse moves.
// Call it before the text field's Update.
func navigate(gtx layout.Context, kb *keyboard, g navGrid, horizontal bool, field event.Tag) {
	var hovered event.Tag
	if kb.mouse {
		hovered = g.hovered()
	}
	filters := []event.Filter{
		key.Filter{Name: key.NameUpArrow},
		key.Filter{Name: key.NameDownArrow},
	}
	if horizontal {
		filters = append(filters,
			key.Filter{Name: key.NameLeftArrow},
			key.Filter{Name: key.NameRightArrow})
	}
	if hovered != nil && field != nil {
		// Read before the field, which takes the arrows for its caret.
		for _, n := range []key.Name{key.NameUpArrow, key.NameDownArrow, key.NameLeftArrow, key.NameRightArrow} {
			filters = append(filters, key.Filter{Focus: field, Name: n})
		}
	}
	for {
		e, ok := gtx.Event(filters...)
		if !ok {
			break
		}
		ke, ok := e.(key.Event)
		if !ok || ke.State != key.Press {
			continue
		}
		cur := focusedIn(gtx, g)
		if hovered != nil {
			cur = hovered
			hovered = nil
		}
		kb.mouse = false
		if next := g.move(cur, ke.Name); next != nil {
			gtx.Execute(key.FocusCmd{Tag: next})
		}
	}
}

// hovered is the row of the grid under the mouse, or nil.
func (g navGrid) hovered() event.Tag {
	for _, line := range g {
		for _, t := range line {
			if p, ok := t.(*press); ok && p.click.Hovered() {
				return p
			}
		}
	}
	return nil
}

// mouseTakesOver is called after the mouse moved: once it is over a row of
// the grid, that row is the only one highlighted, so a row that has the
// keyboard focus gives it to rest (the link field on Home, nothing
// elsewhere).
func mouseTakesOver(gtx layout.Context, g navGrid, rest event.Tag) {
	if g.hovered() == nil {
		return
	}
	if _, ok := focusedIn(gtx, g).(*press); ok {
		gtx.Execute(key.FocusCmd{Tag: rest})
	}
}

func focusedIn(gtx layout.Context, g navGrid) event.Tag {
	for _, line := range g {
		for _, p := range line {
			if p != nil && gtx.Focused(p) {
				return p
			}
		}
	}
	return nil
}

// move returns the element in direction dir from cur. Without a focused
// element any arrow focuses the first one.
func (g navGrid) move(cur event.Tag, dir key.Name) event.Tag {
	li, ci := -1, -1
	for i, line := range g {
		for j, p := range line {
			if p != nil && p == cur {
				li, ci = i, j
			}
		}
	}
	if li < 0 {
		for _, line := range g {
			for _, p := range line {
				if usable(p) {
					return p
				}
			}
		}
		return nil
	}
	switch dir {
	case key.NameUpArrow, key.NameDownArrow:
		step := 1
		if dir == key.NameUpArrow {
			step = -1
		}
		for i := li + step; i >= 0 && i < len(g); i += step {
			if p := g.nearest(i, ci); p != nil {
				return p
			}
		}
	case key.NameLeftArrow, key.NameRightArrow:
		step := 1
		if dir == key.NameLeftArrow {
			step = -1
		}
		for j := ci + step; j >= 0 && j < len(g[li]); j += step {
			if p := g[li][j]; usable(p) {
				return p
			}
		}
		// Nothing beside it on this line: look for the column above.
		for i := li - 1; i >= 0; i-- {
			for j := ci + step; j >= 0 && j < len(g[i]); j += step {
				if p := g[i][j]; usable(p) {
					return p
				}
			}
		}
	}
	return nil
}

// nearest is the element on line i closest to column c.
func (g navGrid) nearest(i, c int) event.Tag {
	line := g[i]
	if c < len(line) && line[c] == navSkip {
		return nil
	}
	for d := 0; d < len(line)+c+1; d++ {
		for _, j := range []int{c - d, c + d} {
			if j >= 0 && j < len(line) && usable(line[j]) {
				return line[j]
			}
		}
	}
	return nil
}
