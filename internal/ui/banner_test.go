package ui

import (
	"image"
	"math"
	"strings"
	"testing"
	"time"

	"gioui.org/io/key"
)

// fakeCheck makes the update check answer with h.answer at once.
func (h *uiHarness) fakeCheck(t *testing.T) {
	old := checkUpdates
	checkUpdates = func(int) checkResult {
		if r := h.answer.Load(); r != nil {
			return *r
		}
		return checkResult{}
	}
	t.Cleanup(func() { checkUpdates = old })
}

// check runs an update check that finds r and waits for its result.
func (h *uiHarness) check(r checkResult, manual bool) {
	h.t.Helper()
	h.answer.Store(&r)
	h.u.checkForUpdates(manual)
	h.waitCheck()
}

func (h *uiHarness) waitCheck() {
	h.t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for h.u.banner.checking {
		if time.Now().After(deadline) {
			h.t.Fatal("the update check did not end")
		}
		time.Sleep(time.Millisecond)
		h.frame()
	}
}

func (h *uiHarness) altTap(k key.Name) {
	h.tap(k, key.ModAlt)
}

func TestBannerUpdateNeedsHold(t *testing.T) {
	h := newUIHarness(t)
	h.check(checkResult{version: "3.0.1"}, false)
	if !h.u.bannerShown() || h.u.banner.kind != bannerAvailable {
		t.Fatalf("banner %v, shown %v", h.u.banner.kind, h.u.bannerShown())
	}
	// A short Alt+U does nothing.
	h.altTap("U")
	if h.u.banner.kind != bannerAvailable {
		t.Fatal("a short Alt+U updated")
	}
	// Esc while held cancels.
	h.queue(key.Event{Name: "U", Modifiers: key.ModAlt, State: key.Press})
	h.tap(key.NameEscape, key.ModAlt)
	h.now = h.now.Add(3 * time.Second)
	h.frame()
	h.queue(key.Event{Name: "U", Modifiers: key.ModAlt, State: key.Release})
	if h.u.banner.kind != bannerAvailable {
		t.Fatal("Esc did not cancel the held Alt+U")
	}
	if h.text() != "" || len(h.actions) != 0 {
		t.Fatal("Esc that cancelled Alt+U also acted on Home")
	}
	// Held for the hold time, it updates.
	h.queue(key.Event{Name: "U", Modifiers: key.ModAlt, State: key.Press})
	h.now = h.now.Add(2100 * time.Millisecond)
	h.frame()
	h.frame()
	if h.u.banner.kind != bannerUpdating {
		t.Fatalf("held Alt+U: banner %v", h.u.banner.kind)
	}
	h.queue(key.Event{Name: "U", Modifiers: key.ModAlt, State: key.Release})
	// The made-up update ends; phase B restarts here.
	h.now = h.now.Add(fakeUpdateFor + restartAfter)
	h.frame()
	if h.u.banner.kind != bannerNone {
		t.Fatalf("after the update: banner %v", h.u.banner.kind)
	}
}

func TestBannerHoldOff(t *testing.T) {
	h := newUIHarness(t)
	h.u.st.s.HoldSeconds = 0
	h.check(checkResult{version: "3.0.1"}, false)
	h.altTap("U")
	h.frame()
	if h.u.banner.kind != bannerUpdating {
		t.Fatalf("hold Off: a press should update, banner %v", h.u.banner.kind)
	}
}

func TestBannerEnterOnFocusedUpdate(t *testing.T) {
	h := newUIHarness(t)
	h.check(checkResult{version: "3.0.1"}, false)
	// Empty field: ↓ goes to Preferences, then to the banner's Update.
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&h.u.banner.update) {
		t.Fatal("↓ did not reach the Update button")
	}
	h.tap(key.NameReturn, 0)
	if h.u.banner.kind != bannerAvailable {
		t.Fatal("a short Enter updated")
	}
	h.tap(key.NameRightArrow, 0)
	if !h.focused(&h.u.banner.dismiss) {
		t.Fatal("→ did not reach Don't show again")
	}
	h.tap(key.NameLeftArrow, 0)
	h.queue(key.Event{Name: key.NameReturn, State: key.Press})
	h.now = h.now.Add(2100 * time.Millisecond)
	h.frame()
	h.frame()
	h.queue(key.Event{Name: key.NameReturn, State: key.Release})
	if h.u.banner.kind != bannerUpdating {
		t.Fatalf("held Enter: banner %v", h.u.banner.kind)
	}
	if !h.focused(&h.u.home.field.editor) {
		t.Fatal("the field did not get the focus back")
	}
}

