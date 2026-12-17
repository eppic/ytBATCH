package ytdlp

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Request is one download, with the options of the action menu.
type Request struct {
	Link   string
	Audio  bool
	Format string // audio: source, wav, mp3, m4a, flac; video: source, mp4, mkv
	Spec   string // a -f selection from List All; Format is not used then

	SpecName  string // the picked ID or the typed text, for the screen
	SpecTyped bool   // typed, not picked from the list

	Playlist bool
	Subs     bool
	Custom   string // the user's extra options, as typed

	Dir            string // download folder
	Subfolders     bool   // playlists go into a folder of their own
	EmbedThumbnail bool   // audio only, as in 2.9.3
}

// Template is the output template below Dir. With subfolders a playlist's
// files go into a folder named after it, numbered in playlist order; a
// single video has no playlist title, so its folder is "." (yt-dlp would
// turn a separator inside a field into a lookalike character). The number
// is a field of its own: yt-dlp pads it with zeros to the length of the
// last index only there, not inside a "&{}" replacement.
func Template(subfolders bool) string {
	if subfolders {
		return "%(playlist_title|.)s/%(playlist_index|)s%(playlist_index& - |)s%(title)s.%(ext)s"
	}
	return "%(title)s.%(ext)s"
}

// Prefixes of the lines ytBATCH asks yt-dlp for (see DownloadArgs).
const (
	markProgress = "[ytbatch] "
	markTitle    = "[ytbatch-title] "
	markFile     = "[ytbatch-file] "
)

// progressTemplate reports the progress as numbers and as yt-dlp's text.
const progressTemplate = "download:" + markProgress +
	"%(progress.status)s|%(progress.downloaded_bytes)s|%(progress.total_bytes)s|%(progress.total_bytes_estimate)s|" +
	"%(progress.speed)s|%(info.playlist_index)s|%(info.n_entries)s|" +
	"%(progress._percent_str)s|%(progress._total_bytes_str)s|%(progress._speed_str)s|%(progress._eta_str)s"

// DownloadArgs are yt-dlp's arguments for r, as 2.9.3 built them (-i,
// metadata, the yt-dlp config file, playlist, subtitles, cookies, custom
// options) plus what the progress display needs.
func (o Options) DownloadArgs(r Request) []string {
	a := o.args()
	ffmpeg := filepath.Join(o.Root, "tools", exeName("ffmpeg"))
	if fi, err := os.Stat(ffmpeg); err == nil && !fi.IsDir() {
		a = append(a, "--ffmpeg-location", filepath.Dir(ffmpeg))
	}
	if o.Config != "" {
		if fi, err := os.Stat(o.Config); err == nil && !fi.IsDir() {
			a = append(a, "--config-locations", o.Config)
		}
	}
	switch {
	case r.Spec != "":
		a = append(a, "-f", r.Spec)
	case r.Audio:
		f := r.Format
		if f == "source" || f == "" {
			f = "best"
		}
		a = append(a, "-x", "--audio-format", f)
		// WAV cannot hold a thumbnail; yt-dlp would fail the download.
		if r.EmbedThumbnail && f != "wav" {
			a = append(a, "--embed-thumbnail")
		}
	default:
		if r.Format != "" && r.Format != "source" {
			a = append(a, "--merge-output-format", r.Format)
		}
	}
	if r.Playlist {
		a = append(a, "--yes-playlist")
	} else {
		// --no-playlist only picks the video of "watch?v=…&list=…". The
		// filter makes yt-dlp stop by itself at a playlist's first entry,
		// before it downloads anything (see startsPlaylist).
		a = append(a, "--no-playlist", "--break-match-filters", noPlaylistFilter)
	}
	if r.Subs {
		a = append(a, "--write-subs")
	}
	a = append(a,
		"-i", "--embed-metadata",
		"-P", r.Dir, "-o", Template(r.Subfolders),
		"--newline", "--progress-template", progressTemplate,
		"--print", "before_dl:"+markTitle+"%(title)s",
		"--print", "after_move:"+markFile+"%(filepath)s",
		"--no-quiet", // --print would make yt-dlp quiet
	)
	a = append(a, SplitArgs(r.Custom)...)
	return append(a, "--", r.Link)
}

