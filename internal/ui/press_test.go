package ui

import (
	"image"
	"testing"
	"time"

	"gioui.org/f32"
	"gioui.org/io/event"
	"gioui.org/io/input"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// harness runs frames against a real input router, so key and pointer
// events take the same path as in the app.
type harness struct {
	r   input.Router
	ops op.Ops
	now time.Time
	kb  keyboard
	p   press
	b   []binding

	fired, back bool
	focus       bool // focus the element in the next frame
}

func newHarness(b ...binding) *harness {
	h := &harness{now: time.Unix(1000, 0)}
	for i := range b {
		b[i].p = &h.p
	}
	h.b = b
	h.frame() // registers the filters
	return h
}

// frame runs one frame the way a screen does: hotkeys first, then the
// element.
func (h *harness) frame() {
	h.ops.Reset()
	gtx := layout.Context{
		Ops:         &h.ops,
		Source:      h.r.Source(),
		Now:         h.now,
		Metric:      unit.Metric{PxPerDp: 1, PxPerSp: 1},
		Constraints: layout.Exact(image.Pt(400, 300)),
	}
	h.fired, h.back = false, false
	if h.kb.hotkeys(gtx, h.b) {
		h.back = true
	}
	if h.p.update(gtx, &h.kb) {
		h.fired = true
	}
	if h.focus {
		h.focus = false
		gtx.Execute(key.FocusCmd{Tag: &h.p})
	}
	h.p.add(gtx, image.Pt(100, 20))
	h.r.Frame(&h.ops)
}

func (h *harness) key(name key.Name, mods key.Modifiers, state key.State) {
	h.r.Queue(key.Event{Name: name, Modifiers: mods, State: state})
	h.frame()
}

func TestHotkeyActsOnRelease(t *testing.T) {
	h := newHarness(binding{key: "A"})
	h.key("A", 0, key.Press)
	if h.fired || !h.p.down(&h.kb) {
		t.Fatalf("after key down: fired=%v down=%v, want the cap down and nothing run", h.fired, h.p.down(&h.kb))
	}
	h.key("A", 0, key.Release)
	if !h.fired {
		t.Fatal("key up did not run the action")
	}
	if h.p.down(&h.kb) {
		t.Fatal("cap still down after key up")
	}
}

func TestEscCancelsHeldKey(t *testing.T) {
	h := newHarness(binding{key: "A"})
	h.key("A", 0, key.Press)
	h.key(key.NameEscape, 0, key.Press)
	h.key(key.NameEscape, 0, key.Press) // key repeat
	h.key(key.NameEscape, 0, key.Release)
	if h.back {
		t.Fatal("Esc while a key is held must not go back")
	}
	h.key("A", 0, key.Release)
	if h.fired {
		t.Fatal("action ran although Esc cancelled it")
	}
	h.key(key.NameEscape, 0, key.Press)
	if h.back {
		t.Fatal("Esc must act on release")
	}
	h.key(key.NameEscape, 0, key.Press) // key repeat
	h.key(key.NameEscape, 0, key.Release)
	if !h.back {
		t.Fatal("Esc without a held key must go back")
	}
}

// Alt+A: Esc cancels while Alt is still down.
func TestAltEscCancels(t *testing.T) {
	h := newHarness(binding{key: "A", alt: true})
	h.key("A", key.ModAlt, key.Press)
	h.key(key.NameEscape, key.ModAlt, key.Press)
	h.key(key.NameEscape, key.ModAlt, key.Release)
	if h.back {
		t.Fatal("Esc while Alt+A is held must not go back")
	}
	h.key("A", key.ModAlt, key.Release)
	if h.fired {
		t.Fatal("action ran although Esc cancelled it")
	}
}

func TestHoldKey(t *testing.T) {
	h := newHarness(binding{key: "B", hold: 2 * time.Second})
	h.key("B", 0, key.Press)
	h.now = h.now.Add(time.Second)
	h.frame()
	if h.fired {
		t.Fatal("hold key ran after 1 s of 2 s")
	}
	if got := h.kb.progress(&h.p, h.now); got < 0.49 || got > 0.51 {
		t.Fatalf("progress after 1 s = %v, want 0.5", got)
	}
	h.key("B", 0, key.Release)
	if h.fired {
		t.Fatal("releasing a hold key early ran the action")
	}

	h.key("B", 0, key.Press)
	h.now = h.now.Add(2100 * time.Millisecond)
	h.frame()
	if !h.fired {
		t.Fatal("hold key did not run after 2 s")
	}
	h.key("B", 0, key.Release)
	if h.fired {
		t.Fatal("hold key ran a second time on release")
	}
}

func TestAltBinding(t *testing.T) {
	h := newHarness(binding{key: "A", alt: true})
	h.key("A", 0, key.Press)
	h.key("A", 0, key.Release)
	if h.fired {
		t.Fatal("A without Alt ran an Alt binding")
	}
	// AltGr is Ctrl+Alt on Windows and types characters, e.g. "ą".
	h.key("A", key.ModCtrl|key.ModAlt, key.Press)
	h.key("A", key.ModCtrl|key.ModAlt, key.Release)
	if h.fired {
		t.Fatal("AltGr+A ran an Alt binding")
	}
	h.key("A", key.ModAlt, key.Press)
	// Alt may be let go before A.
	h.key("A", 0, key.Release)
	if !h.fired {
		t.Fatal("Alt+A did not run")
	}
}

func TestEnterOnFocusedElement(t *testing.T) {
	h := newHarness()
	h.focus = true
	h.frame()
	h.frame()

	h.key(key.NameSpace, 0, key.Press)
	if h.fired || !h.p.down(&h.kb) {
		t.Fatal("Space down must sink the cap and run nothing")
	}
	h.key(key.NameSpace, 0, key.Release)
	if !h.fired {
		t.Fatal("Space up did not run the focused element")
	}
}

func TestMouse(t *testing.T) {
	h := newHarness()
	click := func(release f32.Point) bool {
		h.r.Queue(
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Position: f32.Pt(10, 10)},
			pointer.Event{Kind: pointer.Press, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: f32.Pt(10, 10)},
		)
		h.frame()
		if !h.p.down(&h.kb) {
			t.Fatal("mouse press must sink the cap")
		}
		h.r.Queue(
			pointer.Event{Kind: pointer.Move, Source: pointer.Mouse, Buttons: pointer.ButtonPrimary, Position: release},
			pointer.Event{Kind: pointer.Release, Source: pointer.Mouse, Position: release},
		)
		h.frame()
		return h.fired
	}
	if !click(f32.Pt(50, 10)) {
		t.Fatal("release on the element did not run it")
	}
	if click(f32.Pt(300, 200)) {
		t.Fatal("release outside the element ran it")
	}
}

func TestNavGrid(t *testing.T) {
	var a, v, l, f, p, s, c, o, b press
	// The action menu: two columns, Go Back below.
	g := navGrid{
		{&a, &p},
		{&v, &s},
		{&l, &c},
		{&f, &o},
		{&b},
	}
	tests := []struct {
		from event.Tag
		dir  key.Name
		want event.Tag
	}{
		{nil, key.NameDownArrow, &a},
		{&a, key.NameDownArrow, &v},
		{&a, key.NameRightArrow, &p},
		{&p, key.NameLeftArrow, &a},
		{&o, key.NameDownArrow, &b},
		{&b, key.NameUpArrow, &f},
		{&b, key.NameRightArrow, &o},
		{&a, key.NameUpArrow, nil},
	}
	for i, tt := range tests {
		if got := g.move(tt.from, tt.dir); got != tt.want {
			t.Errorf("%d: move(%s) went to the wrong element", i, tt.dir)
		}
	}
}