func TestBannerDismiss(t *testing.T) {
	h := newUIHarness(t)
	h.check(checkResult{version: "3.0.1"}, false)
	// No key: Alt+N does nothing.
	h.altTap("N")
	if h.u.banner.kind != bannerAvailable {
		t.Fatal("Alt+N acted")
	}
	// The arrow keys reach Dismiss; it hides the banner until the next check.
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameRightArrow, 0)
	if !h.focused(&h.u.banner.dismiss) {
		t.Fatal("→ did not reach Dismiss")
	}
	h.tap(key.NameReturn, 0)
	if h.u.banner.kind != bannerNone {
		t.Fatal("Dismiss did not hide the banner")
	}
	if !h.focused(&h.u.home.field.editor) {
		t.Fatal("the field did not get the focus back")
	}
	h.check(checkResult{version: "3.0.1"}, false)
	if h.u.banner.kind != bannerAvailable {
		t.Fatal("the next check did not show the banner again")
	}
}

func TestBannerStopUpdate(t *testing.T) {
	h := newUIHarness(t)
	h.check(checkResult{version: "3.0.1"}, false)
	// Held until it fires; the release comes while the update runs.
	h.queue(key.Event{Name: "U", Modifiers: key.ModAlt, State: key.Press})
	h.now = h.now.Add(2100 * time.Millisecond)
	h.frame()
	h.frame()
	h.queue(key.Event{Name: "U", Modifiers: key.ModAlt, State: key.Release})
	if h.u.banner.kind != bannerUpdating {
		t.Fatalf("banner %v", h.u.banner.kind)
	}
	h.u.st.s.HoldSeconds = 0
	// × is the banner's only button now; Enter on it stops the update.
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameDownArrow, 0)
	if !h.focused(&h.u.banner.stop) {
		t.Fatal("↓ did not reach ×")
	}
	h.now = h.now.Add(fakeUpdateFor / 2)
	h.tap(key.NameReturn, 0)
	if h.u.banner.kind != bannerAvailable {
		t.Fatalf("after ×: banner %v", h.u.banner.kind)
	}
	if h.u.kb.holding(&h.u.banner.update) != nil {
		t.Fatal("the Update box still shows Alt+U as held")
	}
	if !h.focused(&h.u.home.field.editor) {
		t.Fatal("the field did not get the focus back")
	}
	// A new frame must come, so Alt+U of the new state is routed.
	if at, ok := h.r.WakeupTime(); !ok || at.After(h.now) {
		t.Fatal("no new frame after ×")
	}
	h.frame()
	// Once it restarts, there is no × any more.
	h.altTap("U")
	h.frame()
	h.now = h.now.Add(fakeUpdateFor)
	h.frame()
	if g := h.u.bannerGrid(); len(g) != 0 {
		t.Fatalf("restarting: grid %v, banner %v", g, h.u.banner.kind)
	}
}

func TestBannerOnlyOnHome(t *testing.T) {
	h := newUIHarness(t)
	h.toPrefs()
	h.check(checkResult{version: "3.0.1"}, false)
	if h.u.bannerShown() {
		t.Fatal("the banner shows in Preferences")
	}
	h.tap(key.NameEscape, 0)
	if h.u.cur != scrHome || !h.u.bannerShown() {
		t.Fatal("the banner did not show back on Home")
	}
	// Switched off in Preferences: no banner, no keys.
	h.u.st.s.ShowUpdateBanner = false
	h.frame()
	if h.u.bannerShown() {
		t.Fatal("the banner shows while switched off")
	}
	h.u.st.s.HoldSeconds = 0
	h.altTap("U")
	h.frame()
	if h.u.banner.kind != bannerAvailable {
		t.Fatal("Alt+U acted on a banner that is switched off")
	}
}

func TestBannerToolsGoAway(t *testing.T) {
	h := newUIHarness(t)
	h.toPrefs()
	h.check(checkResult{tools: "yt-dlp 2026.12.10"}, false)
	// The time only runs once Home shows it.
	h.now = h.now.Add(time.Minute)
	h.frame()
	h.tap(key.NameEscape, 0)
	if h.u.banner.kind != bannerTools || !h.u.bannerShown() {
		t.Fatalf("tools banner %v", h.u.banner.kind)
	}
	h.now = h.now.Add(toolsBannerFor - time.Second)
	h.frame()
	if h.u.banner.kind != bannerTools {
		t.Fatal("the tools banner went too early")
	}
	h.now = h.now.Add(time.Second)
	h.frame()
	if h.u.banner.kind != bannerNone {
		t.Fatal("the tools banner stayed")
	}
}

