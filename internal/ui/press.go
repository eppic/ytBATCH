package ui

import (
	"image"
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
	fire  bool // set by the keyboard, reported by the next update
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
				kb.press(p, e.Name, 0, gtx.Now)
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
	return (p.click.Pressed() && p.click.Hovered()) || kb.held == p
}

// hot reports whether the element is hovered or focused. Both look the same.
func (p *press) hot(gtx layout.Context) bool {
	return p.click.Hovered() || gtx.Focused(p)
}

// keyboard tracks the one key that is held down for an element.
type keyboard struct {
	held    *press
	heldKey key.Name
	holdFor time.Duration // > 0: a hold key, the action runs once held this long
	since   time.Time
	done    bool   // the hold action already ran
	typed   string // text typed while an element had the focus
	esc     bool   // Esc went down while no key was held: its release means "Go Back"
	escDown bool   // Esc is down; further presses are key repeats
}

// press starts holding p. Key repeats and a second key while one is held
// are ignored.
func (k *keyboard) press(p *press, name key.Name, hold time.Duration, now time.Time) {
	if k.held != nil {
		return
	}
	k.esc = false
	k.held, k.heldKey, k.holdFor, k.since, k.done = p, name, hold, now, false
}

// release ends holding a key. A normal key runs its action now; a hold key
// only if it was held long enough (see tick).
func (k *keyboard) release(name key.Name) {
	if k.held == nil || name != k.heldKey {
		return
	}
	if k.holdFor == 0 {
		k.held.fire = true
	}
	k.held = nil
}

// cancel drops the held key without running anything. It reports whether a
// key was held.
func (k *keyboard) cancel() bool {
	if k.held == nil {
		return false
	}
	k.held = nil
	return true
}

// reset forgets all keys, e.g. when the window loses the focus: their
// release would go to another window.
func (k *keyboard) reset() { *k = keyboard{} }

// tick runs a hold action once its time is up, and keeps frames coming
// while a hold is in progress.
func (k *keyboard) tick(gtx layout.Context) {
	if k.held == nil || k.holdFor == 0 || k.done {
		return
	}
	if gtx.Now.Sub(k.since) >= k.holdFor {
		k.held.fire = true
		k.done = true
		return
	}
	gtx.Execute(op.InvalidateCmd{})
}

// progress is how far the hold key for p is (0 to 1).
func (k *keyboard) progress(p *press, now time.Time) float32 {
	if k.held != p || k.holdFor == 0 {
		return 0
	}
	if k.done {
		return 1
	}
	return min(float32(now.Sub(k.since))/float32(k.holdFor), 1)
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
// side, usually presses and text fields. nil marks an empty place.
type navGrid [][]event.Tag

// navigate moves the focus with the arrow keys within the grid. Without
// horizontal, ← and → are left alone, e.g. for the caret in a text field.
// Call it before the text field's Update.
func navigate(gtx layout.Context, g navGrid, horizontal bool) {
	filters := []event.Filter{
		key.Filter{Name: key.NameUpArrow},
		key.Filter{Name: key.NameDownArrow},
	}
	if horizontal {
		filters = append(filters,
			key.Filter{Name: key.NameLeftArrow},
			key.Filter{Name: key.NameRightArrow})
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
		if next := g.move(focusedIn(gtx, g), ke.Name); next != nil {
			gtx.Execute(key.FocusCmd{Tag: next})
		}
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
				if p != nil {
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
			if p := g[li][j]; p != nil {
				return p
			}
		}
		// Nothing beside it on this line: look for the column above.
		for i := li - 1; i >= 0; i-- {
			for j := ci + step; j >= 0 && j < len(g[i]); j += step {
				if p := g[i][j]; p != nil {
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
	for d := 0; d < len(line)+c+1; d++ {
		for _, j := range []int{c - d, c + d} {
			if j >= 0 && j < len(line) && line[j] != nil {
				return line[j]
			}
		}
	}
	return nil
}