// SplitArgs splits typed options like a shell: spaces separate them,
// quotes ("…" or '…') keep spaces inside.
func SplitArgs(s string) []string {
	var out []string
	var cur strings.Builder
	var quote rune
	in := false
	for _, c := range s {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				cur.WriteRune(c)
			}
		case c == '"' || c == '\'':
			quote, in = c, true
		case unicode.IsSpace(c):
			if in {
				out = append(out, cur.String())
				cur.Reset()
				in = false
			}
		default:
			cur.WriteRune(c)
			in = true
		}
	}
	if in {
		out = append(out, cur.String())
	}
	return out
}

// Progress is a progress line of yt-dlp.
type Progress struct {
	Finished bool  // this file is downloaded
	Done     int64 // bytes
	Total    int64 // bytes, 0 if unknown
	Estimate bool  // Total is an estimate
	Speed    float64
	Index    int // position in the playlist, 0 if none
	Count    int // playlist length, 0 if none
	Percent  string
	ETA      string // "00:01"
}

// Fraction is how far the file is, 0 to 1.
func (p Progress) Fraction() float32 {
	if p.Finished {
		return 1
	}
	if p.Total <= 0 {
		return 0
	}
	return min(float32(p.Done)/float32(p.Total), 1)
}

// Text is the progress as yt-dlp would print it.
func (p Progress) Text(totalStr, speedStr string) string {
	s := "[download] " + p.Percent
	if totalStr != "" {
		s += " of " + totalStr
	}
	if speedStr != "" {
		s += " at " + speedStr
	}
	if p.ETA != "" && !p.Finished {
		s += " ETA " + p.ETA
	}
	return s
}

// Event is something yt-dlp reported, line by line.
type Event struct {
	Line     string    // text for the output box, "" for none
	Progress *Progress // a progress update; Line is its text
	Title    string    // the title of the video that starts now
	File     string    // a file that is finished and in place
	Phase    string    // "Downloading", "Converting", "Merging", "Finishing" or ""
	Item     int       // a playlist's next video starts: its number…
	Items    int       // …of this many; 0 if none
	Already  bool      // the file was there from before
	Wait     float64   // yt-dlp sleeps this many seconds before going on
	WaitSite bool      // …because the site asks for it (not the user's --sleep-* option)
}

// reSleep matches yt-dlp's pauses, e.g. "[download] Sleeping 5.00 seconds
// as required by the site..." or "[youtube] Sleeping 2 seconds ...".
var reSleep = regexp.MustCompile(`^\[[^\]]+\] Sleeping ([0-9.]+) seconds( as required by the site)?`)

// ParseLine reads one line of yt-dlp's output.
func ParseLine(line string) Event {
	line = strings.TrimRight(line, "\r\n")
	switch {
	case strings.HasPrefix(line, markProgress):
		f := strings.Split(strings.TrimPrefix(line, markProgress), "|")
		if len(f) < 11 {
			return Event{Line: line}
		}
		num := func(s string) float64 {
			v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
			if err != nil {
				return 0
			}
			return v
		}
		p := &Progress{
			Finished: f[0] == "finished",
			Done:     int64(num(f[1])),
			Total:    int64(num(f[2])),
			Speed:    num(f[4]),
			Index:    int(num(f[5])),
			Count:    int(num(f[6])),
			Percent:  strings.TrimSpace(f[7]),
			ETA:      na(f[10]),
		}
		if p.Total == 0 {
			p.Total, p.Estimate = int64(num(f[3])), true
		}
		return Event{Line: p.Text(na(f[8]), na(f[9])), Progress: p, Phase: "Downloading"}
	case strings.HasPrefix(line, markTitle):
		return Event{Title: strings.TrimPrefix(line, markTitle), Phase: "Downloading"}
	case strings.HasPrefix(line, markFile):
		return Event{File: strings.TrimPrefix(line, markFile)}
	}
	e := Event{Line: line}
	if rest, ok := strings.CutPrefix(line, "[download] Downloading item "); ok {
		// "[download] Downloading item 4 of 1604": the counter moves on
		// before the video's first progress line.
		if n, m, ok := strings.Cut(rest, " of "); ok {
			e.Item, _ = strconv.Atoi(strings.TrimSpace(n))
			e.Items, _ = strconv.Atoi(strings.TrimSpace(m))
		}
	}
	e.Already = strings.HasPrefix(line, "[download] ") && strings.HasSuffix(line, " has already been downloaded")
	if m := reSleep.FindStringSubmatch(line); m != nil {
		e.Wait, _ = strconv.ParseFloat(m[1], 64)
		e.WaitSite = m[2] != ""
	}
	switch {
	case strings.HasPrefix(line, "[ExtractAudio]"), strings.HasPrefix(line, "[VideoConvertor]"), strings.HasPrefix(line, "[VideoRemuxer]"):
		e.Phase = "Converting"
	case strings.HasPrefix(line, "[Merger]"):
		e.Phase = "Merging"
	case strings.HasPrefix(line, "[EmbedThumbnail]"), strings.HasPrefix(line, "[Metadata]"), strings.HasPrefix(line, "[EmbedSubtitle]"):
		e.Phase = "Finishing"
	}
	return e
}