func TestBannerRetry(t *testing.T) {
	h := newUIHarness(t)
	h.check(checkResult{err: "no internet connection"}, false)
	if h.u.banner.kind != bannerFailed {
		t.Fatalf("banner %v", h.u.banner.kind)
	}
	// Retry is a normal press; × closes.
	h.answer.Store(&checkResult{version: "3.0.1"})
	h.altTap("U")
	h.waitCheck()
	if h.u.banner.kind != bannerAvailable {
		t.Fatalf("after Retry: banner %v", h.u.banner.kind)
	}
	h.check(checkResult{err: "no internet connection"}, false)
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameDownArrow, 0)
	h.tap(key.NameRightArrow, 0)
	if !h.focused(&h.u.banner.close) {
		t.Fatal("→ did not reach ×")
	}
	h.tap(key.NameSpace, 0)
	if h.u.banner.kind != bannerNone {
		t.Fatal("× did not close the banner")
	}
}

func TestPrefsCheckNow(t *testing.T) {
	h := newUIHarness(t)
	h.toPrefs()
	if got := h.u.banner.lastCheckText(); got != "Last check: never" {
		t.Fatalf("hint %q", got)
	}
	block := make(chan struct{})
	checkUpdates = func(int) checkResult {
		<-block
		return checkResult{version: "3.0.1"}
	}
	h.tap("U", 0)
	if h.u.cur != scrPreferences || h.u.banner.lastCheckText() != "Checking…" {
		t.Fatalf("U: %q, hint %q", h.u.screenTitle(), h.u.banner.lastCheckText())
	}
	close(block)
	h.waitCheck()
	if got := h.u.banner.lastCheckText(); !strings.HasPrefix(got, "Last check ") || !strings.HasSuffix(got, " · ytBATCH 3.0.1 available") {
		t.Fatalf("hint %q", got)
	}
}

// Home with the banner still fits the default window (880×600, the title
// bar takes 36).
func TestBannerFitsDefaultWindow(t *testing.T) {
	h := newUIHarness(t)
	h.setText(testLink)
	h.check(checkResult{version: "3.0.1"}, false)
	h.frame()
	need, have := h.u.home.scroll.need+h.u.banner.height, 600-36
	t.Logf("Home with the banner needs %d of %d dp", need, have)
	if need > have {
		t.Fatalf("Home with the banner needs %d dp, the default window has %d", need, have)
	}
}

// The minimum window shows all of Home also with the banner and the
// longest message next to LINK/COMMAND: (user, 2026-12-17).
func TestMinSizeFitsHomeWithBanner(t *testing.T) {
	h := newUIHarness(t)
	h.setText("url")
	h.u.home.field.setNotice(msgNeedLink, true, h.now)
	for _, iso := range []bool{false, true} {
		h.u.isoEnter = iso
		for _, set := range []func(b *banner){
			func(b *banner) { b.kind, b.version = bannerAvailable, "3.0.1" },
			func(b *banner) { b.kind, b.err = bannerFailed, "no internet connection (could not reach github.com)" },
			func(b *banner) { b.kind, b.tools = bannerTools, "yt-dlp 2026.12.10 · ffmpeg · deno 2.6.1" },
			func(b *banner) { b.kind = bannerChecking },
		} {
			set(&h.u.banner)
			for lvl := -zoomDefault; lvl < len(zoomLevels)-zoomDefault; lvl++ {
				h.u.zoom.level = lvl
				mw, mh := h.u.MinSize()
				h.size = image.Pt(int(math.Ceil(float64(mw))), int(math.Ceil(float64(mh))))
				h.frame()
				need, have := h.u.home.scroll.need+h.u.banner.height, h.size.Y-int(titleBarHeight)
				if need > have {
					t.Errorf("ISO %v, banner %d, zoom %.0f %%: Home with the banner needs %d px, the minimum window has %d",
						iso, h.u.banner.kind, h.u.zoom.factor()*100, need, have)
				}
			}
		}
	}
}
