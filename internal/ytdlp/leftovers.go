package ytdlp

import (
	"os"
	"path/filepath"
	"strings"
	"time"
)

// leftovers are the files yt-dlp writes for the video it works on: the
// parts it downloads, the thumbnail, subtitles and the converted file.
// When a run is cancelled they are half done, so they are removed; the
// files of videos that were finished stay. A file that existed before
// ("has already been downloaded") is never on the list.
type leftovers struct {
	files []string
}

// Prefixes of the lines that name a file yt-dlp writes.
var writePrefixes = []string{
	"[download] Destination: ",
	"[ExtractAudio] Destination: ",
	"[VideoConvertor] Destination: ",
	"[VideoRemuxer] Destination: ",
}

// see reads a line of yt-dlp's output.
func (l *leftovers) see(line string) {
	switch {
	case strings.HasPrefix(line, markFile):
		l.files = nil // finished and in place
		return
	case strings.HasPrefix(line, "[download] Downloading item "):
		// The next video of a playlist. What is left of the one before
		// failed (yt-dlp runs with -i) and stays as yt-dlp left it.
		l.files = nil
		return
	case strings.HasPrefix(line, "[Merger] Merging formats into "):
		l.add(strings.Trim(strings.TrimPrefix(line, "[Merger] Merging formats into "), `"`))
		return
	case strings.HasPrefix(line, "[info] Writing "):
		// "[info] Writing video thumbnail 40 to: X", "… subtitles to: X",
		// "… description to: X"
		if _, f, ok := strings.Cut(line, " to: "); ok {
			l.add(f)
		}
		return
	case strings.HasPrefix(line, "[ThumbnailsConvertor] Converting thumbnail "):
		// … "X.webp" to png
		rest := strings.TrimPrefix(line, "[ThumbnailsConvertor] Converting thumbnail ")
		if i := strings.LastIndex(rest, `" to `); i > 0 && strings.HasPrefix(rest, `"`) {
			f := rest[1:i]
			l.add(strings.TrimSuffix(f, filepath.Ext(f)) + "." + strings.TrimSpace(rest[i+5:]))
		}
		return
	}
	for _, p := range writePrefixes {
		if f, ok := strings.CutPrefix(line, p); ok {
			l.add(f)
			return
		}
	}
}

func (l *leftovers) add(f string) {
	f = strings.TrimSpace(f)
	if f != "" {
		l.files = append(l.files, f)
	}
}

// remove deletes the files with their temporary forms: .part, .ytdl, the
// fragments of .part, and "name.temp.ext". yt-dlp and ffmpeg may hold them
// a moment after they were stopped, so it tries a few times.
func (l *leftovers) remove() {
	var all []string
	for _, f := range l.files {
		ext := filepath.Ext(f)
		all = append(all, f, f+".part", f+".ytdl", strings.TrimSuffix(f, ext)+".temp"+ext)
		all = append(all, fragments(f)...)
	}
	for try := 0; try < 5 && len(all) > 0; try++ {
		if try > 0 {
			time.Sleep(200 * time.Millisecond)
		}
		left := all[:0]
		for _, f := range all {
			if err := os.Remove(f); err != nil && !os.IsNotExist(err) {
				left = append(left, f)
			}
		}
		all = left
	}
}

// fragments are the pieces of f that yt-dlp downloads one by one
// ("f.part-Frag3").
func fragments(f string) []string {
	entries, err := os.ReadDir(filepath.Dir(f))
	if err != nil {
		return nil
	}
	prefix := filepath.Base(f) + ".part-Frag"
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), prefix) {
			out = append(out, filepath.Join(filepath.Dir(f), e.Name()))
		}
	}
	return out
}
