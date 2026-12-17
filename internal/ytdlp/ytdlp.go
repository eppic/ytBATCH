// Package ytdlp runs yt-dlp and reads what it reports.
package ytdlp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// ErrNotFound means there is no yt-dlp in tools\ and none on the PATH.
var ErrNotFound = errors.New("yt-dlp not found")

// exeName is the tool's file name with the system's extension.
func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// Find returns yt-dlp from root\tools, where ytBATCH keeps its own copy
// (release/distribution.md), or else from the PATH.
func Find(root string) (string, error) {
	p := filepath.Join(root, "tools", exeName("yt-dlp"))
	if fi, err := os.Stat(p); err == nil && !fi.IsDir() {
		return p, nil
	}
	if p, err := exec.LookPath("yt-dlp"); err == nil {
		return p, nil
	}
	return "", ErrNotFound
}

// Options are the parts of a run that come from the settings and the link.
type Options struct {
	Root    string // the program folder, with tools\ in it
	Cookies string // cookies.txt to use, or ""
	Config  string // the yt-dlp config file, used if it exists (downloads only)
}

// args are the options every run gets: UTF-8 output, ytBATCH's own deno
// for YouTube's JavaScript challenges, if there is one, and the cookies.
//
// yt-dlp.exe writes in the system's ANSI code page (cp1252 on a German or
// US Windows) even with PYTHONIOENCODING set: "ä" came as one byte and the
// titles and file paths read back broken. --encoding makes it write UTF-8.
func (o Options) args() []string {
	a := []string{"--encoding", "utf-8"}
	deno := filepath.Join(o.Root, "tools", exeName("deno"))
	if fi, err := os.Stat(deno); err == nil && !fi.IsDir() {
		a = append(a, "--js-runtimes", "deno:"+deno)
	}
	if o.Cookies != "" {
		a = append(a, "--cookies", o.Cookies)
	}
	return a
}

// command is yt-dlp with args, without a console window. The variables ask
// Python for UTF-8 as well (yt-dlp run from source honors them).
func command(ctx context.Context, exe string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, exe, args...)
	cmd.Env = append(os.Environ(), "PYTHONUTF8=1", "PYTHONIOENCODING=utf-8")
	hideWindow(cmd)
	cmd.WaitDelay = 2 * time.Second // a child may keep the output pipe open
	return cmd
}

// Formats asks yt-dlp for the formats of link. For a playlist link it
// lists the first video's.
func Formats(ctx context.Context, exe string, o Options, link string) (Info, error) {
	args := append(o.args(), "-J", "--no-playlist", "--playlist-items", "1", "--no-warnings", "--", link)
	var out, errOut bytes.Buffer
	cmd := command(ctx, exe, args...)
	cmd.Stdout, cmd.Stderr = &out, &errOut
	err := cmd.Run()
	if ctx.Err() != nil {
		return Info{}, ctx.Err()
	}
	if err != nil {
		return Info{}, errors.New(errorMessage(errOut.String(), err))
	}
	return Parse(out.Bytes())
}

// errorMessage is the last "ERROR:" line yt-dlp wrote, without the prefix,
// or the last line at all.
func errorMessage(stderr string, err error) string {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if s, ok := strings.CutPrefix(strings.TrimSpace(lines[i]), "ERROR: "); ok {
			return s
		}
	}
	if s := strings.TrimSpace(lines[len(lines)-1]); s != "" {
		return s
	}
	return err.Error()
}

// Info is what List All shows for a link.
type Info struct {
	Title    string
	Duration string // "3:33", "" if unknown
	Playlist bool   // the formats are those of a playlist's first video
	Audio    []Format
	Video    []Format
}

// Format is one row of List All.
type Format struct {
	ID       string
	Ext      string
	Quality  string // "129k" or "1920×1080 25"
	Size     string // "24.8 MB", "~24.8 MB" if estimated
	Codec    string
	Note     string // "1080p", "medium", "with audio"…
	Audio    bool   // audio only
	HasAudio bool   // a video format with its own sound
	Height   int
}

// Spec is the format selection for yt-dlp's -f: video-only formats get the
// best audio, or stay alone if there is none.
func (f Format) Spec() string {
	if f.Audio || f.HasAudio {
		return f.ID
	}
	return f.ID + "+bestaudio/" + f.ID
}

// Spec is the format selection for a typed CODE/ID: a plain ID gets the
// best audio (or none, see Format.Spec), a selection of its own stays as
// typed, as in 2.9.3.
func Spec(typed string) string {
	if strings.ContainsAny(typed, "+/[]()*,") {
		return typed
	}
	return typed + "+bestaudio/" + typed
}

