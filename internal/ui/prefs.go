package ui

import (
	"image"
	"path/filepath"
	"strconv"

	"gioui.org/font"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/eppic/ytBATCH/internal/config"
)

// githubURL is the project page, opened by "Open GitHub Repository...".
const githubURL = "https://github.com/eppic/ytBATCH"

// ytdlpConfText is a new, empty yt-dlp config file.
const ytdlpConfText = "# yt-dlp options for every download, one per line.\n# See https://github.com/yt-dlp/yt-dlp#configuration\n"

// prefs is the Preferences screen (ui/design.md section 10,
// screens/inventory.md 4.7). Every change is saved right away.
type prefs struct {
	// ytBATCH
	checkStart press // A
	checkNow   press // U
	banner     press // E
	history    press // H
	shortcuts  press // S
	language   press // L
	hold       press // W

	// Open
	openConfig  press // C
	openYtdlp   press // V
	openHistory press // J
	openRoot    press // R
	openDir     press // X
	openGitHub  press // G

	// Download
	formats    press // F
	outputPath press // P
	openAfter  press // O
	cookies    press // K
	thumbnail  press // T
	subfolders press // D

	back press // B

	stacked   bool
	enter     bool
	focus     event.Tag
	lastFocus event.Tag
	scroll    scroller
}

// left and right are the presses of the columns, top to bottom.
func (p *prefs) left() []*press {
	return []*press{
		&p.checkStart, &p.checkNow, &p.banner, &p.history, &p.shortcuts, &p.language, &p.hold,
		&p.openConfig, &p.openYtdlp, &p.openHistory, &p.openRoot, &p.openDir, &p.openGitHub,
	}
}

func (p *prefs) right() []*press {
	return []*press{&p.formats, &p.outputPath, &p.openAfter, &p.cookies, &p.thumbnail, &p.subfolders}
}

func (p *prefs) grid() navGrid {
	return columnsGrid(p.stacked, p.left(), p.right(), &p.back)
}

func (u *UI) updatePrefs(gtx layout.Context) {
	p := &u.prefs
	s := &u.st.s
	u.home.autoPaste = false
	g := p.grid()
	if p.enter {
		p.enter = false
		gtx.Execute(key.FocusCmd{Tag: p.focus})
	}

	toggle := func(b *bool) func() {
		return func() {
			*b = !*b
			u.st.save()
		}
	}
	later := func(title, note string) func() {
		return func() { u.showStub(title, note) }
	}
	actions := []struct {
		key key.Name
		p   *press
		do  func()
	}{
		{"A", &p.checkStart, toggle(&s.CheckUpdatesOnStartup)},
		{"U", &p.checkNow, later("Check for Updates", "The update check is built in a later step.")},
		{"E", &p.banner, toggle(&s.ShowUpdateBanner)},
		{"H", &p.history, toggle(&s.KeepHistory)},
		{"S", &p.shortcuts, later("Generate ytBATCH shortcuts", "The shortcuts are built with the installer.")},
		{"L", &p.language, later("Language", "The language picker is built in a later step.")},
		{"W", &p.hold, func() {
			s.HoldSeconds = next(config.HoldChoices, s.HoldSeconds)
			u.st.save()
		}},
		{"C", &p.openConfig, func() {
			u.st.save() // the file exists and shows the current values
			openFile(u.st.path, "")
		}},
		{"V", &p.openYtdlp, func() { openFile(filepath.Join(config.Dir(), "yt-dlp.conf"), ytdlpConfText) }},
		{"J", &p.openHistory, func() { openFile(filepath.Join(config.Dir(), "History.txt"), "") }},
		{"R", &p.openRoot, func() { openFolder(config.RootDir()) }},
		{"X", &p.openDir, func() { openFolder(u.downloadDir()) }},
		{"G", &p.openGitHub, func() { openURL(githubURL) }},
		{"F", &p.formats, later("Set Default Formats", "The default format menus are built in a later step.")},
		{"P", &p.outputPath, later("Change Output Path", "The output path prompt is built in a later step.")},
		{"O", &p.openAfter, toggle(&s.OpenFolderAfterDownload)},
		{"K", &p.cookies, toggle(&s.CookiesByDefault)},
		{"T", &p.thumbnail, toggle(&s.EmbedThumbnail)},
		{"D", &p.subfolders, toggle(&s.PlaylistSubfolders)},
		{"B", &p.back, func() { u.show(scrHome) }},
	}
	bindings := make([]binding, len(actions))
	for i, a := range actions {
		bindings[i] = binding{key: a.key, p: a.p}
	}
	back := u.kb.hotkeys(gtx, bindings)
	navigate(gtx, &u.kb, g, true, nil)
	u.kb.typed = ""

	// Keys pressed together all act, in the order of the rows. A screen
	// switch ends the rest.
	var run []func()
	for _, a := range actions {
		if a.p.update(gtx, &u.kb) {
			run = append(run, a.do)
		}
	}
	if back {
		run = append(run, func() { u.show(scrHome) })
	}
	p.focus = focusedIn(gtx, g)
	for _, do := range run {
		do()
		if u.cur != scrPreferences {
			break
		}
	}
}

// next is the choice after v, wrapping around.
func next(choices []int, v int) int {
	for i, c := range choices {
		if c == v {
			return choices[(i+1)%len(choices)]
		}
	}
	return choices[0]
}

// holdText is the hold duration as Preferences shows it.
func holdText(s int) string {
	if s == 0 {
		return "Off"
	}
	return strconv.Itoa(s) + " s"
}

