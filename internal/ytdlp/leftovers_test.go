package ytdlp

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestLeftovers(t *testing.T) {
	dir := t.TempDir()
	p := func(name string) string { return filepath.Join(dir, name) }
	write := func(names ...string) {
		for _, n := range names {
			if err := os.WriteFile(p(n), nil, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// A finished video, an earlier file and the video that was cancelled.
	write("01 - Done.mp3", "Old [HD].mp4",
		"02 - Half [HD].jpg", "02 - Half [HD].en.vtt", "02 - Half [HD].f401.mp4", "02 - Half [HD].f251.webm.part",
		"02 - Half [HD].f251.webm.part-Frag3", "02 - Half [HD].temp.mp4")
	var l leftovers
	for _, line := range []string{
		"[info] Writing video thumbnail 40 to: " + p("01 - Done.jpg"),
		"[download] Destination: " + p("01 - Done.webm"),
		"[ExtractAudio] Destination: " + p("01 - Done.mp3"),
		markFile + p("01 - Done.mp3"),
		"[download] Downloading item 2 of 5",
		"[download] " + p("Old [HD].mp4") + " has already been downloaded",
		"[info] Writing video thumbnail 40 to: " + p("02 - Half [HD].jpg"),
		"[info] Writing video subtitles to: " + p("02 - Half [HD].en.vtt"),
		"[download] Destination: " + p("02 - Half [HD].f401.mp4"),
		"[download] Destination: " + p("02 - Half [HD].f251.webm"),
		`[Merger] Merging formats into "` + p("02 - Half [HD].mp4") + `"`,
	} {
		l.see(line)
	}
	l.remove()
	var left []string
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if want := []string{"01 - Done.mp3", "Old [HD].mp4"}; !slices.Equal(left, want) {
		t.Errorf("left %q, want %q", left, want)
	}
}

func TestLeftoversThumbnailPNG(t *testing.T) {
	var l leftovers
	l.see(`[ThumbnailsConvertor] Converting thumbnail "C:\x\A b.webp" to png`)
	if want := []string{`C:\x\A b.png`}; !slices.Equal(l.files, want) {
		t.Errorf("files %q, want %q", l.files, want)
	}
}
