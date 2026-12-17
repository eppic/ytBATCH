package ytdlp

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestDownloadArgs(t *testing.T) {
	root := t.TempDir()
	conf := filepath.Join(root, "yt-dlp.conf")
	o := Options{Root: root, Config: conf}
	has := func(a []string, want ...string) bool {
		i := slices.Index(a, want[0])
		return i >= 0 && i+len(want) <= len(a) && slices.Equal(a[i:i+len(want)], want)
	}
	a := o.DownloadArgs(Request{Link: "L", Audio: true, Format: "mp3", EmbedThumbnail: true, Dir: "D", Subfolders: true, Custom: `--foo "a b"`})
	for _, w := range [][]string{
		{"-x", "--audio-format", "mp3", "--embed-thumbnail"},
		{"--no-playlist", "--break-match-filters", "!playlist_index"},
		{"-P", "D", "-o", Template(true)},
		{"--foo", "a b", "--", "L"},
	} {
		if !has(a, w...) {
			t.Errorf("audio args %q lack %q", a, w)
		}
	}
	if has(a, "--config-locations") || has(a, "--write-subs") {
		t.Errorf("audio args %q", a)
	}
	// The config file is used once it exists; WAV gets no thumbnail.
	if err := os.WriteFile(conf, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	a = o.DownloadArgs(Request{Link: "L", Audio: true, Format: "wav", EmbedThumbnail: true, Playlist: true, Subs: true})
	if !has(a, "--config-locations", conf) || has(a, "--embed-thumbnail") || !has(a, "--yes-playlist") || !has(a, "--write-subs") || has(a, "--break-match-filters") {
		t.Errorf("wav args %q", a)
	}
	if a := o.DownloadArgs(Request{Link: "L", Audio: true, Format: "source"}); !has(a, "--audio-format", "best") {
		t.Errorf("source audio %q", a)
	}
	a = o.DownloadArgs(Request{Link: "L", Format: "mkv"})
	if !has(a, "--merge-output-format", "mkv") || has(a, "-x") {
		t.Errorf("video %q", a)
	}
	if a := o.DownloadArgs(Request{Link: "L", Format: "source"}); has(a, "--merge-output-format") {
		t.Errorf("source video %q", a)
	}
	a = o.DownloadArgs(Request{Link: "L", Spec: "137+bestaudio/137", Format: "mp4"})
	if !has(a, "-f", "137+bestaudio/137") || has(a, "--merge-output-format") {
		t.Errorf("spec %q", a)
	}
	if a[len(a)-1] != "L" || a[len(a)-2] != "--" {
		t.Errorf("the link is not last: %q", a)
	}
}

func TestSplitArgs(t *testing.T) {
	for in, want := range map[string][]string{
		``:                           nil,
		`  --a   b `:                 {"--a", "b"},
		`--x "a b" -o 'c d'`:         {"--x", "a b", "-o", "c d"},
		`--sub-langs "" --y`:         {"--sub-langs", "", "--y"},
		`--format=best[height<=720]`: {"--format=best[height<=720]"},
	} {
		if got := SplitArgs(in); !slices.Equal(got, want) {
			t.Errorf("SplitArgs(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseLine(t *testing.T) {
	e := ParseLine("[ytbatch] downloading|130048|252182|NA|5071601.1|3|12| 51.6%| 246.27KiB|   4.84MiB/s|00:01")
	p := e.Progress
	if p == nil || p.Done != 130048 || p.Total != 252182 || p.Estimate || p.Index != 3 || p.Count != 12 || p.ETA != "00:01" {
		t.Fatalf("progress %+v", p)
	}
	if e.Line != "[download] 51.6% of 246.27KiB at 4.84MiB/s ETA 00:01" || e.Phase != "Downloading" {
		t.Errorf("line %q phase %q", e.Line, e.Phase)
	}
	if f := p.Fraction(); f < 0.51 || f > 0.52 {
		t.Errorf("fraction %v", f)
	}
	e = ParseLine("[ytbatch] downloading|100|NA|1000|NA|NA|NA|10.0%|~1KiB|Unknown B/s|NA")
	if e.Progress.Total != 1000 || !e.Progress.Estimate || e.Progress.Index != 0 || e.Line != "[download] 10.0% of ~1KiB" {
		t.Errorf("estimate %+v, line %q", e.Progress, e.Line)
	}
	if e := ParseLine("[ytbatch-title] Me at the zoo"); e.Title != "Me at the zoo" || e.Line != "" {
		t.Errorf("title %+v", e)
	}
	if e := ParseLine(`[ytbatch-file] C:\x\Me at the zoo.mp3`); e.File != `C:\x\Me at the zoo.mp3` {
		t.Errorf("file %+v", e)
	}
	if e := ParseLine("[ExtractAudio] Destination: x.mp3"); e.Phase != "Converting" || e.Line == "" {
		t.Errorf("convert %+v", e)
	}
	if e := ParseLine("[Merger] Merging formats into x.mp4"); e.Phase != "Merging" {
		t.Errorf("merge %+v", e)
	}
}

func TestParseLineSleep(t *testing.T) {
	for _, c := range []struct {
		line string
		wait float64
		site bool
	}{
		{"[download] Sleeping 5.00 seconds as required by the site...", 5, true},
		{"[download] Sleeping 3.50 seconds ...", 3.5, false},
		{"[youtube:tab] Sleeping 2 seconds ...", 2, false},
		{"[download] Destination: Sleeping 5 seconds.mp3", 0, false},
		{"Sleeping 5 seconds", 0, false},
	} {
		e := ParseLine(c.line)
		if e.Wait != c.wait || e.WaitSite != c.site || e.Line == "" {
			t.Errorf("%q: %+v", c.line, e)
		}
	}
}

func TestScanLines(t *testing.T) {
	data := "a\r\nb\rc\nd"
	var got []string
	for len(data) > 0 {
		n, tok, _ := scanLines([]byte(data), true)
		got = append(got, string(tok))
		data = data[n:]
	}
	if strings.Join(got, ",") != "a,b,c,d" {
		t.Errorf("lines %q", got)
	}
}

func TestParseLineItemsAndAlready(t *testing.T) {
	e := ParseLine("[download] Downloading item 4 of 1604")
	if e.Item != 4 || e.Items != 1604 || e.Line == "" {
		t.Errorf("item line: %+v", e)
	}
	e = ParseLine(`[download] C:\x\Me at the zoo.mp3 has already been downloaded`)
	if !e.Already {
		t.Errorf("already: %+v", e)
	}
	if e := ParseLine("[download] Destination: x.mp3"); e.Already || e.Items != 0 {
		t.Errorf("destination: %+v", e)
	}
}

// fakeYtdlp writes a shell script that prints lines like yt-dlp and then
// waits $FAKE_WAIT seconds.
func fakeYtdlp(t *testing.T, lines ...string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("needs a shell")
	}
	s := "#!/bin/sh\n"
	for _, l := range lines {
		s += "echo '" + l + "'\n"
	}
	s += "sleep \"${FAKE_WAIT:-0}\"\n"
	exe := filepath.Join(t.TempDir(), "yt-dlp")
	if err := os.WriteFile(exe, []byte(s), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

// With Playlist off, a link that turns out to be a playlist is stopped at
// once; with Playlist on, or for a single video, yt-dlp runs to its end.
func TestDownloadStopsPlaylistWhenOff(t *testing.T) {
	playlist := fakeYtdlp(t,
		"[youtube:tab] Extracting URL: https://www.youtube.com/playlist?list=PL1",
		"[download] Downloading playlist: Short Test Videos",
		"[download] Downloading item 1 of 12")
	filtered := fakeYtdlp(t,
		"[youtube:tab] Playlist X: Downloading 12 items of 12",
		"[download] Short Test Video 1 At 5 Seconds does not pass filter (!playlist_index), skipping ..",
		"[info] Encountered a video that did not match filter, stopping due to --break-match-filter")
	video := fakeYtdlp(t,
		"[youtube:tab] Downloading just the video abc because of --no-playlist",
		"[youtube] abc: Downloading webpage")
	run := func(exe string, on bool) (error, time.Duration) {
		r := Request{Link: "https://example.com/x", Playlist: on, Dir: t.TempDir()}
		start := time.Now()
		err := Download(context.Background(), exe, Options{Root: t.TempDir()}, r, func(Event) {})
		return err, time.Since(start)
	}

	t.Setenv("FAKE_WAIT", "3")
	if err, took := run(playlist, false); !errors.Is(err, ErrPlaylist) || took > 2*time.Second {
		t.Fatalf("Playlist off: %v after %v", err, took)
	}
	// If yt-dlp words "Downloading playlist" differently, its filter
	// still stops it, and that is recognized too.
	if err, took := run(filtered, false); !errors.Is(err, ErrPlaylist) || took > 2*time.Second {
		t.Fatalf("filtered: %v after %v", err, took)
	}
	t.Setenv("FAKE_WAIT", "0")
	if err, _ := run(playlist, true); err != nil {
		t.Fatalf("Playlist on: %v", err)
	}
	if err, _ := run(video, false); err != nil {
		t.Fatalf("single video: %v", err)
	}
}