// Preferences layout, top to bottom: the heading, the columns (ytBATCH and
// Open on the left, Download on the right), Go Back and the key hints.
func (u *UI) layoutPrefs(gtx layout.Context) layout.Dimensions {
	return u.prefs.scroll.layout(gtx, u.prefsContent)
}

func (u *UI) prefsContent(gtx layout.Context) layout.Dimensions {
	p := &u.prefs
	padX, padTop, padBottom := gtx.Dp(paddingX(gtx)), gtx.Dp(4), gtx.Dp(screenPadBottom)
	gap := unit.Dp(18)
	cgtx := gtx
	cgtx.Constraints = layout.Constraints{Max: image.Pt(max(gtx.Constraints.Max.X-2*padX, 0), 1<<24)}

	var colTags []event.Tag
	for _, q := range append(p.left(), p.right()...) {
		colTags = append(colTags, q)
	}
	y := stackSections(gtx, cgtx, &p.scroll, &p.lastFocus, padX, padTop, gap, []section{
		{w: func(gtx layout.Context) layout.Dimensions {
			return label(gtx, u.shaper, textStyle{Size: 18, Weight: font.SemiBold, Color: colHeading}, "Preferences")
		}},
		{w: func(gtx layout.Context) layout.Dimensions {
			d, stacked := u.columns(gtx, u.prefsLeft(), u.prefsRight())
			p.stacked = stacked
			return d
		}, tags: colTags},
		{w: func(gtx layout.Context) layout.Dimensions {
			return u.rowOutdent(gtx, &p.back, rowStyle{keys: []string{"B"}, label: "Go Back..."})
		}, tags: []event.Tag{&p.back}},
	})

	m := op.Record(gtx.Ops)
	hd := u.menuHints(cgtx)
	hints := m.Stop()
	hy := max(y+gtx.Dp(gap), gtx.Constraints.Min.Y-padBottom-hd.Size.Y)
	off := op.Offset(image.Pt(padX, hy)).Push(gtx.Ops)
	hints.Add(gtx.Ops)
	off.Pop()
	return layout.Dimensions{Size: image.Pt(gtx.Constraints.Max.X, hy+hd.Size.Y+padBottom)}
}

func (u *UI) prefsLeft() []menuCol {
	p := &u.prefs
	s := &u.st.s
	return []menuCol{
		{heading: "YTBATCH", dense: true, items: []menuItem{
			{p: &p.checkStart, st: toggleRow("A", "Check for Updates on Startup...", s.CheckUpdatesOnStartup)},
			{p: &p.checkNow, st: rowStyle{keys: []string{"U"}, label: "Check for Updates now..."}},
			{hint: "Last check: never"},
			{p: &p.banner, st: toggleRow("E", "Show Update Banner...", s.ShowUpdateBanner)},
			{p: &p.history, st: toggleRow("H", "Keep Download History...", s.KeepHistory)},
			{p: &p.shortcuts, st: rowStyle{keys: []string{"S"}, label: "Generate ytBATCH shortcuts..."}},
			{p: &p.language, st: rowStyle{keys: []string{"L"}, label: "Language...", value: s.Language}},
			{p: &p.hold, st: rowStyle{keys: []string{"W"}, label: "Hold Key to Cancel / Update...",
				value: holdText(s.HoldSeconds), valueOn: s.HoldSeconds > 0}},
			{hint: "Off · 1 s · 2 s · 3 s (Cancel = B, Update = Alt+U)"},
		}},
		{heading: "OPEN", dense: true, items: []menuItem{
			{p: &p.openConfig, st: rowStyle{keys: []string{"C"}, label: "Open ytBATCH Config..."}},
			{p: &p.openYtdlp, st: rowStyle{keys: []string{"V"}, label: "Open yt-dlp Config..."}},
			{p: &p.openHistory, st: rowStyle{keys: []string{"J"}, label: "Open Download History..."}},
			{p: &p.openRoot, st: rowStyle{keys: []string{"R"}, label: "Open Root Directory..."}},
			{p: &p.openDir, st: rowStyle{keys: []string{"X"}, label: "Open Download Directory..."}},
			{p: &p.openGitHub, st: rowStyle{keys: []string{"G"}, label: "Open GitHub Repository..."}},
		}},
	}
}

func (u *UI) prefsRight() []menuCol {
	p := &u.prefs
	s := &u.st.s
	ext := s.DefaultAudio
	switch ext {
	case "none", "source":
		ext = "mp3"
	}
	example := "Title." + ext
	if s.PlaylistSubfolders {
		example = `Playlist\001 - Title.` + ext
	}
	return []menuCol{
		{heading: "DOWNLOAD", dense: true, items: []menuItem{
			{p: &p.formats, st: rowStyle{keys: []string{"F"}, label: "Set Default Audio and Video Formats..."}},
			{hint: "Audio " + s.DefaultAudio + " · Video " + s.DefaultVideo},
			{p: &p.outputPath, st: rowStyle{keys: []string{"P"}, label: "Change Output Path..."}},
			{hint: u.downloadDir()},
			{p: &p.openAfter, st: toggleRow("O", "Open Containing Folder after Download...", s.OpenFolderAfterDownload)},
			{p: &p.cookies, st: toggleRow("K", "Use Cookies by default...", s.CookiesByDefault)},
			{p: &p.thumbnail, st: toggleRow("T", "Download Video Thumbnail for Audio...", s.EmbedThumbnail)},
			{p: &p.subfolders, st: toggleRow("D", "Playlists in Subfolders...", s.PlaylistSubfolders)},
			{hint: example},
		}},
	}
}
