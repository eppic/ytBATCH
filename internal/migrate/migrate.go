// Package migrate turns a ytBATCH 2.x folder into a 3.x one, on the first
// start after the old updater copied the bridge zip over it
// (release/update-bridge.md 9.4 in the wiki). Every step checks what is
// there, so running it again does no harm and finishes what an earlier
// run left.
package migrate

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/eppic/ytBATCH/internal/config"
	"github.com/eppic/ytBATCH/internal/shortcut"
)

// Result says what a run did.
type Result struct {
	From      string // the old version, e.g. "2.9.3"; "" if unknown
	Converted bool   // the 2.x settings were taken over in this run
	Log       []string
}

func (r *Result) logf(format string, a ...any) {
	r.Log = append(r.Log, fmt.Sprintf(format, a...))
}

// Needed reports whether root holds 2.x files and the bridge from the
// zip, so a start without --migrate (e.g. after a failed run) migrates
// too. The bridge check keeps it away from a folder that only looks like
// 2.x, such as the source repository.
func Needed(root string) bool {
	b, err := os.ReadFile(filepath.Join(root, "bin", "Launcher.bat"))
	if err != nil || !bytes.Contains(bytes.ToLower(b), []byte("ytbatch.exe")) {
		return false
	}
	return legacy(root)
}

// legacy reports whether 2.x files are left in root.
func legacy(root string) bool {
	for _, p := range []string{
		filepath.Join("cfg", "UserConfig.bat"),
		filepath.Join("bin", "MainMenu.bat"),
		"Updater.bat",
		"exe",
	} {
		if _, err := os.Stat(filepath.Join(root, p)); err == nil {
			return true
		}
	}
	return false
}

// Run migrates root and appends what it did to cfg\migration.log.
func Run(root string) Result {
	var r Result
	r.logf("migration from 2.x, %s", time.Now().Format(time.DateTime))
	if b, err := os.ReadFile(filepath.Join(root, "bin", "versionnumber.info")); err == nil {
		r.From = strings.TrimSpace(string(b))
		r.logf("old version %s", r.From)
	}
	cfg := filepath.Join(root, "cfg")
	migrateSettings(&r, root, cfg)
	migrateYtdlpConfig(&r, cfg)
	migrateTools(&r, root)
	cleanUp(&r, root)
	fixShortcuts(&r, root)
	writeLog(r, cfg)
	return r
}

// migrateSettings turns cfg\UserConfig.bat into cfg\settings.ini. The old
// file is read as text, never run. A settings.ini that is there already
// wins (an earlier run made it).
func migrateSettings(r *Result, root, cfg string) {
	old := filepath.Join(cfg, "UserConfig.bat")
	data, err := os.ReadFile(old)
	if err != nil {
		return
	}
	dst := filepath.Join(cfg, "settings.ini")
	if _, err := os.Stat(dst); err == nil {
		r.logf("settings.ini is there already; UserConfig.bat not used")
	} else {
		home, _ := os.UserHomeDir()
		s := config.Defaults()
		_, cookiesErr := os.Stat(filepath.Join(cfg, "cookies.txt"))
		applyUserConfig(&s, data, root, home, cookiesErr == nil)
		if err := s.Save(dst); err != nil {
			r.logf("cannot write settings.ini: %v", err)
			return // keep UserConfig.bat for the next try
		}
		r.Converted = true
		r.logf("settings taken over: output %q, audio %s, video %s, open folder %v, cookies %v, history %v, thumbnail %v, update check %v",
			s.OutputPath, s.DefaultAudio, s.DefaultVideo, s.OpenFolderAfterDownload, s.CookiesByDefault, s.KeepHistory, s.EmbedThumbnail, s.CheckUpdatesOnStartup)
	}
	remove(r, old)
}

// userConfig reads the "set Key=Value" lines of a 2.x UserConfig.bat.
func userConfig(data []byte) map[string]string {
	m := map[string]string{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		rest, ok := cutFold(line, "set ")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		if len(rest) > 1 && rest[0] == '"' {
			rest = strings.TrimSuffix(rest[1:], `"`)
		}
		k, v, ok := strings.Cut(rest, "=")
		if !ok {
			continue
		}
		// A trailing space is part of the value in cmd ("..\dl\ "); it
		// is never meant, so it goes.
		m[strings.ToLower(strings.TrimSpace(k))] = strings.TrimSpace(v)
	}
	return m
}