// na is yt-dlp's text for a field, "" for a missing one.
func na(s string) string {
	s = strings.TrimSpace(s)
	if s == "NA" || s == "Unknown" || s == "Unknown B/s" {
		return ""
	}
	return s
}

// ErrPlaylist means the link is a playlist while Playlist is off: yt-dlp
// was stopped before it downloaded anything.
var ErrPlaylist = errors.New("the link is a playlist and Playlist is off")

// noPlaylistFilter rejects every entry of a playlist: only they have a
// playlist_index. A single video, also the one --no-playlist picks from
// "watch?v=…&list=…", has none.
const noPlaylistFilter = "!playlist_index"

// startsPlaylist reports whether yt-dlp's line says that it goes through a
// playlist (also a channel, an album, or a post with several videos), or
// that noPlaylistFilter stopped it. --no-playlist only picks the video of a
// link that has one as well ("watch?v=…&list=…"); a link to just the
// playlist still gets all of it. ytBATCH stops yt-dlp at the first line;
// the filter is the safety net in case yt-dlp words that line differently
// one day: then it still downloads nothing (and exits with 101).
func startsPlaylist(line string) bool {
	return strings.HasPrefix(line, "[download] Downloading playlist: ") ||
		strings.HasPrefix(line, "[download] Downloading multi_video: ") ||
		strings.Contains(line, " does not pass filter ("+noPlaylistFilter+")")
}

// Download runs yt-dlp for r and reports each line to emit. It returns
// when yt-dlp ends: nil if it succeeded, ctx.Err() if it was cancelled,
// ErrPlaylist if it started a playlist although r.Playlist is off,
// otherwise yt-dlp's last error. A cancelled or stopped run removes the
// half done files of the video it was working on.
func Download(ctx context.Context, exe string, o Options, r Request, emit func(Event)) error {
	if err := os.MkdirAll(r.Dir, 0o755); err != nil {
		return err
	}
	run, stop := context.WithCancel(ctx)
	defer stop()
	cmd := command(run, exe, o.DownloadArgs(r)...)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		return err
	}
	lastErr := ""
	playlist := false
	var left leftovers
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64<<10), 1<<20)
		sc.Split(scanLines)
		for sc.Scan() {
			line := sc.Text()
			if s, ok := strings.CutPrefix(line, "ERROR: "); ok {
				lastErr = s
			}
			if !r.Playlist && !playlist && startsPlaylist(line) {
				playlist = true
				stop()
			}
			left.see(line)
			emit(ParseLine(line))
		}
		io.Copy(io.Discard, pr)
	}()
	err := cmd.Wait()
	pw.Close()
	<-done
	switch {
	case ctx.Err() != nil:
		left.remove()
		return ctx.Err()
	case playlist:
		left.remove()
		return ErrPlaylist
	case err == nil:
		return nil
	case lastErr != "":
		return errors.New(lastErr)
	}
	return err
}

// scanLines splits at \n and at \r, which yt-dlp and ffmpeg use for lines
// that replace the last one.
func scanLines(data []byte, atEOF bool) (int, []byte, error) {
	for i, b := range data {
		if b == '\n' || b == '\r' {
			j := i + 1
			if b == '\r' && j < len(data) && data[j] == '\n' {
				j++
			} else if b == '\r' && j == len(data) && !atEOF {
				return 0, nil, nil // maybe \r\n
			}
			return j, data[:i], nil
		}
	}
	if atEOF && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}
