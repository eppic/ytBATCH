package migrate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/eppic/ytBATCH/internal/config"
)

func TestOutputPath(t *testing.T) {
	root := `C:\Users\Jörg\AppData\Roaming\ytBATCH`
	home := `C:\Users\Jörg`
	env := func(k string) string {
		if strings.EqualFold(k, "userprofile") {
			return home
		}
		return ""
	}
	for _, c := range []struct{ in, want string }{
		{`C:\Users\Jörg\Downloads\ytBATCH`, ""},
		{`c:\users\jörg\downloads\ytbatch\`, ""},
		{`%userprofile%\Downloads\ytBATCH`, ""},
		{`..\dl\ `, root + `\dl`},
		{`"D:\Music Videos"`, `D:\Music Videos`},
		{`D:/Music//Videos/`, `D:\Music\Videos`},
		{`%NOPE%\x`, root + `\bin\%NOPE%\x`},
		{`\\nas\share\yt`, `\\nas\share\yt`},
		{`D:\`, `D:\`},
		{``, ``},
	} {
		if got := outputPath(c.in, root, home, env); got != c.want {
			t.Errorf("outputPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestApplyUserConfig(t *testing.T) {
	data := "set Destination=..\\dl\\ \r\nset DestOpen=T\r\nset AutoCookies=T\r\nset DefaultAudio=best\r\nset DefaultVideo=ogg\r\n" +
		"set HstEnb=T\r\nset CleanQueueStart=T\r\nset ytdlv=yt-dlp\r\nset EmbThb=F\r\nset AUEnb=F\r\n"
	s := config.Defaults()
	applyUserConfig(&s, []byte(data), `C:\ytb`, `C:\Users\x`, false)
	want := config.Defaults()
	want.OutputPath = `C:\ytb\dl`
	want.OpenFolderAfterDownload = true
	want.CookiesByDefault = false // no cookies.txt
	want.DefaultAudio = "source"
	want.DefaultVideo = "mkv"
	want.KeepHistory = true
	want.EmbedThumbnail = false
	want.CheckUpdatesOnStartup = false
	if s != want {
		t.Errorf("got  %+v\nwant %+v", s, want)
	}
	s = config.Defaults()
	applyUserConfig(&s, []byte("SET AutoCookies=T\nset DefaultAudio=FLAC\nset DefaultVideo=webm\ngarbage\n"), `C:\ytb`, `C:\Users\x`, true)
	if !s.CookiesByDefault || s.DefaultAudio != "flac" || s.DefaultVideo != "mp4" {
		t.Errorf("second: %+v", s)
	}
	// An empty UserConfig.bat (a fresh 2.x portable copy) gives the defaults.
	s = config.Defaults()
	applyUserConfig(&s, nil, `C:\ytb`, `C:\Users\x`, false)
	if s != config.Defaults() {
		t.Errorf("empty: %+v", s)
	}
}

// oldInstall builds a 2.9.3 folder as the old updater leaves it after
// copying the bridge zip over it.
func oldInstall(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"ytBATCH.bat":              "@start \"\" \"%~dp0ytBATCH.exe\" %*\r\n",
		"ytBATCH.exe":              "MZ",
		"Updater.bat":              "old updater",
		"QueueList.bat":            "queue",
		"History.txt":              "a download\r\n",
		"bin/Launcher.bat":         "@start \"\" \"%~dp0..\\ytBATCH.exe\" --migrate & exit\r\n",
		"bin/MainMenu.bat":         "menu",
		"bin/AudioDL.bat":          "audio",
		"bin/makeshortcut.ps1":     "ps",
		"bin/versionnumber.info":   "2.9.3\r\n",
		"bin/256.ico":              "ico",
		"cfg/UserConfig.bat":       "set DefaultAudio=m4a\r\nset AUEnb=T\r\n",
		"cfg/youtube-dl.conf":      "--embed-chapters\r\n",
		"cfg/cookies.txt":          "cookies",
		"cfg/installation.info":    "",
		"exe/yt-dlp.exe":           "yt-dlp",
		"exe/ffmpeg.exe":           "ffmpeg",
		"exe/_internal/python.dll": "dll",
		"temp/ytBATCH.exe":         "MZ",
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestRun(t *testing.T) {
	root := oldInstall(t)
	if !Needed(root) {
		t.Fatal("Needed is false for an old install with the bridge")
	}
	r := Run(root)
	if r.From != "2.9.3" || !r.Converted {
		t.Fatalf("result %+v", r)
	}
	exists := func(name string) bool {
		_, err := os.Stat(filepath.Join(root, filepath.FromSlash(name)))
		return err == nil
	}
	for _, name := range []string{"ytBATCH.exe", "ytBATCH.bat", "History.txt", "bin/Launcher.bat", "bin/256.ico",
		"cfg/settings.ini", "cfg/yt-dlp.conf", "cfg/cookies.txt", "cfg/installation.info", "cfg/migration.log",
		"tools/yt-dlp.exe", "tools/ffmpeg.exe", "tools/_internal/python.dll"} {
		if !exists(name) {
			t.Errorf("%s is gone", name)
		}
	}
	for _, name := range []string{"Updater.bat", "QueueList.bat", "bin/MainMenu.bat", "bin/AudioDL.bat", "bin/makeshortcut.ps1",
		"bin/versionnumber.info", "cfg/UserConfig.bat", "cfg/youtube-dl.conf", "exe", "temp"} {
		if exists(name) {
			t.Errorf("%s is still there", name)
		}
	}
	s, err := config.Load(filepath.Join(root, "cfg", "settings.ini"))
	if err != nil || s.DefaultAudio != "m4a" {
		t.Errorf("settings: %+v, %v", s, err)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "cfg", "yt-dlp.conf")); string(b) != "--embed-chapters\r\n" {
		t.Errorf("yt-dlp.conf holds %q", b)
	}
	if Needed(root) {
		t.Error("Needed is still true after the migration")
	}
	// A second run changes nothing and does not convert again.
	r = Run(root)
	if r.Converted || !exists("cfg/settings.ini") || !exists("tools/yt-dlp.exe") {
		t.Errorf("second run: %+v", r)
	}
}

// A half migration (e.g. a file was in use) is finished by the next start.
func TestRunFinishesLater(t *testing.T) {
	root := oldInstall(t)
	// settings.ini from an earlier run: UserConfig.bat must not overwrite it.
	s := config.Defaults()
	s.DefaultAudio = "wav"
	s.Save(filepath.Join(root, "cfg", "settings.ini"))
	// a newer yt-dlp in tools already
	os.MkdirAll(filepath.Join(root, "tools"), 0o755)
	os.WriteFile(filepath.Join(root, "tools", "yt-dlp.exe"), []byte("new"), 0o644)
	r := Run(root)
	if r.Converted {
		t.Error("converted again")
	}
	if got, _ := config.Load(filepath.Join(root, "cfg", "settings.ini")); got.DefaultAudio != "wav" {
		t.Errorf("settings.ini was overwritten: %s", got.DefaultAudio)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "tools", "yt-dlp.exe")); string(b) != "new" {
		t.Errorf("tools\\yt-dlp.exe = %q, the old one replaced the newer", b)
	}
}

func TestNeededNeedsTheBridge(t *testing.T) {
	root := oldInstall(t)
	// The 2.x Launcher.bat (or a source checkout) is no reason to migrate.
	os.WriteFile(filepath.Join(root, "bin", "Launcher.bat"), []byte("@echo off\r\ncall MainMenu.bat\r\n"), 0o644)
	if Needed(root) {
		t.Error("Needed without the bridge")
	}
	if Needed(t.TempDir()) {
		t.Error("Needed for an empty folder")
	}
}