type jsonInfo struct {
	Type     string       `json:"_type"`
	Title    string       `json:"title"`
	Duration float64      `json:"duration"`
	Formats  []jsonFormat `json:"formats"`
	Entries  []jsonInfo   `json:"entries"`
}

type jsonFormat struct {
	ID         string  `json:"format_id"`
	Ext        string  `json:"ext"`
	VCodec     string  `json:"vcodec"`
	ACodec     string  `json:"acodec"`
	Width      int     `json:"width"`
	Height     int     `json:"height"`
	FPS        float64 `json:"fps"`
	ABR        float64 `json:"abr"`
	TBR        float64 `json:"tbr"`
	Size       float64 `json:"filesize"`
	SizeApprox float64 `json:"filesize_approx"`
	Note       string  `json:"format_note"`
	Protocol   string  `json:"protocol"`
	Language   string  `json:"language"`
	Range      string  `json:"dynamic_range"`
	Resolution string  `json:"resolution"`
}

// Parse reads the JSON of yt-dlp -J. Storyboards (images) are left out.
// The order stays yt-dlp's: worst first, best last, as in -F.
func Parse(data []byte) (Info, error) {
	var j jsonInfo
	if err := json.Unmarshal(data, &j); err != nil {
		return Info{}, fmt.Errorf("yt-dlp: %w", err)
	}
	var info Info
	if j.Type == "playlist" {
		if len(j.Entries) == 0 {
			return Info{}, errors.New("the playlist is empty")
		}
		info.Playlist = true
		j = j.Entries[0]
	}
	info.Title = j.Title
	info.Duration = duration(j.Duration)

	langs := map[string]bool{}
	for _, f := range j.Formats {
		if f.VCodec == "none" && f.ACodec != "none" && f.Language != "" {
			langs[f.Language] = true
		}
	}
	for _, f := range j.Formats {
		if (f.VCodec == "none" && f.ACodec == "none") || f.Ext == "mhtml" {
			continue
		}
		r := Format{ID: f.ID, Ext: f.Ext, Height: f.Height, Size: size(f, j.Duration)}
		var notes []string
		if f.VCodec == "none" {
			r.Audio = true
			r.Codec = f.ACodec
			r.Quality = kbps(f.ABR)
			if r.Quality == "" {
				r.Quality = kbps(f.TBR)
			}
			// The language only tells formats apart if there are several.
			if len(langs) > 1 && f.Language != "" {
				notes = append(notes, "["+f.Language+"]")
			}
		} else {
			r.Codec = f.VCodec
			r.Quality = resolution(f)
			r.HasAudio = f.ACodec != "" && f.ACodec != "none"
		}
		if f.Note != "" {
			notes = append(notes, f.Note)
		}
		if f.Range != "" && f.Range != "SDR" {
			notes = append(notes, f.Range)
		}
		if strings.HasPrefix(f.Protocol, "m3u8") {
			notes = append(notes, "m3u8")
		}
		if r.HasAudio {
			notes = append(notes, "with audio")
		}
		r.Note = strings.Join(notes, " ")
		if r.Audio {
			info.Audio = append(info.Audio, r)
		} else {
			info.Video = append(info.Video, r)
		}
	}
	return info, nil
}

// duration is seconds as "3:33" or "1:02:03".
func duration(s float64) string {
	if s <= 0 {
		return ""
	}
	t := int(math.Round(s))
	if t >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", t/3600, t/60%60, t%60)
	}
	return fmt.Sprintf("%d:%02d", t/60, t%60)
}

func kbps(v float64) string {
	if v <= 0 {
		return ""
	}
	return strconv.Itoa(int(math.Round(v))) + "k"
}

// resolution is "1920×1080 25", or yt-dlp's own text if the size is unknown.
func resolution(f jsonFormat) string {
	s := f.Resolution
	if f.Width > 0 && f.Height > 0 {
		s = fmt.Sprintf("%d×%d", f.Width, f.Height)
	}
	if f.FPS > 0 {
		s += " " + strconv.Itoa(int(math.Round(f.FPS)))
	}
	return strings.TrimSpace(s)
}

// size is the file size, or an estimate from the bit rate marked with "~".
// MB as Windows counts them (1024²).
func size(f jsonFormat, dur float64) string {
	switch {
	case f.Size > 0:
		return bytesText(f.Size)
	case f.SizeApprox > 0:
		return "~" + bytesText(f.SizeApprox)
	case f.TBR > 0 && dur > 0:
		return "~" + bytesText(f.TBR*1000/8*dur)
	}
	return ""
}

func bytesText(b float64) string {
	switch {
	case b >= 1<<30:
		return fmt.Sprintf("%.2f GB", b/(1<<30))
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", b/(1<<20))
	}
	return fmt.Sprintf("%.0f KB", math.Max(b/(1<<10), 1))
}
