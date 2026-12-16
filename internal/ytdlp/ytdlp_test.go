package ytdlp

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParseVideo(t *testing.T) {
	data, err := os.ReadFile("testdata/video.json")
	if err != nil {
		t.Fatal(err)
	}
	info, err := Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if info.Duration != "3:33" || info.Playlist || info.Title == "" {
		t.Errorf("info = %q %q %v", info.Title, info.Duration, info.Playlist)
	}
	for _, f := range append(info.Audio, info.Video...) {
		if f.Ext == "mhtml" {
			t.Errorf("storyboard %s listed", f.ID)
		}
	}
	find := func(list []Format, id string) Format {
		t.Helper()
		for _, f := range list {
			if f.ID == id {
				return f
			}
		}
		t.Fatalf("format %s missing", id)
		return Format{}
	}
	a := find(info.Audio, "140")
	if a.Quality != "130k" || a.Codec != "mp4a.40.2" || a.Note != "medium" || a.Size != "3.3 MB" || a.Spec() != "140" {
		t.Errorf("140 = %+v, spec %s", a, a.Spec())
	}
	find(info.Audio, "234") // HLS audio: codec unknown, still audio
	v := find(info.Video, "137")
	if v.Quality != "1920×1080 25" || v.Codec != "avc1.640028" || v.Note != "1080p" || v.Spec() != "137+bestaudio/137" {
		t.Errorf("137 = %+v, spec %s", v, v.Spec())
	}
	m := find(info.Video, "18")
	if !m.HasAudio || m.Note != "360p with audio" || m.Spec() != "18" || m.Size != "~11.3 MB" {
		t.Errorf("18 = %+v, spec %s", m, m.Spec())
	}
	h := find(info.Video, "270")
	if h.Note != "m3u8" || h.Size == "" || h.Size[0] != '~' {
		t.Errorf("270 = %+v", h)
	}
}

func TestParsePlaylist(t *testing.T) {
	info, err := Parse([]byte(`{"_type":"playlist","entries":[{"title":"First","duration":3725,
		"formats":[{"format_id":"251","ext":"webm","vcodec":"none","acodec":"opus","abr":130,"language":"en"},
		{"format_id":"251-1","ext":"webm","vcodec":"none","acodec":"opus","abr":130,"language":"de","format_note":"medium"}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if !info.Playlist || info.Title != "First" || info.Duration != "1:02:05" || len(info.Audio) != 2 {
		t.Fatalf("info = %+v", info)
	}
	// Several languages: the language tells them apart.
	if info.Audio[1].Note != "[de] medium" {
		t.Errorf("note = %q", info.Audio[1].Note)
	}
	if _, err := Parse([]byte(`{"_type":"playlist","entries":[]}`)); err == nil {
		t.Error("empty playlist: no error")
	}
}

func TestSpec(t *testing.T) {
	for in, want := range map[string]string{
		"137":                 "137+bestaudio/137",
		"137+140":             "137+140",
		"bestvideo+bestaudio": "bestvideo+bestaudio",
		"best[height<=720]":   "best[height<=720]",
	} {
		if got := Spec(in); got != want {
			t.Errorf("Spec(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestErrorMessage(t *testing.T) {
	got := errorMessage("WARNING: x\nERROR: [youtube] abc: Video unavailable\n", errors.New("exit status 1"))
	if got != "[youtube] abc: Video unavailable" {
		t.Errorf("got %q", got)
	}
	if got := errorMessage("", errors.New("exit status 1")); got != "exit status 1" {
		t.Errorf("got %q", got)
	}
}

func TestFind(t *testing.T) {
	root := t.TempDir()
	t.Setenv("PATH", "")
	if _, err := Find(root); !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v", err)
	}
	tools := filepath.Join(root, "tools")
	if err := os.Mkdir(tools, 0o755); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(tools, exeName("yt-dlp"))
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := Find(root); err != nil || got != exe {
		t.Errorf("Find = %q, %v", got, err)
	}
	// ytBATCH's own deno goes to yt-dlp.
	deno := filepath.Join(tools, exeName("deno"))
	if err := os.WriteFile(deno, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	a := Options{Root: root, Cookies: "c.txt"}.args()
	want := []string{"--encoding", "utf-8", "--js-runtimes", "deno:" + deno, "--cookies", "c.txt"}
	if len(a) != len(want) {
		t.Fatalf("args = %q", a)
	}
	for i := range a {
		if a[i] != want[i] {
			t.Errorf("args = %q, want %q", a, want)
		}
	}
}
