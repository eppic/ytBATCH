package ui

import (
	"path/filepath"
	"strconv"

	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/layout"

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
	language   press // L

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

	// Advanced
	shortcuts press // S
	hold      press // W
	window    press // Z: Remember Window and Zoom...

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
		&p.checkStart, &p.checkNow, &p.banner, &p.history, &p.language,
		&p.openConfig, &p.openYtdlp, &p.openHistory, &p.openRoot, &p.openDir, &p.openGitHub,
	}
}

func (p *prefs) right() []*press {
	return []*press{
		&p.formats, &p.outputPath, &p.openAfter, &p.cookies, &p.thumbnail, &p.subfolders,
		&p.shortcuts, &p.hold, &p.window,
	}
}

func (p *prefs) grid() navGrid {
	return columnsGrid(p.stacked, p.left(), p.right())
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
		{"U", &p.checkNow, func() { u.checkForUpdates(true) }},
		{"E", &p.banner, toggle(&s.ShowUpdateBanner)},
		{"H", &p.history, toggle(&s.KeepHistory)},
		{"L", &p.language, u.openLanguage},
		{"C", &p.openConfig, func() {
			u.st.save() // the file exists and shows the current values
			openFile(u.st.path, "")
		}},
		{"V", &p.openYtdlp, func() { openFile(filepath.Join(config.Dir(), "yt-dlp.conf"), ytdlpConfText) }},
		{"J", &p.openHistory, func() { openFile(config.HistoryPath(), "") }},
		{"R", &p.openRoot, func() { openFolder(config.RootDir()) }},
		{"X", &p.openDir, func() { openFolder(u.downloadDir()) }},
		{"G", &p.openGitHub, func() { openURL(githubURL) }},
		{"F", &p.formats, func() { u.openDefaultFormats(-1) }},
		{"P", &p.outputPath, u.openOutputPath},
		{"O", &p.openAfter, toggle(&s.OpenFolderAfterDownload)},
		{"K", &p.cookies, func() {
			// Cookies need cfg\cookies.txt, as in the action menu.
			if !s.CookiesByDefault && !fileExists(cookiesPath()) {
				u.cookiesMissing(scrPreferences)
				return
			}
			toggle(&s.CookiesByDefault)()
		}},
		{"T", &p.thumbnail, toggle(&s.EmbedThumbnail)},
		{"D", &p.subfolders, toggle(&s.PlaylistSubfolders)},
		{"S", &p.shortcuts, later("Generate ytBATCH shortcuts", "The shortcuts are built with the installer.")},
		{"W", &p.hold, func() {
			s.HoldSeconds = next(config.HoldChoices, s.HoldSeconds)
			u.st.save()
		}},
		{"Z", &p.window, func() { u.show(scrRemember) }},
		{"B", &p.back, func() { u.show(scrHome) }},
	}
	bindings := make([]binding, len(actions), len(actions)+1)
	for i, a := range actions {
		bindings[i] = binding{key: a.key, p: a.p}
	}
	bindings = append(bindings, binding{key: key.NameDeleteBackward, p: &p.back})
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

// Preferences layout, top to bottom: the heading, the columns, Go Back and
// the key hints. The heading stays at the top.
func (u *UI) layoutPrefs(gtx layout.Context) layout.Dimensions {
	p := &u.prefs
	var colTags []event.Tag
	for _, q := range append(p.left(), p.right()...) {
		colTags = append(colTags, q)
	}
	return u.screenFrame(gtx, &p.scroll, &p.lastFocus, 4, 18, u.screenHeading("Preferences"), []section{
		{w: func(gtx layout.Context) layout.Dimensions {
			d, stacked := u.columns(gtx, u.prefsLeft(), u.prefsRight())
			p.stacked = stacked
			return d
		}, tags: colTags},
	}, nil, &p.back)
}

func (u *UI) prefsLeft() []menuCol {
	p := &u.prefs
	s := &u.st.s
	return []menuCol{
		{heading: "YTBATCH", dense: true, items: []menuItem{
			{p: &p.checkStart, st: toggleRow("A", "Check for Updates on Startup...", s.CheckUpdatesOnStartup)},
			{p: &p.checkNow, st: rowStyle{keys: []string{"U"}, label: "Check for Updates now..."}},
			{hint: u.banner.lastCheckText()},
			{p: &p.banner, st: toggleRow("E", "Show Update Banner...", s.ShowUpdateBanner)},
			{p: &p.history, st: toggleRow("H", "Keep Download History...", s.KeepHistory)},
			{p: &p.language, st: rowStyle{keys: []string{"L"}, label: "Language...", value: s.Language}},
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
	dl := append([]menuItem{}, []menuItem{
		{p: &p.formats, st: rowStyle{keys: []string{"F"}, label: "Set Default Audio and Video Formats..."}},
		{hint: "Audio " + s.DefaultAudio + " · Video " + s.DefaultVideo},
		{p: &p.outputPath, st: rowStyle{keys: []string{"P"}, label: "Change Output Path..."}},
		{hint: u.downloadDir()},
		{p: &p.openAfter, st: toggleRow("O", "Open Containing Folder after Download...", s.OpenFolderAfterDownload)},
		{p: &p.cookies, st: toggleRow("K", "Use Cookies by default...", s.CookiesByDefault)},
	}...)
	if s.CookiesByDefault && !fileExists(cookiesPath()) {
		dl = append(dl, menuItem{hint: `cfg\cookies.txt not found: links start without Cookies`})
	}
	dl = append(dl, []menuItem{
		{p: &p.thumbnail, st: toggleRow("T", "Download Video Thumbnail for Audio...", s.EmbedThumbnail)},
		{p: &p.subfolders, st: toggleRow("D", "Playlists in Subfolders...", s.PlaylistSubfolders)},
		{hint: example},
	}...)
	return []menuCol{
		{heading: "DOWNLOAD", dense: true, items: dl},
		{heading: "ADVANCED", dense: true, items: []menuItem{
			{p: &p.shortcuts, st: rowStyle{keys: []string{"S"}, label: "Generate ytBATCH shortcuts..."}},
			{p: &p.hold, st: rowStyle{keys: []string{"W"}, label: "Hold Key to Cancel / Update...",
				value: holdText(s.HoldSeconds), valueOn: s.HoldSeconds > 0}},
			{hint: "Off · 1 s · 2 s · 3 s (Cancel = Esc, Update = Alt+U)"},
			{p: &p.window, st: rowStyle{keys: []string{"Z"}, label: "Remember Window and Zoom..."}},
			{hint: rememberText(s)},
		}},
	}
}