func cutFold(s, prefix string) (string, bool) {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}
	return s, false
}

// applyUserConfig puts the 2.x settings into s. Missing or odd values keep
// the defaults. Cookies by default needs cookies.txt, as in 3.0.
func applyUserConfig(s *config.Settings, data []byte, root, home string, haveCookies bool) {
	m := userConfig(data)
	flag := func(key string, dst *bool) {
		switch strings.ToUpper(m[key]) {
		case "T":
			*dst = true
		case "F":
			*dst = false
		}
	}
	if v, ok := m["destination"]; ok {
		s.OutputPath = outputPath(v, root, home, os.Getenv)
	}
	flag("destopen", &s.OpenFolderAfterDownload)
	flag("autocookies", &s.CookiesByDefault)
	if !haveCookies {
		s.CookiesByDefault = false
	}
	flag("hstenb", &s.KeepHistory)
	flag("embthb", &s.EmbedThumbnail)
	flag("auenb", &s.CheckUpdatesOnStartup)
	switch a := strings.ToLower(m["defaultaudio"]); a {
	case "best":
		s.DefaultAudio = "source"
	case "none", "source", "wav", "mp3", "m4a", "flac":
		s.DefaultAudio = a
	}
	switch v := strings.ToLower(m["defaultvideo"]); v {
	case "ogg": // a 2.x choice 3.0 does not have; mkv holds the same streams
		s.DefaultVideo = "mkv"
	case "none", "source", "mp4", "mkv":
		s.DefaultVideo = v
	}
}

// outputPath turns a 2.x Destination into the 3.0 OutputPath: %VAR% are
// expanded, a relative path (the "Root" choice wrote "..\dl\") counts from
// bin, and the default Downloads\ytBATCH becomes "" (the default).
// Windows paths, also when the tests run elsewhere.
func outputPath(v, root, home string, getenv func(string) string) string {
	v = strings.TrimSpace(strings.Trim(strings.TrimSpace(v), `"`))
	v = expandPercent(v, getenv)
	if v == "" {
		return ""
	}
	if !winAbs(v) {
		v = winJoin(root, "bin", v)
	}
	v = winClean(v)
	if home != "" && strings.EqualFold(v, winClean(winJoin(home, "Downloads", "ytBATCH"))) {
		return ""
	}
	return v
}

// expandPercent replaces %NAME% with the environment variable, as cmd
// does; unknown names stay as they are.
func expandPercent(s string, getenv func(string) string) string {
	var b strings.Builder
	for {
		i := strings.IndexByte(s, '%')
		if i < 0 {
			break
		}
		j := strings.IndexByte(s[i+1:], '%')
		if j < 0 {
			break
		}
		name := s[i+1 : i+1+j]
		if val := getenv(name); name != "" && val != "" {
			b.WriteString(s[:i])
			b.WriteString(val)
		} else {
			b.WriteString(s[:i+2+j])
		}
		s = s[i+2+j:]
	}
	b.WriteString(s)
	return b.String()
}

func winAbs(p string) bool {
	return len(p) >= 3 && p[1] == ':' && (p[2] == '\\' || p[2] == '/') || strings.HasPrefix(p, `\\`)
}

func winJoin(parts ...string) string { return strings.Join(parts, `\`) }

// winClean resolves "." and ".." and doubled or forward slashes.
func winClean(p string) string {
	unc := strings.HasPrefix(p, `\\`)
	s := path.Clean(strings.ReplaceAll(p, `\`, "/"))
	s = strings.ReplaceAll(s, "/", `\`)
	if unc && !strings.HasPrefix(s, `\\`) {
		s = `\` + s
	}
	if len(s) == 2 && s[1] == ':' {
		s += `\`
	}
	return s
}

// migrateYtdlpConfig renames the yt-dlp options file of 2.x
// (cfg\youtube-dl.conf, earlier cfg\custom.conf) to cfg\yt-dlp.conf.
func migrateYtdlpConfig(r *Result, cfg string) {
	dst := filepath.Join(cfg, "yt-dlp.conf")
	for _, name := range []string{"youtube-dl.conf", "custom.conf"} {
		src := filepath.Join(cfg, name)
		fi, err := os.Stat(src)
		if err != nil {
			continue
		}
		if _, err := os.Stat(dst); err == nil {
			if fi.Size() == 0 {
				remove(r, src) // empty: nothing to keep
			} else {
				r.logf("kept %s: yt-dlp.conf is there already", name)
			}
			continue
		}
		if err := os.Rename(src, dst); err != nil {
			r.logf("cannot rename %s: %v", name, err)
			continue
		}
		r.logf("renamed %s to yt-dlp.conf", name)
	}
}

// migrateTools moves yt-dlp and ffmpeg from exe\ to tools\ (the tool
// updates replace them later) and removes exe\. youtube-dl goes.
func migrateTools(r *Result, root string) {
	src := filepath.Join(root, "exe")
	if _, err := os.Stat(src); err != nil {
		return
	}
	dst := filepath.Join(root, "tools")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		r.logf("cannot create tools: %v", err)
		return
	}
	ok := true
	for _, name := range []string{"yt-dlp.exe", "_internal", "ffmpeg.exe", "ffprobe.exe"} {
		from := filepath.Join(src, name)
		if _, err := os.Stat(from); err != nil {
			continue
		}
		to := filepath.Join(dst, name)
		if _, err := os.Stat(to); err == nil {
			continue // a newer one is there
		}
		if err := os.Rename(from, to); err != nil {
			r.logf("cannot move exe\\%s: %v", name, err)
			ok = false
			continue
		}
		r.logf("moved exe\\%s to tools", name)
	}
	if ok {
		removeAll(r, src)
	}
}

// cleanUp removes the 2.x program files. bin\Launcher.bat (the bridge)
// and bin\256.ico (old shortcuts may still show it) stay; so does
// cfg\installation.info, which marks an installed copy.
func cleanUp(r *Result, root string) {
	bin := filepath.Join(root, "bin")
	if entries, err := os.ReadDir(bin); err == nil {
		for _, e := range entries {
			n := e.Name()
			if strings.EqualFold(n, "Launcher.bat") || e.IsDir() {
				continue
			}
			if strings.EqualFold(filepath.Ext(n), ".bat") || strings.EqualFold(n, "makeshortcut.ps1") || strings.EqualFold(n, "versionnumber.info") {
				remove(r, filepath.Join(bin, n))
			}
		}
	}
	for _, n := range []string{"Updater.bat", "update.info", "updatecheck_temp.info", "ytb_temp.zip", "QueueList.bat"} {
		remove(r, filepath.Join(root, n))
	}
	for _, n := range []string{"temp", "ytBATCH-main"} {
		removeAll(r, filepath.Join(root, n))
	}
}

// fixShortcuts points shortcuts named ytBATCH that start the old
// ytBATCH.bat of this folder to ytBATCH.exe, so no console window flashes.
func fixShortcuts(r *Result, root string) {
	bat := filepath.Join(root, "ytBATCH.bat")
	exe := filepath.Join(root, "ytBATCH.exe")
	for _, place := range shortcut.Places() {
		lnk := filepath.Join(place, "ytBATCH.lnk")
		l, err := shortcut.Read(lnk)
		if err != nil || !sameFile(l.Target, bat) {
			continue
		}
		if err := shortcut.Write(lnk, shortcut.Link{Target: exe, Dir: root}); err != nil {
			r.logf("cannot update shortcut %s: %v", lnk, err)
			continue
		}
		r.logf("shortcut %s now starts ytBATCH.exe", lnk)
	}
}

// sameFile also matches a path in another form (short 8.3 names, case).
func sameFile(a, b string) bool {
	if strings.EqualFold(filepath.Clean(a), filepath.Clean(b)) {
		return true
	}
	fa, err1 := os.Stat(a)
	fb, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && os.SameFile(fa, fb)
}

func remove(r *Result, p string) {
	err := os.Remove(p)
	switch {
	case err == nil:
		r.logf("removed %s", p)
	case !errors.Is(err, os.ErrNotExist):
		r.logf("cannot remove %s: %v", p, err)
	}
}

func removeAll(r *Result, p string) {
	if _, err := os.Stat(p); err != nil {
		return
	}
	if err := os.RemoveAll(p); err != nil {
		r.logf("cannot remove %s: %v", p, err)
		return
	}
	r.logf("removed %s", p)
}

// writeLog appends the run to cfg\migration.log, for help when something
// went wrong.
func writeLog(r Result, cfg string) {
	if err := os.MkdirAll(cfg, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(cfg, "migration.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	for _, l := range r.Log {
		fmt.Fprint(f, l, "\r\n")
	}
	fmt.Fprint(f, "\r\n")
}
